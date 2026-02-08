package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const anthropicAPIVersion = "2023-06-01"

// AnthropicProvider Anthropic Claude Provider
type AnthropicProvider struct {
	id           string
	name         string
	endpoint     string
	apiKey       string
	defaultModel string
	client       *http.Client
	streamClient *http.Client
}

// AnthropicProviderConfig 创建配置
type AnthropicProviderConfig struct {
	ID           string
	Name         string
	Endpoint     string
	APIKey       string
	DefaultModel string
}

// NewAnthropicProvider 创建 Anthropic Provider
func NewAnthropicProvider(cfg AnthropicProviderConfig) *AnthropicProvider {
	endpoint := strings.TrimRight(cfg.Endpoint, "/")
	return &AnthropicProvider{
		id:           cfg.ID,
		name:         cfg.Name,
		endpoint:     endpoint,
		apiKey:       cfg.APIKey,
		defaultModel: cfg.DefaultModel,
		client: &http.Client{
			Timeout: 30 * time.Second,
		},
		streamClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
	}
}

func (p *AnthropicProvider) ID() string   { return p.id }
func (p *AnthropicProvider) Name() string { return p.name }
func (p *AnthropicProvider) Type() string { return "anthropic" }

// anthropicRequest Anthropic Messages API 请求格式
type anthropicRequest struct {
	Model     string             `json:"model"`
	Messages  []anthropicMessage `json:"messages"`
	System    string             `json:"system,omitempty"`
	MaxTokens int                `json:"max_tokens"`
	Stream    bool               `json:"stream,omitempty"`
	Metadata  *struct{}          `json:"metadata,omitempty"`
	Stop      []string           `json:"stop_sequences,omitempty"`
	Temp      *float64           `json:"temperature,omitempty"`
	TopP      *float64           `json:"top_p,omitempty"`
	Tools     []anthropicTool    `json:"tools,omitempty"`
}

type anthropicMessage struct {
	Role    string      `json:"role"`
	Content interface{} `json:"content"`
}

type anthropicTool struct {
	Name        string      `json:"name"`
	Description string      `json:"description,omitempty"`
	InputSchema interface{} `json:"input_schema"`
}

// anthropicResponse Anthropic Messages API 响应格式
type anthropicResponse struct {
	ID         string               `json:"id"`
	Type       string               `json:"type"`
	Role       string               `json:"role"`
	Content    []anthropicContent   `json:"content"`
	Model      string               `json:"model"`
	StopReason string               `json:"stop_reason"`
	Usage      anthropicUsage       `json:"usage"`
}

type anthropicContent struct {
	Type  string `json:"type"` // text, tool_use
	Text  string `json:"text,omitempty"`
	ID    string `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
}

type anthropicUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

// ChatCompletion 非流式对话
func (p *AnthropicProvider) ChatCompletion(ctx context.Context, req ChatRequest) (*ChatResponse, error) {
	aReq := p.convertRequest(req, false)

	body, err := json.Marshal(aReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.endpoint+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	p.setHeaders(httpReq)

	resp, err := p.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, p.parseError(resp)
	}

	var aResp anthropicResponse
	if err := json.NewDecoder(resp.Body).Decode(&aResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return p.convertResponse(&aResp), nil
}

// ChatCompletionStream 流式对话
func (p *AnthropicProvider) ChatCompletionStream(ctx context.Context, req ChatRequest) (<-chan StreamEvent, error) {
	aReq := p.convertRequest(req, true)

	body, err := json.Marshal(aReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, "POST", p.endpoint+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	p.setHeaders(httpReq)

	resp, err := p.streamClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return nil, p.parseError(resp)
	}

	ch := make(chan StreamEvent, 32)
	go p.readSSEStream(ctx, resp.Body, ch)
	return ch, nil
}

// ListModels Anthropic 不提供 models 列表 API, 返回已知模型
func (p *AnthropicProvider) ListModels(_ context.Context) ([]Model, error) {
	return []Model{
		{ID: "claude-sonnet-4-20250514", Name: "Claude Sonnet 4"},
		{ID: "claude-opus-4-20250514", Name: "Claude Opus 4"},
		{ID: "claude-3-5-haiku-20241022", Name: "Claude 3.5 Haiku"},
	}, nil
}

// HealthCheck 通过发送极简请求检查连接
func (p *AnthropicProvider) HealthCheck(ctx context.Context) error {
	maxTokens := 1
	_, err := p.ChatCompletion(ctx, ChatRequest{
		Model:     p.defaultModel,
		Messages:  []Message{{Role: "user", Content: "hi"}},
		MaxTokens: &maxTokens,
	})
	return err
}

func (p *AnthropicProvider) setHeaders(req *http.Request) {
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", p.apiKey)
	req.Header.Set("anthropic-version", anthropicAPIVersion)
}

func (p *AnthropicProvider) convertRequest(req ChatRequest, stream bool) anthropicRequest {
	model := req.Model
	if model == "" {
		model = p.defaultModel
	}

	maxTokens := 4096
	if req.MaxTokens != nil {
		maxTokens = *req.MaxTokens
	}

	aReq := anthropicRequest{
		Model:     model,
		MaxTokens: maxTokens,
		Stream:    stream,
		Temp:      req.Temperature,
		TopP:      req.TopP,
		Stop:      req.Stop,
	}

	// 分离 system 消息, 转换多模态内容格式
	for _, msg := range req.Messages {
		if msg.Role == "system" {
			if s, ok := msg.Content.(string); ok {
				aReq.System = s
			}
			continue
		}
		aReq.Messages = append(aReq.Messages, anthropicMessage{
			Role:    msg.Role,
			Content: convertContentForAnthropic(msg.Content),
		})
	}

	// 转换 tools
	for _, tool := range req.Tools {
		aReq.Tools = append(aReq.Tools, anthropicTool{
			Name:        tool.Function.Name,
			Description: tool.Function.Description,
			InputSchema: tool.Function.Parameters,
		})
	}

	return aReq
}

func (p *AnthropicProvider) convertResponse(aResp *anthropicResponse) *ChatResponse {
	var content string
	var toolCalls []ToolCall

	for _, c := range aResp.Content {
		switch c.Type {
		case "text":
			content += c.Text
		case "tool_use":
			toolCalls = append(toolCalls, ToolCall{
				ID:   c.ID,
				Type: "function",
				Function: ToolCallFunction{
					Name:      c.Name,
					Arguments: string(c.Input),
				},
			})
		}
	}

	finishReason := "stop"
	if aResp.StopReason == "end_turn" {
		finishReason = "stop"
	} else if aResp.StopReason == "tool_use" {
		finishReason = "tool_calls"
	} else if aResp.StopReason == "max_tokens" {
		finishReason = "length"
	}

	return &ChatResponse{
		ID:    aResp.ID,
		Model: aResp.Model,
		Choices: []Choice{
			{
				Index: 0,
				Message: Message{
					Role:      "assistant",
					Content:   content,
					ToolCalls: toolCalls,
				},
				FinishReason: finishReason,
			},
		},
		Usage: &Usage{
			PromptTokens:     aResp.Usage.InputTokens,
			CompletionTokens: aResp.Usage.OutputTokens,
			TotalTokens:      aResp.Usage.InputTokens + aResp.Usage.OutputTokens,
		},
	}
}

// readSSEStream 读取 Anthropic SSE 流
func (p *AnthropicProvider) readSSEStream(ctx context.Context, body io.ReadCloser, ch chan<- StreamEvent) {
	defer close(ch)
	defer body.Close()

	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	var msgID, model string

	for scanner.Scan() {
		select {
		case <-ctx.Done():
			ch <- StreamEvent{Err: ctx.Err()}
			return
		default:
		}

		line := scanner.Text()
		if line == "" || !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")

		var event struct {
			Type         string               `json:"type"`
			Message      *anthropicResponse    `json:"message,omitempty"`
			Index        int                   `json:"index"`
			ContentBlock *anthropicContent     `json:"content_block,omitempty"`
			Delta        *struct {
				Type       string `json:"type"`
				Text       string `json:"text,omitempty"`
				StopReason string `json:"stop_reason,omitempty"`
			} `json:"delta,omitempty"`
		}

		if err := json.Unmarshal([]byte(data), &event); err != nil {
			continue // 跳过无法解析的事件
		}

		switch event.Type {
		case "message_start":
			if event.Message != nil {
				msgID = event.Message.ID
				model = event.Message.Model
			}

		case "content_block_delta":
			if event.Delta != nil && event.Delta.Text != "" {
				ch <- StreamEvent{
					Chunk: &ChatChunk{
						ID:    msgID,
						Model: model,
						Choices: []ChunkChoice{
							{
								Index: 0,
								Delta: ChunkDelta{Content: event.Delta.Text},
							},
						},
					},
				}
			}

		case "message_delta":
			if event.Delta != nil && event.Delta.StopReason != "" {
				finishReason := "stop"
				if event.Delta.StopReason == "tool_use" {
					finishReason = "tool_calls"
				} else if event.Delta.StopReason == "max_tokens" {
					finishReason = "length"
				}
				ch <- StreamEvent{
					Chunk: &ChatChunk{
						ID:    msgID,
						Model: model,
						Choices: []ChunkChoice{
							{
								Index:        0,
								Delta:        ChunkDelta{},
								FinishReason: &finishReason,
							},
						},
					},
				}
			}

		case "message_stop":
			ch <- StreamEvent{Done: true}
			return
		}
	}

	if err := scanner.Err(); err != nil {
		ch <- StreamEvent{Err: fmt.Errorf("read stream: %w", err)}
	}
}

func (p *AnthropicProvider) parseError(resp *http.Response) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	var errResp struct {
		Error struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &errResp) == nil && errResp.Error.Message != "" {
		return &ProviderError{
			StatusCode: resp.StatusCode,
			Type:       errResp.Error.Type,
			Message:    errResp.Error.Message,
		}
	}
	return &ProviderError{
		StatusCode: resp.StatusCode,
		Message:    string(body),
	}
}

// convertContentForAnthropic 将 OpenAI 多模态格式转为 Anthropic 格式
// OpenAI:    [{type:"text",text:"..."}, {type:"image_url",image_url:{url:"data:image/jpeg;base64,..."}}]
// Anthropic: [{type:"text",text:"..."}, {type:"image",source:{type:"base64",media_type:"image/jpeg",data:"..."}}]
func convertContentForAnthropic(content interface{}) interface{} {
	// 纯文本直接返回
	if _, ok := content.(string); ok {
		return content
	}

	parts, ok := content.([]interface{})
	if !ok {
		return content
	}

	var result []map[string]interface{}
	for _, part := range parts {
		partMap, ok := part.(map[string]interface{})
		if !ok {
			continue
		}
		partType, _ := partMap["type"].(string)

		switch partType {
		case "text":
			result = append(result, map[string]interface{}{
				"type": "text",
				"text": partMap["text"],
			})
		case "image_url":
			// 从 OpenAI image_url 格式提取 base64 转为 Anthropic image 格式
			imageURL, _ := partMap["image_url"].(map[string]interface{})
			url, _ := imageURL["url"].(string)
			if strings.HasPrefix(url, "data:") {
				// 解析 data URL: "data:image/jpeg;base64,/9j/4AAQ..."
				commaIdx := strings.IndexByte(url, ',')
				if commaIdx > 0 {
					header := url[5:commaIdx] // "image/jpeg;base64"
					data := url[commaIdx+1:]
					mediaType := strings.TrimSuffix(header, ";base64")
					result = append(result, map[string]interface{}{
						"type": "image",
						"source": map[string]interface{}{
							"type":       "base64",
							"media_type": mediaType,
							"data":       data,
						},
					})
				}
			}
		default:
			result = append(result, partMap)
		}
	}

	if len(result) > 0 {
		return result
	}
	return content
}
