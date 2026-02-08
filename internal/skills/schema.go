package skills

// Skill YAML 技能定义
type Skill struct {
	Name        string      `yaml:"name" json:"name"`
	Description string      `yaml:"description" json:"description"`
	Inputs      []SkillInput `yaml:"inputs" json:"inputs"`
	Steps       []SkillStep  `yaml:"steps" json:"steps"`
}

// SkillInput 技能输入参数定义
type SkillInput struct {
	Name        string `yaml:"name" json:"name"`
	Type        string `yaml:"type" json:"type"` // string, number, boolean
	Description string `yaml:"description" json:"description"`
	Default     string `yaml:"default,omitempty" json:"default,omitempty"`
	Required    *bool  `yaml:"required,omitempty" json:"required,omitempty"`
}

// SkillStep 技能执行步骤
type SkillStep struct {
	ID     string                 `yaml:"id" json:"id"`
	Action string                 `yaml:"action" json:"action"` // llm.chat, comfyui.run, mcp.callTool, shell.exec, http.request
	Params map[string]interface{} `yaml:"params" json:"params"`
}

// --- 运行时类型 ---

// RunStatus 运行状态
type RunStatus struct {
	ID          string       `json:"id"`
	SkillName   string       `json:"skill_name"`
	Status      string       `json:"status"` // pending, running, completed, failed
	Steps       []StepResult `json:"steps"`
	Error       string       `json:"error,omitempty"`
	StartedAt   int64        `json:"started_at"`
	CompletedAt int64        `json:"completed_at,omitempty"`
}

// StepResult 步骤执行结果
type StepResult struct {
	ID     string      `json:"id"`
	Action string      `json:"action"`
	Status string      `json:"status"` // pending, running, completed, failed, skipped
	Result interface{} `json:"result,omitempty"`
	Error  string      `json:"error,omitempty"`
}

// ValidActions 合法的 action 类型
var ValidActions = map[string]bool{
	"llm.chat":     true,
	"comfyui.run":  true,
	"mcp.callTool": true,
	"shell.exec":   true,
	"http.request": true,
}
