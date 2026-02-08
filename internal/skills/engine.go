package skills

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"go.uber.org/zap"

	"llmWebTools/internal/config"
)

// templateVarRegex 匹配 {{.xxx.yyy.zzz}} 格式的占位符
var templateVarRegex = regexp.MustCompile(`\{\{\.([a-zA-Z0-9_.]+)\}\}`)

// ActionExecutor 执行器接口 (由 main.go 注入具体实现)
type ActionExecutor interface {
	LLMChat(ctx context.Context, provider string, messages []map[string]string) (string, error)
	ComfyUIRun(ctx context.Context, workflow string, overrides map[string]interface{}) (string, error)
	MCPCallTool(ctx context.Context, server, tool string, args map[string]interface{}) (interface{}, error)
}

// Engine 技能执行引擎
type Engine struct {
	loader   *Loader
	executor ActionExecutor
	logger   *zap.Logger

	mu   sync.RWMutex
	runs map[string]*RunStatus // 最近运行记录 (内存, LRU)
	order []string             // 按时间排序的 run ID
}

const maxRuns = 100

// NewEngine 创建引擎
func NewEngine(loader *Loader, executor ActionExecutor, logger *zap.Logger) *Engine {
	return &Engine{
		loader:   loader,
		executor: executor,
		logger:   logger,
		runs:     make(map[string]*RunStatus),
	}
}

// Run 执行技能 (异步, ctx 仅用于参数校验阶段, 异步执行使用独立超时 context)
func (e *Engine) Run(_ context.Context, skillName string, inputs map[string]interface{}) (string, error) {
	skill, ok := e.loader.Get(skillName)
	if !ok {
		return "", fmt.Errorf("skill '%s' not found", skillName)
	}

	// 检查 shell.exec 权限
	for _, step := range skill.Steps {
		if step.Action == "shell.exec" {
			cfg := config.Get()
			if !cfg.Skills.AllowShellExec {
				return "", fmt.Errorf("shell.exec is disabled in config (skills.allow_shell_exec)")
			}
		}
	}

	// 创建运行记录
	runID := fmt.Sprintf("%d-%s", time.Now().UnixNano(), skillName)
	run := &RunStatus{
		ID:        runID,
		SkillName: skillName,
		Status:    "running",
		StartedAt: time.Now().UnixMilli(),
	}
	for _, step := range skill.Steps {
		run.Steps = append(run.Steps, StepResult{
			ID:     step.ID,
			Action: step.Action,
			Status: "pending",
		})
	}
	e.storeRun(run)

	// 异步执行 (使用独立 context, 不绑定 HTTP 请求生命周期)
	execCtx, execCancel := context.WithTimeout(context.Background(), 10*time.Minute)
	go func() {
		defer execCancel()
		e.execute(execCtx, skill, inputs, run)
	}()

	return runID, nil
}

// GetRun 查询运行状态
func (e *Engine) GetRun(runID string) (*RunStatus, bool) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	r, ok := e.runs[runID]
	return r, ok
}

func (e *Engine) execute(ctx context.Context, skill *Skill, inputs map[string]interface{}, run *RunStatus) {
	// 构建模板数据
	data := map[string]interface{}{
		"inputs": inputs,
		"steps":  make(map[string]interface{}),
	}
	stepsData := data["steps"].(map[string]interface{})

	for i, step := range skill.Steps {
		e.mu.Lock()
		run.Steps[i].Status = "running"
		e.mu.Unlock()

		result, err := e.executeStep(ctx, step, data)

		e.mu.Lock()
		if err != nil {
			run.Steps[i].Status = "failed"
			run.Steps[i].Error = err.Error()
			run.Status = "failed"
			run.Error = fmt.Sprintf("step '%s' failed: %s", step.ID, err.Error())
			run.CompletedAt = time.Now().UnixMilli()
			// 标记后续步骤为 skipped
			for j := i + 1; j < len(run.Steps); j++ {
				run.Steps[j].Status = "skipped"
			}
			e.mu.Unlock()
			e.logger.Error("skill step failed",
				zap.String("skill", skill.Name),
				zap.String("step", step.ID),
				zap.Error(err))
			return
		}

		run.Steps[i].Status = "completed"
		run.Steps[i].Result = result
		e.mu.Unlock()

		// 存储步骤结果供后续步骤引用
		stepsData[step.ID] = map[string]interface{}{
			"result": result,
		}
	}

	e.mu.Lock()
	run.Status = "completed"
	run.CompletedAt = time.Now().UnixMilli()
	e.mu.Unlock()

	e.logger.Info("skill completed", zap.String("skill", skill.Name), zap.String("run_id", run.ID))
}

func (e *Engine) executeStep(ctx context.Context, step SkillStep, data map[string]interface{}) (interface{}, error) {
	// 模板展开参数
	params, err := e.expandParams(step.Params, data)
	if err != nil {
		return nil, fmt.Errorf("expand params: %w", err)
	}

	switch step.Action {
	case "llm.chat":
		return e.execLLMChat(ctx, params)
	case "comfyui.run":
		return e.execComfyUIRun(ctx, params)
	case "mcp.callTool":
		return e.execMCPCallTool(ctx, params)
	case "shell.exec":
		return e.execShellExec(ctx, params)
	case "http.request":
		return e.execHTTPRequest(ctx, params)
	default:
		return nil, fmt.Errorf("unsupported action: %s", step.Action)
	}
}

func (e *Engine) execLLMChat(ctx context.Context, params map[string]interface{}) (interface{}, error) {
	if e.executor == nil {
		return nil, fmt.Errorf("LLM executor not configured")
	}
	provider, _ := params["provider"].(string)
	messagesRaw, _ := params["messages"].([]interface{})

	var messages []map[string]string
	for _, m := range messagesRaw {
		if msg, ok := m.(map[string]interface{}); ok {
			sm := make(map[string]string)
			for k, v := range msg {
				sm[k] = fmt.Sprintf("%v", v)
			}
			messages = append(messages, sm)
		}
	}
	return e.executor.LLMChat(ctx, provider, messages)
}

func (e *Engine) execComfyUIRun(ctx context.Context, params map[string]interface{}) (interface{}, error) {
	if e.executor == nil {
		return nil, fmt.Errorf("ComfyUI executor not configured")
	}
	workflow, _ := params["workflow"].(string)
	overrides, _ := params["overrides"].(map[string]interface{})
	return e.executor.ComfyUIRun(ctx, workflow, overrides)
}

func (e *Engine) execMCPCallTool(ctx context.Context, params map[string]interface{}) (interface{}, error) {
	if e.executor == nil {
		return nil, fmt.Errorf("MCP executor not configured")
	}
	server, _ := params["server"].(string)
	tool, _ := params["tool"].(string)
	args, _ := params["args"].(map[string]interface{})
	return e.executor.MCPCallTool(ctx, server, tool, args)
}

func (e *Engine) execShellExec(ctx context.Context, params map[string]interface{}) (interface{}, error) {
	command, _ := params["command"].(string)
	if command == "" {
		return nil, fmt.Errorf("command is required")
	}

	// 安全: 工作目录限定在基准目录下
	baseDir := config.GetBaseDir()
	workDir := baseDir
	if wd, ok := params["work_dir"].(string); ok && wd != "" {
		workDir = filepath.Join(baseDir, wd)
		// 防止路径穿越
		absWork, _ := filepath.Abs(workDir)
		absBase, _ := filepath.Abs(baseDir)
		if !strings.HasPrefix(absWork, absBase) {
			return nil, fmt.Errorf("work_dir path traversal not allowed")
		}
	}

	// 使用 context 控制超时 (默认 5 分钟)
	shellCtx, shellCancel := context.WithTimeout(ctx, 5*time.Minute)
	defer shellCancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(shellCtx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(shellCtx, "sh", "-c", command)
	}
	cmd.Dir = workDir

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("command failed: %s\nstderr: %s", err, stderr.String())
	}
	return strings.TrimSpace(stdout.String()), nil
}

func (e *Engine) execHTTPRequest(_ context.Context, params map[string]interface{}) (interface{}, error) {
	method, _ := params["method"].(string)
	if method == "" {
		method = "GET"
	}
	url, _ := params["url"].(string)
	if url == "" {
		return nil, fmt.Errorf("url is required")
	}

	var bodyReader io.Reader
	if body, ok := params["body"]; ok {
		data, _ := json.Marshal(body)
		bodyReader = bytes.NewReader(data)
	}

	req, err := http.NewRequest(strings.ToUpper(method), url, bodyReader)
	if err != nil {
		return nil, err
	}
	if headers, ok := params["headers"].(map[string]interface{}); ok {
		for k, v := range headers {
			req.Header.Set(k, fmt.Sprintf("%v", v))
		}
	}
	if bodyReader != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	return string(data), nil
}

// expandParams 使用简单字符串替换展开参数中的 {{.xxx}} 引用
// 不使用 text/template, 避免模板注入攻击
func (e *Engine) expandParams(params map[string]interface{}, data map[string]interface{}) (map[string]interface{}, error) {
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}

	expanded := templateVarRegex.ReplaceAllStringFunc(string(raw), func(match string) string {
		// 提取路径: {{.inputs.text}} -> inputs.text
		path := templateVarRegex.FindStringSubmatch(match)[1]
		parts := strings.Split(path, ".")

		var current interface{} = data
		for _, part := range parts {
			if m, ok := current.(map[string]interface{}); ok {
				current = m[part]
			} else {
				return match // 无法解析, 保留原文
			}
		}

		if current == nil {
			return ""
		}

		// 转为字符串; 如果值本身包含引号等 JSON 特殊字符, 需要转义
		s := fmt.Sprintf("%v", current)
		// 转义 JSON 字符串中的特殊字符
		escaped, _ := json.Marshal(s)
		// json.Marshal 返回带引号的字符串 "xxx", 去掉外层引号
		return string(escaped[1 : len(escaped)-1])
	})

	var result map[string]interface{}
	if err := json.Unmarshal([]byte(expanded), &result); err != nil {
		return nil, fmt.Errorf("parse expanded params: %w", err)
	}
	return result, nil
}

func (e *Engine) storeRun(run *RunStatus) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.runs[run.ID] = run
	e.order = append(e.order, run.ID)

	// LRU 淘汰
	for len(e.order) > maxRuns {
		oldest := e.order[0]
		e.order = e.order[1:]
		delete(e.runs, oldest)
	}
}
