package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"llmWebTools/internal/autostart"
	"llmWebTools/internal/config"
)

// RegisterSettingsRoutes 注册 Settings 相关 API 路由
func RegisterSettingsRoutes(r chi.Router) {
	r.Get("/settings/autostart", handleGetAutostart)
	r.Post("/settings/autostart", handleSetAutostart)
	r.Get("/settings/config", handleGetConfig)
	r.Put("/settings/config", handleSaveConfig)
	r.Get("/settings/api-keys", handleListAPIKeys)
	r.Post("/settings/api-keys", handleCreateAPIKey)
	r.Delete("/settings/api-keys/{id}", handleDeleteAPIKey)
	r.Get("/settings/logs", handleReadLogs)
	r.Get("/filesystem/list", handleFilesystemList)
}

// handleGetAutostart GET /api/settings/autostart
func handleGetAutostart(w http.ResponseWriter, _ *http.Request) {
	if runtime.GOOS != "windows" {
		JSONOk(w, map[string]interface{}{"supported": false})
		return
	}
	JSONOk(w, map[string]interface{}{
		"supported": true,
		"enabled":   autostart.IsEnabled(),
	})
}

// handleSetAutostart POST /api/settings/autostart
func handleSetAutostart(w http.ResponseWriter, r *http.Request) {
	if runtime.GOOS != "windows" {
		JSONBadRequest(w, "autostart is only supported on Windows")
		return
	}

	var body struct {
		Enabled bool `json:"enabled"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		JSONBadRequest(w, "invalid request")
		return
	}

	var err error
	if body.Enabled {
		err = autostart.Enable()
	} else {
		err = autostart.Disable()
	}

	if err != nil {
		JSONInternalError(w, err.Error())
		return
	}
	JSONOk(w, map[string]interface{}{"enabled": body.Enabled})
}

// handleGetConfig GET /api/settings/config — 获取当前配置 (API Key 脱敏)
func handleGetConfig(w http.ResponseWriter, _ *http.Request) {
	cfg := config.Get()
	if cfg == nil {
		JSONInternalError(w, "config not loaded")
		return
	}

	// 浅拷贝并脱敏 API Key
	type safeConfig struct {
		Server    config.ServerConfig    `json:"server"`
		Log       config.LogConfig       `json:"log"`
		DataDir   string                 `json:"data_dir"`
		Processes config.ProcessesConfig `json:"processes"`
		ComfyUI   config.ComfyUIConfig   `json:"comfyui"`
		OpenClaw  config.OpenClawConfig  `json:"openclaw"`
		Skills    config.SkillsConfig    `json:"skills"`
		Settings  config.SettingsConfig  `json:"settings"`
	}

	safe := safeConfig{
		Server:    cfg.Server,
		Log:       cfg.Log,
		DataDir:   cfg.DataDir,
		Processes: cfg.Processes,
		ComfyUI:   cfg.ComfyUI,
		OpenClaw:  cfg.OpenClaw,
		Skills:    cfg.Skills,
		Settings:  cfg.Settings,
	}
	// 脱敏
	safe.Server.AuthToken = maskSensitive(safe.Server.AuthToken)
	safe.ComfyUI.APIKey = maskSensitive(safe.ComfyUI.APIKey)
	safe.OpenClaw.APIKey = maskSensitive(safe.OpenClaw.APIKey)

	JSONOk(w, safe)
}

// handleSaveConfig PUT /api/settings/config — 保存配置
func handleSaveConfig(w http.ResponseWriter, r *http.Request) {
	var updates map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&updates); err != nil {
		JSONBadRequest(w, "invalid request body")
		return
	}

	err := config.Update(func(cfg *config.Config) {
		// 只更新前端传来的字段 (带校验)
		if v, ok := updates["server"].(map[string]interface{}); ok {
			if host, ok := v["host"].(string); ok && host != "" {
				cfg.Server.Host = host
			}
			if port, ok := v["port"].(float64); ok && port >= 1 && port <= 65535 {
				cfg.Server.Port = int(port)
			}
		}
		if v, ok := updates["comfyui"].(map[string]interface{}); ok {
			if ep, ok := v["endpoint"].(string); ok {
				cfg.ComfyUI.Endpoint = ep
			}
			if key, ok := v["api_key"].(string); ok && key != "" {
				cfg.ComfyUI.APIKey = key
			}
			if header, ok := v["auth_header"].(string); ok {
				cfg.ComfyUI.AuthHeader = header
			}
		}
		if v, ok := updates["openclaw"].(map[string]interface{}); ok {
			if ep, ok := v["endpoint"].(string); ok {
				cfg.OpenClaw.Endpoint = ep
			}
			if key, ok := v["api_key"].(string); ok && key != "" {
				cfg.OpenClaw.APIKey = key
			}
		}
		if v, ok := updates["log"].(map[string]interface{}); ok {
			if level, ok := v["level"].(string); ok {
				cfg.Log.Level = level
			}
		}
		// 进程管理配置
		if v, ok := updates["processes"].(map[string]interface{}); ok {
			if cfg.Processes == nil {
				cfg.Processes = make(config.ProcessesConfig)
			}
			for name, raw := range v {
				proc, ok := raw.(map[string]interface{})
				if !ok {
					continue
				}
				pc := cfg.Processes[name] // 在已有配置基础上更新

				if enabled, ok := proc["enabled"].(bool); ok {
					pc.Enabled = enabled
				}
				if exe, ok := proc["executable"].(string); ok {
					pc.Executable = exe
				}
				if args, ok := proc["args"].([]interface{}); ok {
					strArgs := make([]string, 0, len(args))
					for _, a := range args {
						if s, ok := a.(string); ok {
							strArgs = append(strArgs, s)
						}
					}
					pc.Args = strArgs
				}
				if wd, ok := proc["work_dir"].(string); ok {
					pc.WorkDir = wd
				}
				if as, ok := proc["auto_start"].(bool); ok {
					pc.AutoStart = as
				}
				if ar, ok := proc["auto_restart"].(bool); ok {
					pc.AutoRestart = ar
				}
				if hcURL, ok := proc["health_check_url"].(string); ok {
					pc.HealthCheckURL = hcURL
				}
				if hci, ok := proc["health_check_interval"].(float64); ok {
					pc.HealthCheckInterval = int(hci)
				}
				if st, ok := proc["stop_timeout"].(float64); ok {
					pc.StopTimeout = int(st)
				}
				// _delete 标记: 前端传 true 时删除该进程
				if del, ok := proc["_delete"].(bool); ok && del {
					delete(cfg.Processes, name)
				} else {
					cfg.Processes[name] = pc
				}
			}
		}
	})

	if err != nil {
		JSONInternalError(w, err.Error())
		return
	}
	JSONOk(w, map[string]string{"status": "saved"})
}

// handleListAPIKeys GET /api/settings/api-keys — 列出所有 API Key (Key 脱敏)
func handleListAPIKeys(w http.ResponseWriter, _ *http.Request) {
	cfg := config.Get()
	if cfg == nil {
		JSONOk(w, []interface{}{})
		return
	}

	type safeKey struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Key       string `json:"key"` // 脱敏
		CreatedAt string `json:"created_at"`
	}

	keys := make([]safeKey, 0, len(cfg.Server.APIKeys))
	for _, ak := range cfg.Server.APIKeys {
		keys = append(keys, safeKey{
			ID:        ak.ID,
			Name:      ak.Name,
			Key:       maskSensitive(ak.Key),
			CreatedAt: ak.CreatedAt,
		})
	}

	JSONOk(w, keys)
}

// handleCreateAPIKey POST /api/settings/api-keys — 创建新 API Key
func handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		JSONBadRequest(w, "invalid request body")
		return
	}

	name := strings.TrimSpace(body.Name)
	if name == "" {
		name = "Untitled"
	}

	// 生成随机 Key (sk- 前缀 + 48 字节 hex = 96 字符)
	keyBytes := make([]byte, 48)
	if _, err := rand.Read(keyBytes); err != nil {
		JSONInternalError(w, "failed to generate key")
		return
	}
	key := "sk-" + hex.EncodeToString(keyBytes)

	// 生成唯一 ID
	idBytes := make([]byte, 8)
	rand.Read(idBytes)
	id := hex.EncodeToString(idBytes)

	ak := config.APIKeyConfig{
		ID:        id,
		Name:      name,
		Key:       key,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}

	// 保存到配置
	err := config.Update(func(cfg *config.Config) {
		cfg.Server.APIKeys = append(cfg.Server.APIKeys, ak)
	})
	if err != nil {
		JSONInternalError(w, "failed to save: "+err.Error())
		return
	}

	// 返回完整 Key (仅创建时可见一次)
	JSONCreated(w, map[string]string{
		"id":         ak.ID,
		"name":       ak.Name,
		"key":        ak.Key,
		"created_at": ak.CreatedAt,
	})
}

// handleDeleteAPIKey DELETE /api/settings/api-keys/{id}
func handleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var found bool
	err := config.Update(func(cfg *config.Config) {
		for i, ak := range cfg.Server.APIKeys {
			if ak.ID == id {
				cfg.Server.APIKeys = append(cfg.Server.APIKeys[:i], cfg.Server.APIKeys[i+1:]...)
				found = true
				return
			}
		}
	})

	if err != nil {
		JSONInternalError(w, "failed to save: "+err.Error())
		return
	}
	if !found {
		JSONNotFound(w, fmt.Sprintf("api key '%s' not found", id))
		return
	}

	JSONOk(w, map[string]string{"id": id})
}

// handleFilesystemList GET /api/filesystem/list?path=...&ext=.exe
func handleFilesystemList(w http.ResponseWriter, r *http.Request) {
	requestPath := r.URL.Query().Get("path")
	extFilter := r.URL.Query().Get("ext")

	if requestPath == "" {
		home, _ := os.UserHomeDir()
		requestPath = home
	}

	// 安全校验: 必须在 HOME 或白名单目录下
	absPath, err := filepath.Abs(requestPath)
	if err != nil {
		JSONBadRequest(w, "invalid path")
		return
	}

	// 防止路径穿越 (在 Abs 之前检查原始输入)
	if strings.Contains(requestPath, "..") {
		JSONForbidden(w, "path traversal not allowed")
		return
	}

	if !isPathAllowed(absPath) {
		JSONForbidden(w, "path not in allowed directories")
		return
	}

	entries, err := os.ReadDir(absPath)
	if err != nil {
		JSONBadRequest(w, "cannot read directory: "+err.Error())
		return
	}

	type FileEntry struct {
		Name  string `json:"name"`
		IsDir bool   `json:"is_dir"`
		Size  int64  `json:"size,omitempty"`
	}

	var items []FileEntry
	for _, entry := range entries {
		// 跳过隐藏文件
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}

		if !entry.IsDir() && extFilter != "" {
			if !strings.HasSuffix(strings.ToLower(entry.Name()), strings.ToLower(extFilter)) {
				continue
			}
		}

		fe := FileEntry{
			Name:  entry.Name(),
			IsDir: entry.IsDir(),
		}
		if info, err := entry.Info(); err == nil && !entry.IsDir() {
			fe.Size = info.Size()
		}
		items = append(items, fe)
	}

	// 目录优先, 按名称排序
	sort.Slice(items, func(i, j int) bool {
		if items[i].IsDir != items[j].IsDir {
			return items[i].IsDir
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})

	JSONOk(w, map[string]interface{}{
		"path":  absPath,
		"items": items,
	})
}

// isPathPrefixMatch 安全的路径前缀匹配 (精确到目录分隔符, 防止 /bob 匹配 /bobby)
func isPathPrefixMatch(absPath, absPrefix string) bool {
	if absPath == absPrefix {
		return true
	}
	return strings.HasPrefix(absPath, absPrefix+string(filepath.Separator))
}

func isPathAllowed(absPath string) bool {
	// HOME 目录始终允许
	home, _ := os.UserHomeDir()
	if home != "" {
		absHome, _ := filepath.Abs(home)
		if isPathPrefixMatch(absPath, absHome) {
			return true
		}
	}

	// 基准目录允许
	baseDir := config.GetBaseDir()
	if baseDir != "" {
		absBase, _ := filepath.Abs(baseDir)
		if isPathPrefixMatch(absPath, absBase) {
			return true
		}
	}

	// 白名单
	cfg := config.Get()
	if cfg != nil {
		for _, allowed := range cfg.Settings.FSBrowseWhitelist {
			absAllowed, _ := filepath.Abs(allowed)
			if isPathPrefixMatch(absPath, absAllowed) {
				return true
			}
		}
	}

	return false
}

func maskSensitive(s string) string {
	if s == "" {
		return ""
	}
	if len(s) <= 8 {
		return "****"
	}
	return s[:4] + "****" + s[len(s)-4:]
}

// handleReadLogs GET /api/settings/logs?lines=200&level=ERROR&search=keyword
func handleReadLogs(w http.ResponseWriter, r *http.Request) {
	// 参数解析
	maxLines := 200
	if n, err := strconv.Atoi(r.URL.Query().Get("lines")); err == nil && n > 0 && n <= 2000 {
		maxLines = n
	}
	levelFilter := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("level")))
	searchFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("search")))

	// 日志文件路径
	cfg := config.Get()
	if cfg == nil {
		JSONOk(w, []interface{}{})
		return
	}
	logPath := filepath.Join(cfg.DataDir, "logs", "server.log")

	f, err := os.Open(logPath)
	if err != nil {
		JSONOk(w, []interface{}{})
		return
	}
	defer f.Close()

	// 读取文件末尾 (最多 1MB, 足够数百条日志)
	stat, err := f.Stat()
	if err != nil {
		JSONOk(w, []interface{}{})
		return
	}

	const maxRead = 1024 * 1024 // 1MB
	offset := int64(0)
	readSize := stat.Size()
	if readSize > maxRead {
		offset = readSize - maxRead
		readSize = maxRead
	}

	buf := make([]byte, readSize)
	n, err := f.ReadAt(buf, offset)
	if err != nil && n == 0 {
		JSONOk(w, []interface{}{})
		return
	}
	buf = buf[:n]

	// 如果从中间读取, 丢弃第一个不完整的行
	if offset > 0 {
		if idx := strings.IndexByte(string(buf), '\n'); idx >= 0 {
			buf = buf[idx+1:]
		}
	}

	// 按行解析 JSON
	lines := strings.Split(string(buf), "\n")
	var entries []map[string]interface{}

	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		var entry map[string]interface{}
		if json.Unmarshal([]byte(line), &entry) != nil {
			continue
		}

		// 级别过滤
		if levelFilter != "" {
			entryLevel, _ := entry["level"].(string)
			if strings.ToUpper(entryLevel) != levelFilter {
				continue
			}
		}

		// 搜索过滤
		if searchFilter != "" {
			if !strings.Contains(strings.ToLower(line), searchFilter) {
				continue
			}
		}

		entries = append(entries, entry)
	}

	// 取最后 N 条
	if len(entries) > maxLines {
		entries = entries[len(entries)-maxLines:]
	}

	JSONOk(w, entries)
}
