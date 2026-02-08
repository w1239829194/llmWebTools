package plugin

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
	"go.uber.org/zap"
)

// injectAPIs 按权限注入宿主 API
func (mgr *Manager) injectAPIs(inst *Instance) {
	rt := inst.Runtime
	perms := make(map[string]bool)
	for _, p := range inst.Info.Permissions {
		perms[p] = true
	}

	// === plugin 对象 (始终注入) ===
	pluginObj := rt.NewObject()

	// plugin.on(event, handler)
	pluginObj.Set("on", func(call goja.FunctionCall) goja.Value {
		event := call.Argument(0).String()
		handler, ok := goja.AssertFunction(call.Argument(1))
		if !ok {
			panic(rt.NewTypeError("handler must be a function"))
		}
		inst.mu.Lock()
		inst.Events[event] = handler
		inst.mu.Unlock()
		return goja.Undefined()
	})

	// plugin.emit(event, data)
	pluginObj.Set("emit", func(call goja.FunctionCall) goja.Value {
		event := fmt.Sprintf("plugin.%s.%s", inst.Info.Name, call.Argument(0).String())
		data := call.Argument(1).Export()
		go mgr.EmitEvent(event, data)
		return goja.Undefined()
	})

	// plugin.handle(method, path, handler)
	pluginObj.Set("handle", func(call goja.FunctionCall) goja.Value {
		method := strings.ToUpper(call.Argument(0).String())
		path := call.Argument(1).String()
		handler, ok := goja.AssertFunction(call.Argument(2))
		if !ok {
			panic(rt.NewTypeError("handler must be a function"))
		}
		key := method + " " + path
		inst.mu.Lock()
		inst.Routes[key] = handler
		inst.mu.Unlock()
		return goja.Undefined()
	})

	// plugin.schedule(cron, handler) — 需要 schedule 权限
	if perms["schedule"] {
		pluginObj.Set("schedule", func(call goja.FunctionCall) goja.Value {
			spec := call.Argument(0).String()
			handler, ok := goja.AssertFunction(call.Argument(1))
			if !ok {
				panic(rt.NewTypeError("handler must be a function"))
			}
			id, err := mgr.cron.AddFunc(spec, func() {
				inst.exec(func() {
					if _, err := handler(goja.Undefined()); err != nil {
						inst.addLog("schedule error: " + err.Error())
					}
				})
			})
			if err != nil {
				panic(rt.NewGoError(err))
			}
			inst.mu.Lock()
			inst.CronIDs = append(inst.CronIDs, id)
			inst.mu.Unlock()
			return goja.Undefined()
		})
	}

	rt.Set("plugin", pluginObj)

	// === log 对象 (始终注入) ===
	logObj := rt.NewObject()
	for _, level := range []string{"info", "warn", "error"} {
		lvl := level
		logObj.Set(lvl, func(call goja.FunctionCall) goja.Value {
			msg := call.Argument(0).String()
			inst.addLog(fmt.Sprintf("[%s] %s", strings.ToUpper(lvl), msg))
			mgr.logger.Info("plugin log",
				zap.String("plugin", inst.Info.Name),
				zap.String("level", lvl),
				zap.String("msg", msg))
			return goja.Undefined()
		})
	}
	rt.Set("log", logObj)

	// === store 对象 (需要 store 权限) ===
	if perms["store"] {
		storeObj := rt.NewObject()
		storePath := filepath.Join(mgr.services.DataDir, "plugin_store", inst.Info.Name+".json")

		storeObj.Set("get", func(call goja.FunctionCall) goja.Value {
			key := call.Argument(0).String()
			data := loadStoreFile(storePath)
			if val, ok := data[key]; ok {
				return rt.ToValue(val)
			}
			return goja.Undefined()
		})

		storeObj.Set("set", func(call goja.FunctionCall) goja.Value {
			key := call.Argument(0).String()
			val := call.Argument(1).Export()
			data := loadStoreFile(storePath)
			data[key] = val
			saveStoreFile(storePath, data)
			return goja.Undefined()
		})

		storeObj.Set("delete", func(call goja.FunctionCall) goja.Value {
			key := call.Argument(0).String()
			data := loadStoreFile(storePath)
			delete(data, key)
			saveStoreFile(storePath, data)
			return goja.Undefined()
		})

		rt.Set("store", storeObj)
	}

	// === http 对象 (需要 http 权限) ===
	if perms["http"] {
		httpObj := rt.NewObject()
		for _, hmethod := range []string{"get", "post", "put", "delete"} {
			upperMethod := strings.ToUpper(hmethod)
			httpObj.Set(hmethod, func(call goja.FunctionCall) goja.Value {
				return doHTTPRequest(rt, upperMethod, call)
			})
		}
		rt.Set("http", httpObj)
	}

	// === llm 对象 (需要 llm 权限) ===
	if perms["llm"] && mgr.services.LLMChat != nil {
		llmObj := rt.NewObject()
		llmObj.Set("chat", func(call goja.FunctionCall) goja.Value {
			provider := call.Argument(0).String()
			msgsRaw := call.Argument(1).Export()
			msgs, ok := msgsRaw.([]interface{})
			if !ok {
				panic(rt.NewTypeError("messages must be an array"))
			}
			var messages []map[string]string
			for _, mi := range msgs {
				if mm, ok := mi.(map[string]interface{}); ok {
					sm := make(map[string]string)
					for k, v := range mm {
						sm[k] = fmt.Sprintf("%v", v)
					}
					messages = append(messages, sm)
				}
			}
			result, err := mgr.services.LLMChat(provider, messages)
			if err != nil {
				panic(rt.NewGoError(err))
			}
			return rt.ToValue(result)
		})
		rt.Set("llm", llmObj)
	}

	// === env 对象 (需要 env 权限) ===
	if perms["env"] {
		envObj := rt.NewObject()
		envObj.Set("get", func(call goja.FunctionCall) goja.Value {
			name := call.Argument(0).String()
			return rt.ToValue(os.Getenv(name))
		})
		rt.Set("env", envObj)
	}
}

// --- 辅助函数 ---

func doHTTPRequest(rt *goja.Runtime, method string, call goja.FunctionCall) goja.Value {
	url := call.Argument(0).String()
	opts := call.Argument(1).Export()

	var bodyReader io.Reader
	headers := make(map[string]string)

	if optsMap, ok := opts.(map[string]interface{}); ok {
		if body, ok := optsMap["body"]; ok {
			data, _ := json.Marshal(body)
			bodyReader = strings.NewReader(string(data))
		}
		if hdrs, ok := optsMap["headers"].(map[string]interface{}); ok {
			for k, v := range hdrs {
				headers[k] = fmt.Sprintf("%v", v)
			}
		}
	}

	req, err := http.NewRequest(method, url, bodyReader)
	if err != nil {
		panic(rt.NewGoError(err))
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	if bodyReader != nil && req.Header.Get("Content-Type") == "" {
		req.Header.Set("Content-Type", "application/json")
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		panic(rt.NewGoError(err))
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))

	result := map[string]interface{}{
		"status":  resp.StatusCode,
		"body":    string(bodyBytes),
		"headers": flatHeaders(resp.Header),
	}

	var jsonBody interface{}
	if json.Unmarshal(bodyBytes, &jsonBody) == nil {
		result["json"] = jsonBody
	}

	return rt.ToValue(result)
}

func flatHeaders(h http.Header) map[string]string {
	flat := make(map[string]string)
	for k, v := range h {
		flat[k] = strings.Join(v, ", ")
	}
	return flat
}

// storeMu 为每个 store 文件提供互斥保护, 防止并发读写竞态
var storeMutexes sync.Map // path -> *sync.Mutex

func getStoreMu(path string) *sync.Mutex {
	val, _ := storeMutexes.LoadOrStore(path, &sync.Mutex{})
	return val.(*sync.Mutex)
}

func loadStoreFile(path string) map[string]interface{} {
	mu := getStoreMu(path)
	mu.Lock()
	defer mu.Unlock()

	data, err := os.ReadFile(path)
	if err != nil {
		return make(map[string]interface{})
	}
	var result map[string]interface{}
	if json.Unmarshal(data, &result) != nil {
		return make(map[string]interface{})
	}
	return result
}

func saveStoreFile(path string, data map[string]interface{}) {
	mu := getStoreMu(path)
	mu.Lock()
	defer mu.Unlock()

	os.MkdirAll(filepath.Dir(path), 0755)
	bytes, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return
	}
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, bytes, 0644); err != nil {
		return
	}
	os.Rename(tmpPath, path)
}
