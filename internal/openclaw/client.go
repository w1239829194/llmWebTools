package openclaw

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"llmWebTools/internal/config"
)

// Client OpenClaw API 客户端 (接口隔离, 可随 API 变化替换实现)
type Client interface {
	HealthCheck() error
	CreateTask(req CreateTaskRequest) (*Task, error)
	ListTasks(limit, offset int) ([]Task, error)
	GetTask(id string) (*Task, error)
}

// Task 任务
type Task struct {
	ID        string          `json:"id"`
	Prompt    string          `json:"prompt"`
	Status    string          `json:"status"` // pending, running, completed, failed
	Result    json.RawMessage `json:"result,omitempty"`
	Logs      []string        `json:"logs,omitempty"`
	CreatedAt string          `json:"created_at,omitempty"`
	UpdatedAt string          `json:"updated_at,omitempty"`
	Error     string          `json:"error,omitempty"`
}

// CreateTaskRequest 创建任务请求
type CreateTaskRequest struct {
	Prompt string                 `json:"prompt"`
	Params map[string]interface{} `json:"params,omitempty"`
}

// HTTPClient HTTP 实现
type HTTPClient struct {
	endpoint string
	apiKey   string
	client   *http.Client
}

// NewHTTPClient 创建 HTTP 客户端
func NewHTTPClient() *HTTPClient {
	cfg := config.Get()
	return &HTTPClient{
		endpoint: cfg.OpenClaw.Endpoint,
		apiKey:   cfg.OpenClaw.APIKey,
		client:   &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *HTTPClient) getEndpoint() string {
	cfg := config.Get()
	if cfg.OpenClaw.Endpoint != "" {
		return cfg.OpenClaw.Endpoint
	}
	return c.endpoint
}

func (c *HTTPClient) getAPIKey() string {
	cfg := config.Get()
	if cfg.OpenClaw.APIKey != "" {
		return cfg.OpenClaw.APIKey
	}
	return c.apiKey
}

func (c *HTTPClient) HealthCheck() error {
	ep := c.getEndpoint()
	if ep == "" {
		return fmt.Errorf("OpenClaw endpoint not configured")
	}
	req, _ := http.NewRequest("GET", ep+"/health", nil)
	c.setAuth(req)
	resp, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("cannot connect to OpenClaw: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("OpenClaw returned status %d", resp.StatusCode)
	}
	return nil
}

func (c *HTTPClient) CreateTask(taskReq CreateTaskRequest) (*Task, error) {
	ep := c.getEndpoint()
	if ep == "" {
		return nil, fmt.Errorf("OpenClaw endpoint not configured")
	}
	body, _ := json.Marshal(taskReq)
	req, _ := http.NewRequest("POST", ep+"/tasks", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	c.setAuth(req)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("OpenClaw error (%d): %s", resp.StatusCode, string(errBody))
	}

	var task Task
	if err := json.NewDecoder(resp.Body).Decode(&task); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return &task, nil
}

func (c *HTTPClient) ListTasks(limit, offset int) ([]Task, error) {
	ep := c.getEndpoint()
	if ep == "" {
		return nil, fmt.Errorf("OpenClaw endpoint not configured")
	}
	u := fmt.Sprintf("%s/tasks?limit=%d&offset=%d", ep, limit, offset)
	req, _ := http.NewRequest("GET", u, nil)
	c.setAuth(req)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var tasks []Task
	if err := json.NewDecoder(resp.Body).Decode(&tasks); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return tasks, nil
}

func (c *HTTPClient) GetTask(id string) (*Task, error) {
	ep := c.getEndpoint()
	if ep == "" {
		return nil, fmt.Errorf("OpenClaw endpoint not configured")
	}
	req, _ := http.NewRequest("GET", ep+"/tasks/"+id, nil)
	c.setAuth(req)

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == 404 {
		return nil, fmt.Errorf("task not found")
	}

	var task Task
	if err := json.NewDecoder(resp.Body).Decode(&task); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return &task, nil
}

func (c *HTTPClient) setAuth(req *http.Request) {
	key := c.getAPIKey()
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
}
