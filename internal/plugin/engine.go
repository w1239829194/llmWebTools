package plugin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/dop251/goja"
	"github.com/robfig/cron/v3"
	"go.uber.org/zap"
)

// PluginInfo 插件清单
type PluginInfo struct {
	Name        string       `json:"name"`
	Version     string       `json:"version"`
	Description string       `json:"description"`
	Author      string       `json:"author"`
	Entry       string       `json:"entry"`
	Permissions []string     `json:"permissions"`
	UI          *PluginUI    `json:"ui,omitempty"`
}

// PluginUI 插件 UI 声明
type PluginUI struct {
	Pages   []PluginPage   `json:"pages,omitempty"`
	Widgets []PluginWidget `json:"widgets,omitempty"`
}

// PluginPage 插件页面
type PluginPage struct {
	Title string `json:"title"`
	Icon  string `json:"icon"`
	Entry string `json:"entry"`
}

// PluginWidget 插件小部件
type PluginWidget struct {
	Title  string `json:"title"`
	Entry  string `json:"entry"`
	Width  string `json:"width"`  // half, full
	Height int    `json:"height"` // pixels
}

// PluginStatus 插件运行时状态
type PluginStatus struct {
	PluginInfo
	Enabled    bool     `json:"enabled"`
	Status     string   `json:"status"` // loaded, error, disabled
	Error      string   `json:"error,omitempty"`
	Events     []string `json:"events,omitempty"`     // 已订阅事件列表
	Routes     []string `json:"routes,omitempty"`     // 已注册路由列表
	Schedules  int      `json:"schedules,omitempty"`  // 定时任务数
	Dir        string   `json:"dir"`
}

// Instance 单个插件实例
type Instance struct {
	Info       PluginInfo
	Dir        string
	Enabled    bool
	Status     string // loaded, error, disabled
	Error      string
	Runtime    *goja.Runtime
	Events     map[string]goja.Callable     // event -> handler
	Routes     map[string]goja.Callable     // "METHOD /path" -> handler
	CronIDs    []cron.EntryID
	LogBuffer  []string
	mu         sync.Mutex
	execCh     chan func() // 串行执行 channel
	stopCh     chan struct{}
}

// Manager 插件管理器
type Manager struct {
	mu        sync.RWMutex
	plugins   map[string]*Instance
	pluginDir string
	logger    *zap.Logger
	cron      *cron.Cron
	services  *Services // 注入的平台服务
}

// Services 平台服务 (供插件 API 调用)
type Services struct {
	LLMChat     func(provider string, messages []map[string]string) (string, error)
	ComfyUIRun  func(workflow string, params map[string]interface{}) (string, error)
	MCPCallTool func(server, tool string, args map[string]interface{}) (interface{}, error)
	DataDir     string
}

// NewManager 创建插件管理器
func NewManager(pluginDir string, services *Services, logger *zap.Logger) *Manager {
	return &Manager{
		plugins:   make(map[string]*Instance),
		pluginDir: pluginDir,
		logger:    logger,
		cron:      cron.New(),
		services:  services,
	}
}

// Start 启动插件管理器 (加载所有插件 + 启动 cron)
func (m *Manager) Start() {
	m.loadAll()
	m.cron.Start()
}

// Stop 停止插件管理器
func (m *Manager) Stop() {
	m.cron.Stop()
	m.mu.RLock()
	for _, inst := range m.plugins {
		inst.stop()
	}
	m.mu.RUnlock()
}

// List 列出所有插件状态
func (m *Manager) List() []PluginStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var statuses []PluginStatus
	for _, inst := range m.plugins {
		inst.mu.Lock()
		events := make([]string, 0, len(inst.Events))
		for e := range inst.Events {
			events = append(events, e)
		}
		routes := make([]string, 0, len(inst.Routes))
		for r := range inst.Routes {
			routes = append(routes, r)
		}
		statuses = append(statuses, PluginStatus{
			PluginInfo: inst.Info,
			Enabled:    inst.Enabled,
			Status:     inst.Status,
			Error:      inst.Error,
			Events:     events,
			Routes:     routes,
			Schedules:  len(inst.CronIDs),
			Dir:        inst.Dir,
		})
		inst.mu.Unlock()
	}
	return statuses
}

// Enable 启用插件
func (m *Manager) Enable(name string) error {
	inst, ok := m.getInstance(name)
	if !ok {
		return fmt.Errorf("plugin '%s' not found", name)
	}
	inst.mu.Lock()
	inst.Enabled = true
	inst.mu.Unlock()
	return m.loadPlugin(inst)
}

// Disable 禁用插件
func (m *Manager) Disable(name string) error {
	inst, ok := m.getInstance(name)
	if !ok {
		return fmt.Errorf("plugin '%s' not found", name)
	}
	m.unloadPlugin(inst)
	inst.mu.Lock()
	inst.Enabled = false
	inst.Status = "disabled"
	inst.Error = ""
	inst.mu.Unlock()
	return nil
}

// Reload 重载插件
func (m *Manager) Reload(name string) error {
	inst, ok := m.getInstance(name)
	if !ok {
		return fmt.Errorf("plugin '%s' not found", name)
	}
	m.unloadPlugin(inst)
	return m.loadPlugin(inst)
}

// GetLogs 获取插件日志
func (m *Manager) GetLogs(name string) ([]string, error) {
	inst, ok := m.getInstance(name)
	if !ok {
		return nil, fmt.Errorf("plugin '%s' not found", name)
	}
	inst.mu.Lock()
	defer inst.mu.Unlock()
	logs := make([]string, len(inst.LogBuffer))
	copy(logs, inst.LogBuffer)
	return logs, nil
}

// EmitEvent 发布事件给所有插件
func (m *Manager) EmitEvent(event string, data interface{}) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for _, inst := range m.plugins {
		inst.mu.Lock()
		handler, ok := inst.Events[event]
		enabled := inst.Enabled && inst.Status == "loaded"
		inst.mu.Unlock()

		if ok && enabled {
			inst.exec(func() {
				if _, err := handler(goja.Undefined(), inst.Runtime.ToValue(data)); err != nil {
					m.logger.Warn("plugin event handler error",
						zap.String("plugin", inst.Info.Name),
						zap.String("event", event),
						zap.Error(err))
				}
			})
		}
	}
}

// HandleRoute 处理插件自定义路由
func (m *Manager) HandleRoute(pluginName, method, path string, req map[string]interface{}) (map[string]interface{}, error) {
	inst, ok := m.getInstance(pluginName)
	if !ok {
		return nil, fmt.Errorf("plugin '%s' not found", pluginName)
	}

	key := method + " " + path
	inst.mu.Lock()
	handler, ok := inst.Routes[key]
	inst.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("route not found: %s", key)
	}

	var result map[string]interface{}
	var execErr error

	done := make(chan struct{})
	inst.exec(func() {
		defer close(done)
		val, err := handler(goja.Undefined(), inst.Runtime.ToValue(req))
		if err != nil {
			execErr = err
			return
		}
		if obj := val.Export(); obj != nil {
			if m, ok := obj.(map[string]interface{}); ok {
				result = m
			}
		}
	})

	select {
	case <-done:
		return result, execErr
	case <-time.After(30 * time.Second):
		return nil, fmt.Errorf("plugin route handler timeout")
	}
}

func (m *Manager) getInstance(name string) (*Instance, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	inst, ok := m.plugins[name]
	return inst, ok
}

func (m *Manager) loadAll() {
	if _, err := os.Stat(m.pluginDir); os.IsNotExist(err) {
		return
	}

	entries, err := os.ReadDir(m.pluginDir)
	if err != nil {
		m.logger.Error("read plugins dir", zap.Error(err))
		return
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		dir := filepath.Join(m.pluginDir, entry.Name())
		manifestPath := filepath.Join(dir, "plugin.json")

		data, err := os.ReadFile(manifestPath)
		if err != nil {
			continue // 没有 plugin.json 的目录跳过
		}

		var info PluginInfo
		if err := json.Unmarshal(data, &info); err != nil {
			m.logger.Warn("invalid plugin.json", zap.String("dir", entry.Name()), zap.Error(err))
			continue
		}

		inst := &Instance{
			Info:    info,
			Dir:     dir,
			Enabled: true,
			Status:  "disabled",
			Events:  make(map[string]goja.Callable),
			Routes:  make(map[string]goja.Callable),
			execCh:  make(chan func(), 64),
			stopCh:  make(chan struct{}),
		}

		m.mu.Lock()
		m.plugins[info.Name] = inst
		m.mu.Unlock()

		// 启动执行 goroutine
		go inst.execLoop()

		if err := m.loadPlugin(inst); err != nil {
			m.logger.Warn("plugin load failed", zap.String("name", info.Name), zap.Error(err))
		} else {
			m.logger.Info("plugin loaded", zap.String("name", info.Name))
		}
	}
}

func (m *Manager) loadPlugin(inst *Instance) error {
	inst.mu.Lock()
	entryFile := inst.Info.Entry
	if entryFile == "" {
		entryFile = "index.js"
	}
	scriptPath := filepath.Join(inst.Dir, entryFile)
	inst.mu.Unlock()

	code, err := os.ReadFile(scriptPath)
	if err != nil {
		inst.mu.Lock()
		inst.Status = "error"
		inst.Error = "entry file not found: " + err.Error()
		inst.mu.Unlock()
		return err
	}

	// 创建新 Runtime
	rt := goja.New()
	rt.SetFieldNameMapper(goja.TagFieldNameMapper("json", true))

	inst.mu.Lock()
	inst.Runtime = rt
	inst.Events = make(map[string]goja.Callable)
	inst.Routes = make(map[string]goja.Callable)
	inst.mu.Unlock()

	// 注入 API (按权限)
	m.injectAPIs(inst)

	// 执行插件代码
	done := make(chan error, 1)
	inst.exec(func() {
		_, err := rt.RunString(string(code))
		done <- err
	})

	select {
	case err := <-done:
		if err != nil {
			inst.mu.Lock()
			inst.Status = "error"
			inst.Error = err.Error()
			inst.mu.Unlock()
			return err
		}
	case <-time.After(30 * time.Second):
		inst.mu.Lock()
		inst.Status = "error"
		inst.Error = "initialization timeout"
		inst.mu.Unlock()
		return fmt.Errorf("plugin init timeout")
	}

	inst.mu.Lock()
	inst.Status = "loaded"
	inst.Error = ""
	inst.mu.Unlock()

	// 仅对当前插件触发 startup 事件 (不广播给所有插件)
	inst.mu.Lock()
	handler, hasStartup := inst.Events["app.startup"]
	inst.mu.Unlock()
	if hasStartup {
		inst.exec(func() {
			handler(goja.Undefined(), inst.Runtime.ToValue(nil))
		})
	}

	return nil
}

func (m *Manager) unloadPlugin(inst *Instance) {
	// 先停止 execLoop goroutine
	inst.stop()

	inst.mu.Lock()
	// 清除 cron 任务
	for _, id := range inst.CronIDs {
		m.cron.Remove(id)
	}
	inst.CronIDs = nil
	inst.Events = make(map[string]goja.Callable)
	inst.Routes = make(map[string]goja.Callable)
	inst.Runtime = nil

	// 重建 channels 供 reload 使用
	inst.execCh = make(chan func(), 64)
	inst.stopCh = make(chan struct{})
	inst.mu.Unlock()

	// 重启 execLoop
	go inst.execLoop()
}

// Instance methods

// exec 提交函数到串行执行队列, 返回 false 表示队列满
func (inst *Instance) exec(fn func()) bool {
	select {
	case inst.execCh <- fn:
		return true
	case <-inst.stopCh:
		return false
	case <-time.After(5 * time.Second):
		inst.addLog("[WARN] exec queue full, task dropped")
		return false
	}
}

func (inst *Instance) execLoop() {
	for {
		select {
		case fn := <-inst.execCh:
			fn()
		case <-inst.stopCh:
			return
		}
	}
}

func (inst *Instance) stop() {
	inst.mu.Lock()
	defer inst.mu.Unlock()
	select {
	case <-inst.stopCh:
		// 已关闭
	default:
		close(inst.stopCh)
	}
}

func (inst *Instance) addLog(msg string) {
	inst.mu.Lock()
	defer inst.mu.Unlock()
	inst.LogBuffer = append(inst.LogBuffer, fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), msg))
	if len(inst.LogBuffer) > 500 {
		inst.LogBuffer = inst.LogBuffer[len(inst.LogBuffer)-500:]
	}
}
