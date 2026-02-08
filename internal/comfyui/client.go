package comfyui

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"go.uber.org/zap"

	"llmWebTools/internal/config"
	"llmWebTools/internal/ws"
)

// Client ComfyUI HTTP + WebSocket 客户端
type Client struct {
	logger   *zap.Logger
	wsHub    *ws.Hub
	mu       sync.Mutex
	wsConn   *websocket.Conn
	stopCh   chan struct{}
	clientID string
}

// httpClient 带超时的 HTTP 客户端 (避免使用无超时的 http.DefaultClient)
var httpClient = &http.Client{Timeout: 30 * time.Second}

// NewClient 创建 ComfyUI 客户端
func NewClient(logger *zap.Logger, wsHub *ws.Hub) *Client {
	return &Client{
		logger:   logger,
		wsHub:    wsHub,
		clientID: fmt.Sprintf("llmwebtools-%d", time.Now().UnixNano()),
	}
}

func (c *Client) endpoint() string {
	cfg := config.Get()
	ep := cfg.ComfyUI.Endpoint
	if ep == "" {
		ep = "http://localhost:8188"
	}
	return strings.TrimRight(ep, "/")
}

// authHeader 返回认证头名称和值, 空值表示无认证
func (c *Client) authHeader() (string, string) {
	cfg := config.Get()
	key := cfg.ComfyUI.APIKey
	if key == "" {
		return "", ""
	}
	header := cfg.ComfyUI.AuthHeader
	if header == "" {
		header = "Authorization"
	}
	// 如果使用默认 Authorization 头, 自动加 Bearer 前缀
	value := key
	if header == "Authorization" && !strings.HasPrefix(key, "Bearer ") {
		value = "Bearer " + key
	}
	return header, value
}

// newRequest 创建带认证的 HTTP 请求
func (c *Client) newRequest(method, url string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		return nil, err
	}
	if header, value := c.authHeader(); header != "" {
		req.Header.Set(header, value)
	}
	return req, nil
}

func (c *Client) wsEndpoint() string {
	ep := c.endpoint()
	ep = strings.Replace(ep, "http://", "ws://", 1)
	ep = strings.Replace(ep, "https://", "wss://", 1)
	return ep + "/ws?clientId=" + c.clientID
}

// HealthCheck 检查 ComfyUI 连接
func (c *Client) HealthCheck() error {
	client := &http.Client{Timeout: 5 * time.Second}
	req, err := c.newRequest("GET", c.endpoint()+"/system_stats", nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("cannot connect to ComfyUI: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("ComfyUI returned status %d", resp.StatusCode)
	}
	return nil
}

// QueuePrompt 提交工作流执行
func (c *Client) QueuePrompt(workflow json.RawMessage) (*PromptResponse, error) {
	body := map[string]interface{}{
		"prompt":    workflow,
		"client_id": c.clientID,
	}
	data, _ := json.Marshal(body)

	req, err := c.newRequest("POST", c.endpoint()+"/prompt", strings.NewReader(string(data)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("submit prompt: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("ComfyUI error (%d): %s", resp.StatusCode, string(errBody))
	}

	var result PromptResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}
	return &result, nil
}

// GetQueue 查询队列状态
func (c *Client) GetQueue() (*QueueStatus, error) {
	req, err := c.newRequest("GET", c.endpoint()+"/queue", nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var result QueueStatus
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetHistory 获取历史记录
func (c *Client) GetHistory(maxItems int) (json.RawMessage, error) {
	u := fmt.Sprintf("%s/history?max_items=%d", c.endpoint(), maxItems)
	req, err := c.newRequest("GET", u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024)) // 2MB limit
	if err != nil {
		return nil, err
	}
	return json.RawMessage(data), nil
}

// GetImage 代理获取图片 (stream 直接转发, 不写盘)
func (c *Client) GetImage(filename, subfolder, imageType string) (*http.Response, error) {
	params := url.Values{}
	params.Set("filename", filename)
	if subfolder != "" {
		params.Set("subfolder", subfolder)
	}
	if imageType != "" {
		params.Set("type", imageType)
	}
	req, err := c.newRequest("GET", c.endpoint()+"/view?"+params.Encode(), nil)
	if err != nil {
		return nil, err
	}
	return httpClient.Do(req)
}

// ConnectWS 连接 ComfyUI WebSocket, 监听执行进度
func (c *Client) ConnectWS() {
	c.mu.Lock()
	if c.stopCh != nil {
		close(c.stopCh)
	}
	c.stopCh = make(chan struct{})
	stopCh := c.stopCh
	c.mu.Unlock()

	go c.wsLoop(stopCh)
}

// DisconnectWS 断开 WebSocket
func (c *Client) DisconnectWS() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.stopCh != nil {
		close(c.stopCh)
		c.stopCh = nil
	}
	if c.wsConn != nil {
		c.wsConn.Close()
		c.wsConn = nil
	}
}

func (c *Client) wsLoop(stopCh chan struct{}) {
	for {
		select {
		case <-stopCh:
			return
		default:
		}

		wsHeaders := http.Header{}
		if header, value := c.authHeader(); header != "" {
			wsHeaders.Set(header, value)
		}
		conn, _, err := websocket.DefaultDialer.Dial(c.wsEndpoint(), wsHeaders)
		if err != nil {
			c.logger.Debug("ComfyUI WS connect failed, retrying...", zap.Error(err))
			select {
			case <-stopCh:
				return
			case <-time.After(5 * time.Second):
				continue
			}
		}

		c.mu.Lock()
		c.wsConn = conn
		c.mu.Unlock()

		c.logger.Info("Connected to ComfyUI WebSocket")
		c.readWSMessages(conn, stopCh)

		c.mu.Lock()
		c.wsConn = nil
		c.mu.Unlock()

		c.logger.Info("ComfyUI WebSocket disconnected, reconnecting...")
		select {
		case <-stopCh:
			return
		case <-time.After(3 * time.Second):
		}
	}
}

func (c *Client) readWSMessages(conn *websocket.Conn, stopCh chan struct{}) {
	for {
		select {
		case <-stopCh:
			conn.Close()
			return
		default:
		}

		conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		_, msgBytes, err := conn.ReadMessage()
		if err != nil {
			return
		}

		var msg struct {
			Type string          `json:"type"`
			Data json.RawMessage `json:"data"`
		}
		if json.Unmarshal(msgBytes, &msg) != nil {
			continue
		}

		// 转发进度事件给前端
		switch msg.Type {
		case "executing", "execution_start", "execution_cached",
			"progress", "executed", "execution_error",
			"execution_interrupted":
			c.wsHub.Broadcast("comfyui_progress", map[string]interface{}{
				"type": msg.Type,
				"data": msg.Data,
			})
		}
	}
}

// --- 数据类型 ---

// PromptResponse 提交工作流响应
type PromptResponse struct {
	PromptID   string          `json:"prompt_id"`
	Number     int             `json:"number"`
	NodeErrors json.RawMessage `json:"node_errors,omitempty"`
}

// QueueStatus 队列状态
type QueueStatus struct {
	Running []json.RawMessage `json:"queue_running"`
	Pending []json.RawMessage `json:"queue_pending"`
}
