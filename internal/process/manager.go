package process

import (
	"fmt"
	"sync"
	"time"

	"go.uber.org/zap"

	"llmWebTools/internal/config"
)

// StatusCallback 状态变更回调
type StatusCallback func(name string, status ProcessStatus)

// Manager 进程管理器
type Manager struct {
	mu        sync.RWMutex
	processes map[string]*ManagedProcess
	logger    *zap.Logger
	onStatus  StatusCallback
}

// ProcessStatus 进程状态
type ProcessStatus struct {
	Name      string    `json:"name"`
	Status    string    `json:"status"` // stopped, starting, running, stopping, error
	PID       int       `json:"pid,omitempty"`
	Uptime    string    `json:"uptime,omitempty"`
	StartedAt *time.Time `json:"started_at,omitempty"`
	Error     string    `json:"error,omitempty"`
	Enabled   bool      `json:"enabled"`
}

// NewManager 创建进程管理器
func NewManager(logger *zap.Logger) *Manager {
	return &Manager{
		processes: make(map[string]*ManagedProcess),
		logger:    logger,
	}
}

// SetStatusCallback 设置状态变更回调 (用于 WebSocket 推送)
func (m *Manager) SetStatusCallback(cb StatusCallback) {
	m.onStatus = cb
}

// LoadFromConfig 从配置加载受管进程
func (m *Manager) LoadFromConfig(cfg *config.Config) {
	m.mu.Lock()
	defer m.mu.Unlock()

	for name, pc := range cfg.Processes {
		if _, exists := m.processes[name]; exists {
			continue // 已存在则跳过
		}

		mp := NewManagedProcess(name, ProcessConfig{
			Enabled:             pc.Enabled,
			Executable:          pc.Executable,
			Args:                pc.Args,
			WorkDir:             pc.WorkDir,
			Env:                 pc.Env,
			AutoStart:           pc.AutoStart,
			AutoRestart:         pc.AutoRestart,
			HealthCheckURL:      pc.HealthCheckURL,
			HealthCheckInterval: pc.HealthCheckInterval,
			StopTimeout:         pc.StopTimeout,
		}, m.logger, func(name string, status string, errMsg string) {
			if m.onStatus != nil {
				m.onStatus(name, ProcessStatus{
					Name:   name,
					Status: status,
					Error:  errMsg,
				})
			}
		})

		m.processes[name] = mp
	}
}

// AutoStartAll 启动所有配置了 auto_start 的进程
func (m *Manager) AutoStartAll() {
	m.mu.RLock()
	defer m.mu.RUnlock()

	for name, mp := range m.processes {
		if mp.config.Enabled && mp.config.AutoStart {
			m.logger.Info("auto-starting process", zap.String("name", name))
			go mp.Start()
		}
	}
}

// Start 启动指定进程
func (m *Manager) Start(name string) error {
	mp, err := m.get(name)
	if err != nil {
		return err
	}
	return mp.Start()
}

// Stop 停止指定进程
func (m *Manager) Stop(name string) error {
	mp, err := m.get(name)
	if err != nil {
		return err
	}
	return mp.Stop()
}

// Restart 重启指定进程
func (m *Manager) Restart(name string) error {
	mp, err := m.get(name)
	if err != nil {
		return err
	}
	return mp.Restart()
}

// Status 查询进程状态
func (m *Manager) Status(name string) (ProcessStatus, error) {
	mp, err := m.get(name)
	if err != nil {
		return ProcessStatus{}, err
	}
	return mp.Status(), nil
}

// StatusAll 查询所有进程状态
func (m *Manager) StatusAll() []ProcessStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	statuses := make([]ProcessStatus, 0, len(m.processes))
	for _, mp := range m.processes {
		statuses = append(statuses, mp.Status())
	}
	return statuses
}

// StopAll 优雅关闭所有进程
func (m *Manager) StopAll() {
	m.mu.RLock()
	names := make([]string, 0, len(m.processes))
	for name := range m.processes {
		names = append(names, name)
	}
	m.mu.RUnlock()

	var wg sync.WaitGroup
	for _, name := range names {
		wg.Add(1)
		go func(n string) {
			defer wg.Done()
			if err := m.Stop(n); err != nil {
				m.logger.Warn("failed to stop process", zap.String("name", n), zap.Error(err))
			}
		}(name)
	}
	wg.Wait()
}

// GetLogs 获取进程日志
func (m *Manager) GetLogs(name string, lines int) ([]string, error) {
	mp, err := m.get(name)
	if err != nil {
		return nil, err
	}
	return mp.GetLogs(lines), nil
}

// UpdateConfig 更新进程配置
func (m *Manager) UpdateConfig(name string, pc ProcessConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	mp, exists := m.processes[name]
	if !exists {
		return fmt.Errorf("process '%s' not found", name)
	}

	// 如果正在运行, 需要先停止
	if mp.IsRunning() {
		return fmt.Errorf("process '%s' is running, stop it first", name)
	}

	mp.config = pc
	return nil
}

func (m *Manager) get(name string) (*ManagedProcess, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	mp, ok := m.processes[name]
	if !ok {
		return nil, fmt.Errorf("process '%s' not found", name)
	}
	return mp, nil
}
