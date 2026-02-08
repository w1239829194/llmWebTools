package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

// Loader 技能加载器
type Loader struct {
	mu     sync.RWMutex
	skills map[string]*Skill
	dir    string
	logger *zap.Logger
}

// NewLoader 创建加载器
func NewLoader(dir string, logger *zap.Logger) *Loader {
	return &Loader{
		skills: make(map[string]*Skill),
		dir:    dir,
		logger: logger,
	}
}

// Load 从目录加载所有 YAML 技能文件
func (l *Loader) Load() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.skills = make(map[string]*Skill)

	if _, err := os.Stat(l.dir); os.IsNotExist(err) {
		l.logger.Info("skills directory does not exist, skipping", zap.String("dir", l.dir))
		return nil
	}

	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return fmt.Errorf("read skills dir: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || (!strings.HasSuffix(entry.Name(), ".yaml") && !strings.HasSuffix(entry.Name(), ".yml")) {
			continue
		}

		path := filepath.Join(l.dir, entry.Name())
		skill, err := l.loadFile(path)
		if err != nil {
			l.logger.Warn("failed to load skill", zap.String("file", entry.Name()), zap.Error(err))
			continue
		}

		if err := l.validate(skill); err != nil {
			l.logger.Warn("invalid skill", zap.String("name", skill.Name), zap.Error(err))
			continue
		}

		l.skills[skill.Name] = skill
		l.logger.Info("skill loaded", zap.String("name", skill.Name), zap.Int("steps", len(skill.Steps)))
	}

	return nil
}

// Get 获取指定技能
func (l *Loader) Get(name string) (*Skill, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	s, ok := l.skills[name]
	return s, ok
}

// List 列出所有技能
func (l *Loader) List() []*Skill {
	l.mu.RLock()
	defer l.mu.RUnlock()
	result := make([]*Skill, 0, len(l.skills))
	for _, s := range l.skills {
		result = append(result, s)
	}
	return result
}

func (l *Loader) loadFile(path string) (*Skill, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var skill Skill
	if err := yaml.Unmarshal(data, &skill); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}
	return &skill, nil
}

func (l *Loader) validate(skill *Skill) error {
	if skill.Name == "" {
		return fmt.Errorf("skill name is required")
	}
	if len(skill.Steps) == 0 {
		return fmt.Errorf("skill must have at least one step")
	}

	stepIDs := make(map[string]bool)
	for i, step := range skill.Steps {
		if step.ID == "" {
			return fmt.Errorf("step %d: id is required", i)
		}
		if stepIDs[step.ID] {
			return fmt.Errorf("step %d: duplicate id '%s'", i, step.ID)
		}
		stepIDs[step.ID] = true

		if !ValidActions[step.Action] {
			return fmt.Errorf("step '%s': unsupported action '%s'", step.ID, step.Action)
		}
	}
	return nil
}
