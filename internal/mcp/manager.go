package mcp

import (
	"context"
	"fmt"
	"sync"
	"time"

	mcpclient "github.com/mark3labs/mcp-go/client"
	mcpprotocol "github.com/mark3labs/mcp-go/mcp"
	"go.uber.org/zap"

	"llmWebTools/internal/config"
)

// ServerStatus MCP Server 连接状态
type ServerStatus struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Transport string `json:"transport"` // stdio, http
	Status    string `json:"status"`    // connected, disconnected, connecting, error
	Error     string `json:"error,omitempty"`
}

// ManagedServer 受管 MCP Server 连接
type ManagedServer struct {
	Config config.MCPServerConfig
	Client mcpclient.MCPClient
	Status string
	Error  string
	mu     sync.Mutex
}

// Manager MCP Server 连接管理器
type Manager struct {
	mu      sync.RWMutex
	servers map[string]*ManagedServer
	logger  *zap.Logger
}

// NewManager 创建 MCP 管理器
func NewManager(logger *zap.Logger) *Manager {
	return &Manager{
		servers: make(map[string]*ManagedServer),
		logger:  logger,
	}
}

// LoadFromConfig 从配置加载并连接 MCP Server
func (m *Manager) LoadFromConfig(cfg *config.Config) {
	for _, sc := range cfg.MCP.Servers {
		ms := &ManagedServer{
			Config: sc,
			Status: "disconnected",
		}
		m.mu.Lock()
		m.servers[sc.ID] = ms
		m.mu.Unlock()

		if sc.AutoStart {
			go m.connect(sc.ID)
		}
	}
}

// Connect 连接指定 MCP Server
func (m *Manager) Connect(id string) error {
	return m.connect(id)
}

// Disconnect 断开指定 MCP Server
func (m *Manager) Disconnect(id string) error {
	m.mu.RLock()
	ms, ok := m.servers[id]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("MCP server '%s' not found", id)
	}

	ms.mu.Lock()
	defer ms.mu.Unlock()

	if ms.Client != nil {
		ms.Client.Close()
		ms.Client = nil
	}
	ms.Status = "disconnected"
	ms.Error = ""
	m.logger.Info("MCP server disconnected", zap.String("id", id))
	return nil
}

// Reconnect 重连指定 MCP Server
func (m *Manager) Reconnect(id string) error {
	_ = m.Disconnect(id)
	return m.connect(id)
}

// Add 动态添加 MCP Server
func (m *Manager) Add(sc config.MCPServerConfig) error {
	if sc.ID == "" {
		return fmt.Errorf("MCP server ID is required")
	}

	ms := &ManagedServer{
		Config: sc,
		Status: "disconnected",
	}

	m.mu.Lock()
	m.servers[sc.ID] = ms
	m.mu.Unlock()

	// 持久化到配置
	_ = config.Update(func(cfg *config.Config) {
		cfg.MCP.Servers = append(cfg.MCP.Servers, sc)
	})

	// 自动连接
	go m.connect(sc.ID)
	return nil
}

// Remove 移除 MCP Server
func (m *Manager) Remove(id string) error {
	_ = m.Disconnect(id)

	m.mu.Lock()
	delete(m.servers, id)
	m.mu.Unlock()

	return config.Update(func(cfg *config.Config) {
		for i, s := range cfg.MCP.Servers {
			if s.ID == id {
				cfg.MCP.Servers = append(cfg.MCP.Servers[:i], cfg.MCP.Servers[i+1:]...)
				return
			}
		}
	})
}

// GetClient 获取指定 Server 的 MCP Client
func (m *Manager) GetClient(id string) (mcpclient.MCPClient, error) {
	m.mu.RLock()
	ms, ok := m.servers[id]
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("MCP server '%s' not found", id)
	}

	ms.mu.Lock()
	defer ms.mu.Unlock()
	if ms.Client == nil {
		return nil, fmt.Errorf("MCP server '%s' not connected", id)
	}
	return ms.Client, nil
}

// StatusAll 列出所有 Server 状态
func (m *Manager) StatusAll() []ServerStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var statuses []ServerStatus
	for _, ms := range m.servers {
		ms.mu.Lock()
		statuses = append(statuses, ServerStatus{
			ID:        ms.Config.ID,
			Name:      ms.Config.Name,
			Transport: ms.Config.Transport,
			Status:    ms.Status,
			Error:     ms.Error,
		})
		ms.mu.Unlock()
	}
	return statuses
}

// CloseAll 关闭所有连接
func (m *Manager) CloseAll() {
	m.mu.RLock()
	ids := make([]string, 0, len(m.servers))
	for id := range m.servers {
		ids = append(ids, id)
	}
	m.mu.RUnlock()

	for _, id := range ids {
		_ = m.Disconnect(id)
	}
}

func (m *Manager) connect(id string) error {
	m.mu.RLock()
	ms, ok := m.servers[id]
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("MCP server '%s' not found", id)
	}

	ms.mu.Lock()
	ms.Status = "connecting"
	ms.Error = ""
	cfg := ms.Config
	ms.mu.Unlock()

	m.logger.Info("Connecting to MCP server", zap.String("id", id), zap.String("transport", cfg.Transport))

	var c *mcpclient.Client
	var err error

	switch cfg.Transport {
	case "stdio":
		env := make([]string, 0, len(cfg.Env))
		for k, v := range cfg.Env {
			env = append(env, fmt.Sprintf("%s=%s", k, v))
		}
		c, err = mcpclient.NewStdioMCPClient(cfg.Command, env, cfg.Args...)

	case "http", "streamable_http":
		c, err = mcpclient.NewStreamableHttpClient(cfg.URL)

	case "sse":
		c, err = mcpclient.NewSSEMCPClient(cfg.URL)

	default:
		err = fmt.Errorf("unsupported transport: %s", cfg.Transport)
	}

	if err != nil {
		ms.mu.Lock()
		ms.Status = "error"
		ms.Error = err.Error()
		ms.mu.Unlock()
		m.logger.Error("MCP connect failed", zap.String("id", id), zap.Error(err))
		return err
	}

	// Initialize
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	initReq := mcpprotocol.InitializeRequest{}
	initReq.Params.ClientInfo = mcpprotocol.Implementation{
		Name:    "LLM Web Tools",
		Version: "1.0.0",
	}
	initReq.Params.ProtocolVersion = mcpprotocol.LATEST_PROTOCOL_VERSION

	_, err = c.Initialize(ctx, initReq)
	if err != nil {
		c.Close()
		ms.mu.Lock()
		ms.Status = "error"
		ms.Error = "initialize failed: " + err.Error()
		ms.mu.Unlock()
		m.logger.Error("MCP initialize failed", zap.String("id", id), zap.Error(err))
		return err
	}

	ms.mu.Lock()
	ms.Client = c
	ms.Status = "connected"
	ms.Error = ""
	ms.mu.Unlock()

	m.logger.Info("MCP server connected", zap.String("id", id))
	return nil
}
