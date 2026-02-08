package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"gopkg.in/yaml.v3"
)

// Config 完整配置结构体
type Config struct {
	Server    ServerConfig    `yaml:"server"`
	Auth      AuthConfig      `yaml:"auth"`
	Log       LogConfig       `yaml:"log"`
	DataDir   string          `yaml:"data_dir"`
	LLM       LLMConfig       `yaml:"llm"`
	Processes ProcessesConfig `yaml:"processes"`
	ComfyUI   ComfyUIConfig   `yaml:"comfyui"`
	OpenClaw  OpenClawConfig  `yaml:"openclaw"`
	MCP       MCPConfig       `yaml:"mcp"`
	Skills    SkillsConfig    `yaml:"skills"`
	Settings  SettingsConfig  `yaml:"settings"`
}

// AuthConfig 用户认证配置 (单用户模式)
type AuthConfig struct {
	Username     string `yaml:"username"`
	PasswordHash string `yaml:"password_hash"`
	JWTSecret    string `yaml:"jwt_secret"`
}

type ServerConfig struct {
	Host      string         `yaml:"host"`
	Port      int            `yaml:"port"`
	AuthToken string         `yaml:"auth_token"`
	APIKeys   []APIKeyConfig `yaml:"api_keys"`
	TLS       TLSConfig      `yaml:"tls"`
	RateLimit int            `yaml:"rate_limit"` // requests per minute, 0 = default (60)
}

// APIKeyConfig 用户创建的 API Key
type APIKeyConfig struct {
	ID        string `yaml:"id" json:"id"`
	Name      string `yaml:"name" json:"name"`
	Key       string `yaml:"key" json:"key"`
	CreatedAt string `yaml:"created_at" json:"created_at"`
}

type TLSConfig struct {
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
}

type LogConfig struct {
	Level      string `yaml:"level"`       // debug, info, warn, error
	MaxSizeMB  int    `yaml:"max_size_mb"` // 单文件最大 MB
	MaxBackups int    `yaml:"max_backups"`
	MaxAgeDays int    `yaml:"max_age_days"`
}

type LLMConfig struct {
	DefaultProvider string           `yaml:"default_provider"`
	Providers       []ProviderConfig `yaml:"providers"`
}

type ProviderConfig struct {
	ID           string            `yaml:"id" json:"id"`
	Type         string            `yaml:"type" json:"type"` // openai_compatible, anthropic
	Name         string            `yaml:"name" json:"name"`
	Endpoint     string            `yaml:"endpoint" json:"endpoint"`
	APIKey       string            `yaml:"api_key" json:"api_key"`
	DefaultModel string            `yaml:"default_model" json:"default_model"`
	ProcessID    string            `yaml:"process_id" json:"process_id,omitempty"`
	ExtraHeaders map[string]string `yaml:"extra_headers" json:"extra_headers,omitempty"`
}

type ProcessConfig struct {
	Enabled            bool              `yaml:"enabled"`
	Executable         string            `yaml:"executable"`
	Args               []string          `yaml:"args"`
	WorkDir            string            `yaml:"work_dir"`
	Env                map[string]string `yaml:"env"`
	AutoStart          bool              `yaml:"auto_start"`
	AutoRestart        bool              `yaml:"auto_restart"`
	HealthCheckURL     string            `yaml:"health_check_url"`
	HealthCheckInterval int              `yaml:"health_check_interval"` // seconds
	StopTimeout        int              `yaml:"stop_timeout"`          // seconds
}

type ProcessesConfig map[string]ProcessConfig

type ComfyUIConfig struct {
	Endpoint   string `yaml:"endpoint"`
	APIKey     string `yaml:"api_key"`
	AuthHeader string `yaml:"auth_header"` // 自定义认证头名称, 默认 Authorization
}

type OpenClawConfig struct {
	Endpoint string `yaml:"endpoint"`
	APIKey   string `yaml:"api_key"`
}

type MCPConfig struct {
	Servers []MCPServerConfig `yaml:"servers"`
}

type MCPServerConfig struct {
	ID        string            `yaml:"id"`
	Name      string            `yaml:"name"`
	Transport string            `yaml:"transport"` // stdio, http
	Command   string            `yaml:"command"`
	Args      []string          `yaml:"args"`
	URL       string            `yaml:"url"`
	Env       map[string]string `yaml:"env"`
	AutoStart bool              `yaml:"auto_start"`
}

type SkillsConfig struct {
	Dir            string `yaml:"dir"`
	AllowShellExec bool   `yaml:"allow_shell_exec"`
}

type SettingsConfig struct {
	FSBrowseWhitelist []string `yaml:"fs_browse_whitelist"`
}

// --- 全局配置管理 ---

var (
	globalConfig atomic.Pointer[Config]
	configNode   *yaml.Node // 保留注释和格式的 AST
	configPath   string     // config.yaml 的完整路径
	baseDir      string     // 基准目录
	writeMu      sync.Mutex // 写文件锁
	envVarRegex  = regexp.MustCompile(`\$\{([^}]+)\}`)
)

// Get 获取当前配置 (无锁)
func Get() *Config {
	return globalConfig.Load()
}

// GetBaseDir 获取基准目录
func GetBaseDir() string {
	return baseDir
}

// GetConfigPath 获取配置文件路径
func GetConfigPath() string {
	return configPath
}

// Init 初始化配置系统
// baseDirOverride: 命令行 --base-dir 参数, 空字符串表示自动选择
func Init(baseDirOverride string) (*Config, error) {
	// 1. 确定基准目录
	var err error
	baseDir, err = resolveBaseDir(baseDirOverride)
	if err != nil {
		return nil, fmt.Errorf("resolve base dir: %w", err)
	}

	// 确保目录存在
	dirs := []string{
		filepath.Join(baseDir, "configs"),
		filepath.Join(baseDir, "data"),
		filepath.Join(baseDir, "data", "workflows"),
		filepath.Join(baseDir, "data", "plugin_store"),
		filepath.Join(baseDir, "data", "logs"),
	}
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0755); err != nil {
			return nil, fmt.Errorf("create dir %s: %w", d, err)
		}
	}

	configPath = filepath.Join(baseDir, "configs", "config.yaml")
	defaultPath := filepath.Join(baseDir, "configs", "config.default.yaml")

	// 2. 如果 config.yaml 不存在, 从 config.default.yaml 复制
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		if _, err := os.Stat(defaultPath); err == nil {
			if err := copyFile(defaultPath, configPath); err != nil {
				return nil, fmt.Errorf("copy default config: %w", err)
			}
		} else {
			// 连默认配置都没有, 创建空配置
			if err := os.WriteFile(configPath, []byte("# LLM Web Tools Configuration\n"), 0600); err != nil {
				return nil, fmt.Errorf("create config: %w", err)
			}
		}
	}

	// 3. 加载配置
	cfg, err := load(configPath)
	if err != nil {
		// 尝试从 .bak 恢复
		bakPath := configPath + ".bak"
		if _, bakErr := os.Stat(bakPath); bakErr == nil {
			cfg, err = load(bakPath)
			if err == nil {
				// 恢复成功, 复制 .bak 到 config.yaml
				_ = copyFile(bakPath, configPath)
				fmt.Fprintf(os.Stderr, "WARNING: config.yaml was corrupted, restored from .bak\n")
			}
		}
		if err != nil {
			return nil, fmt.Errorf("load config: %w", err)
		}
	}

	// 4. 应用默认值
	applyDefaults(cfg)

	// 5. 设置全局配置
	globalConfig.Store(cfg)

	return cfg, nil
}

// Save 保存当前配置到文件 (原子写入, 获取 writeMu)
func Save(cfg *Config) error {
	writeMu.Lock()
	defer writeMu.Unlock()
	return saveLocked(cfg)
}

// saveLocked 在已持有 writeMu 的情况下保存配置 (供 Update 调用)
func saveLocked(cfg *Config) error {
	// 更新 configNode AST
	if configNode == nil {
		configNode = &yaml.Node{}
	}
	updateNodeFromConfig(configNode, cfg)

	// 序列化
	data, err := yaml.Marshal(configNode)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}

	// 备份当前文件
	if _, err := os.Stat(configPath); err == nil {
		bakPath := configPath + ".bak"
		_ = copyFile(configPath, bakPath)
	}

	// 原子写入: write-to-temp + rename
	tmpPath := configPath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0600); err != nil {
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := os.Rename(tmpPath, configPath); err != nil {
		os.Remove(tmpPath)
		return fmt.Errorf("rename config: %w", err)
	}

	// 更新全局配置
	globalConfig.Store(cfg)

	return nil
}

// Update 修改配置: 加锁 -> 创建副本 -> 应用修改函数 -> 原子替换 + 写文件
// 整个读-改-写序列在 writeMu 保护下, 防止 lost update
func Update(fn func(cfg *Config)) error {
	writeMu.Lock()
	defer writeMu.Unlock()

	current := Get()
	if current == nil {
		return fmt.Errorf("config not initialized")
	}

	// 深拷贝 (通过 marshal/unmarshal)
	data, err := yaml.Marshal(current)
	if err != nil {
		return err
	}
	newCfg := &Config{}
	if err := yaml.Unmarshal(data, newCfg); err != nil {
		return err
	}

	fn(newCfg)
	return saveLocked(newCfg)
}

// --- 内部函数 ---

func load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	// 解析为 AST (保留注释和格式)
	node := &yaml.Node{}
	if err := yaml.Unmarshal(data, node); err != nil {
		return nil, fmt.Errorf("parse yaml AST: %w", err)
	}

	// configNode 受 writeMu 保护
	writeMu.Lock()
	configNode = node
	writeMu.Unlock()

	// 展开环境变量后解析为 Config 结构体
	expanded := expandEnvVars(string(data))
	cfg := &Config{}
	if err := yaml.Unmarshal([]byte(expanded), cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	return cfg, nil
}

func expandEnvVars(s string) string {
	return envVarRegex.ReplaceAllStringFunc(s, func(match string) string {
		varName := envVarRegex.FindStringSubmatch(match)[1]
		if val, ok := os.LookupEnv(varName); ok {
			return val
		}
		return match // 保留未解析的变量引用
	})
}

func applyDefaults(cfg *Config) {
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8080
	}
	if cfg.Server.Host == "" {
		cfg.Server.Host = "127.0.0.1"
	}
	if cfg.Log.Level == "" {
		cfg.Log.Level = "info"
	}
	if cfg.Log.MaxSizeMB == 0 {
		cfg.Log.MaxSizeMB = 50
	}
	if cfg.Log.MaxBackups == 0 {
		cfg.Log.MaxBackups = 3
	}
	if cfg.Log.MaxAgeDays == 0 {
		cfg.Log.MaxAgeDays = 30
	}
	if cfg.Server.RateLimit == 0 {
		cfg.Server.RateLimit = 60
	}
	if cfg.DataDir == "" {
		cfg.DataDir = filepath.Join(baseDir, "data")
	}
	if cfg.Skills.Dir == "" {
		cfg.Skills.Dir = filepath.Join(baseDir, "skills")
	}
}

func resolveBaseDir(override string) (string, error) {
	// 优先级 1: 命令行参数
	if override != "" {
		return filepath.Abs(override)
	}

	// 优先级 2: 可执行文件所在目录
	exe, err := os.Executable()
	if err == nil {
		exeDir := filepath.Dir(exe)
		if isWritable(exeDir) {
			return exeDir, nil
		}
	}

	// 优先级 3: 用户目录
	return userDataDir()
}

func userDataDir() (string, error) {
	if runtime.GOOS == "windows" {
		appdata := os.Getenv("APPDATA")
		if appdata == "" {
			return "", fmt.Errorf("APPDATA not set")
		}
		return filepath.Join(appdata, "LLMWebTools"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "llmwebtools"), nil
}

func isWritable(dir string) bool {
	testFile := filepath.Join(dir, ".write_test")
	f, err := os.Create(testFile)
	if err != nil {
		return false
	}
	f.Close()
	os.Remove(testFile)
	return true
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}

	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err = out.Sync(); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func updateNodeFromConfig(node *yaml.Node, cfg *Config) {
	// 重新 marshal 整个 config 到 node (简化实现, 后续可优化为精细更新)
	data, err := yaml.Marshal(cfg)
	if err != nil {
		return
	}
	newNode := &yaml.Node{}
	if err := yaml.Unmarshal(data, newNode); err != nil {
		return
	}
	*node = *newNode
}

// GenerateToken 生成随机 auth token
func GenerateToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "change-me-" + fmt.Sprintf("%d", os.Getpid())
	}
	return hex.EncodeToString(b)
}

// IsSetupRequired 检查是否需要首次设置 (用户名为空)
func IsSetupRequired() bool {
	cfg := Get()
	if cfg == nil {
		return true
	}
	return cfg.Auth.Username == ""
}

// IsExternalBind 检查是否绑定了外部地址
func IsExternalBind() bool {
	cfg := Get()
	if cfg == nil {
		return false
	}
	host := strings.TrimSpace(cfg.Server.Host)
	return host != "" && host != "127.0.0.1" && host != "localhost" && host != "::1"
}

// ListenAddr 返回监听地址
func ListenAddr() string {
	cfg := Get()
	if cfg == nil {
		return "127.0.0.1:8080"
	}
	return fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
}
