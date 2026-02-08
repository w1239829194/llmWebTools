package plugin

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"llmWebTools/internal/server"
)

// Handler 插件 API 路由处理
type Handler struct {
	manager *Manager
	logger  *zap.Logger
}

// NewHandler 创建 Handler
func NewHandler(manager *Manager, logger *zap.Logger) *Handler {
	return &Handler{manager: manager, logger: logger}
}

// RegisterRoutes 注册插件管理 API 路由
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/plugins", h.handleList)
	r.Post("/plugins/{name}/enable", h.handleEnable)
	r.Post("/plugins/{name}/disable", h.handleDisable)
	r.Post("/plugins/{name}/reload", h.handleReload)
	r.Get("/plugins/{name}/logs", h.handleLogs)

	// 插件自定义路由 catch-all
	r.HandleFunc("/ext/{name}/*", h.handleExt)
	r.HandleFunc("/ext/{name}", h.handleExt)

	// 插件 SDK
	r.Get("/ext/sdk.js", h.handleSDK)
}

// handleList GET /api/plugins
func (h *Handler) handleList(w http.ResponseWriter, _ *http.Request) {
	server.JSONOk(w, h.manager.List())
}

// handleEnable POST /api/plugins/{name}/enable
func (h *Handler) handleEnable(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if err := h.manager.Enable(name); err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}
	server.JSONOk(w, map[string]string{"status": "enabled"})
}

// handleDisable POST /api/plugins/{name}/disable
func (h *Handler) handleDisable(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if err := h.manager.Disable(name); err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}
	server.JSONOk(w, map[string]string{"status": "disabled"})
}

// handleReload POST /api/plugins/{name}/reload
func (h *Handler) handleReload(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if err := h.manager.Reload(name); err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}
	server.JSONOk(w, map[string]string{"status": "reloaded"})
}

// handleLogs GET /api/plugins/{name}/logs
func (h *Handler) handleLogs(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	logs, err := h.manager.GetLogs(name)
	if err != nil {
		server.JSONNotFound(w, err.Error())
		return
	}
	server.JSONOk(w, logs)
}

// handleExt ANY /api/ext/{name}/* — 插件自定义路由 + UI 静态文件
func (h *Handler) handleExt(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	// 提取插件内路径
	prefix := "/api/ext/" + name
	subPath := strings.TrimPrefix(r.URL.Path, prefix)
	if subPath == "" {
		subPath = "/"
	}

	// 检查是否为 UI 静态文件请求
	if strings.HasPrefix(subPath, "/ui/") {
		h.servePluginUI(w, r, name, subPath)
		return
	}

	// 自定义路由
	req := map[string]interface{}{
		"method":  r.Method,
		"path":    subPath,
		"query":   r.URL.Query(),
		"headers": flattenHeaders(r.Header),
	}

	// 读取 body
	if r.Body != nil {
		bodyBytes, _ := io.ReadAll(io.LimitReader(r.Body, 1024*1024))
		if len(bodyBytes) > 0 {
			var jsonBody interface{}
			if json.Unmarshal(bodyBytes, &jsonBody) == nil {
				req["body"] = jsonBody
			} else {
				req["body"] = string(bodyBytes)
			}
		}
	}

	result, err := h.manager.HandleRoute(name, r.Method, subPath, req)
	if err != nil {
		server.JSONNotFound(w, err.Error())
		return
	}

	// 设置响应
	status := 200
	if s, ok := result["status"].(float64); ok {
		status = int(s)
	} else if s, ok := result["status"].(int); ok {
		status = s
	}

	if hdrs, ok := result["headers"].(map[string]interface{}); ok {
		for k, v := range hdrs {
			w.Header().Set(k, fmt.Sprintf("%v", v))
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(result["body"])
}

// servePluginUI 提供插件 UI 静态文件
func (h *Handler) servePluginUI(w http.ResponseWriter, r *http.Request, name, subPath string) {
	inst, ok := h.manager.getInstance(name)
	if !ok {
		server.JSONNotFound(w, "plugin not found")
		return
	}

	// subPath: /ui/index.html -> index.html
	filePath := strings.TrimPrefix(subPath, "/ui/")
	fullPath := filepath.Join(inst.Dir, "ui", filePath)

	// 安全检查
	absPath, _ := filepath.Abs(fullPath)
	absDir, _ := filepath.Abs(filepath.Join(inst.Dir, "ui"))
	if !strings.HasPrefix(absPath, absDir) {
		server.JSONForbidden(w, "path traversal not allowed")
		return
	}

	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		server.JSONNotFound(w, "file not found")
		return
	}

	http.ServeFile(w, r, fullPath)
}

// handleSDK GET /api/ext/sdk.js
func (h *Handler) handleSDK(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/javascript")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Write([]byte(pluginSDK))
}

func flattenHeaders(h http.Header) map[string]string {
	flat := make(map[string]string)
	for k, v := range h {
		flat[k] = strings.Join(v, ", ")
	}
	return flat
}

// pluginSDK 前端插件 SDK (postMessage 通信)
const pluginSDK = `
// LLM Web Tools Plugin SDK
(function(window) {
  var sdk = {};

  sdk.getTheme = function() {
    return document.documentElement.classList.contains('dark') ? 'dark' : 'light';
  };

  sdk.navigate = function(path) {
    window.parent.postMessage({ type: 'sdk:navigate', path: path }, '*');
  };

  sdk.notify = function(message, level) {
    window.parent.postMessage({ type: 'sdk:notify', message: message, level: level || 'info' }, '*');
  };

  sdk.resize = function(height) {
    window.parent.postMessage({ type: 'sdk:resize', height: height }, '*');
  };

  window.sdk = sdk;
})(window);
`
