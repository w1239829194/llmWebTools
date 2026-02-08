package skills

import (
	"context"
	"encoding/json"
	"fmt"

	"llmWebTools/internal/comfyui"
	"llmWebTools/internal/llm"
	intmcp "llmWebTools/internal/mcp"

	mcpprotocol "github.com/mark3labs/mcp-go/mcp"
)

// DefaultExecutor 默认 action 执行器, 桥接各模块
type DefaultExecutor struct {
	LLMRouter   *llm.Router
	ComfyClient *comfyui.Client
	MCPManager  *intmcp.Manager
}

// LLMChat 调用 LLM
func (e *DefaultExecutor) LLMChat(ctx context.Context, provider string, messages []map[string]string) (string, error) {
	p, ok := e.LLMRouter.Get(provider)
	if !ok {
		// 尝试 default
		p, ok = e.LLMRouter.GetDefault()
		if !ok {
			return "", fmt.Errorf("no LLM provider available")
		}
	}

	var llmMsgs []llm.Message
	for _, m := range messages {
		llmMsgs = append(llmMsgs, llm.Message{
			Role:    m["role"],
			Content: m["content"],
		})
	}

	resp, err := p.ChatCompletion(ctx, llm.ChatRequest{Messages: llmMsgs})
	if err != nil {
		return "", err
	}

	if len(resp.Choices) > 0 {
		if s, ok := resp.Choices[0].Message.Content.(string); ok {
			return s, nil
		}
	}
	return "", fmt.Errorf("empty LLM response")
}

// ComfyUIRun 执行 ComfyUI 工作流
func (e *DefaultExecutor) ComfyUIRun(ctx context.Context, workflow string, overrides map[string]interface{}) (string, error) {
	// workflow 可以是模板名称或 JSON
	var wfData json.RawMessage
	if err := json.Unmarshal([]byte(workflow), &wfData); err != nil {
		// 不是有效 JSON, 当作模板名称处理
		// 这里简化处理, 直接返回错误
		return "", fmt.Errorf("workflow must be valid JSON for now (template lookup not yet wired)")
	}

	result, err := e.ComfyClient.QueuePrompt(wfData)
	if err != nil {
		return "", err
	}
	return result.PromptID, nil
}

// MCPCallTool 调用 MCP Tool
func (e *DefaultExecutor) MCPCallTool(ctx context.Context, server, tool string, args map[string]interface{}) (interface{}, error) {
	c, err := e.MCPManager.GetClient(server)
	if err != nil {
		return nil, err
	}

	req := mcpprotocol.CallToolRequest{}
	req.Params.Name = tool
	req.Params.Arguments = args

	result, err := c.CallTool(ctx, req)
	if err != nil {
		return nil, err
	}
	return result, nil
}
