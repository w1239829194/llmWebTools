package comfyui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"llmWebTools/internal/config"
)

// Workflow 工作流模板
type Workflow struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Workflow    json.RawMessage `json:"workflow"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// WorkflowMeta 工作流元信息 (不含完整 workflow 数据)
type WorkflowMeta struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// WorkflowStore 工作流存储
type WorkflowStore struct {
	dir string
}

// NewWorkflowStore 创建工作流存储
func NewWorkflowStore() *WorkflowStore {
	cfg := config.Get()
	dir := filepath.Join(cfg.DataDir, "workflows")
	os.MkdirAll(dir, 0755)
	return &WorkflowStore{dir: dir}
}

// List 列出所有工作流模板
func (s *WorkflowStore) List() ([]WorkflowMeta, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}

	var metas []WorkflowMeta
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}

		wf, err := s.loadFile(filepath.Join(s.dir, entry.Name()))
		if err != nil {
			continue
		}
		metas = append(metas, WorkflowMeta{
			ID:          wf.ID,
			Name:        wf.Name,
			Description: wf.Description,
			CreatedAt:   wf.CreatedAt,
			UpdatedAt:   wf.UpdatedAt,
		})
	}
	return metas, nil
}

// Get 获取指定工作流
func (s *WorkflowStore) Get(id string) (*Workflow, error) {
	path := filepath.Join(s.dir, id+".json")
	return s.loadFile(path)
}

// Save 保存工作流
func (s *WorkflowStore) Save(wf *Workflow) error {
	if wf.ID == "" {
		return fmt.Errorf("workflow ID is required")
	}
	now := time.Now()
	if wf.CreatedAt.IsZero() {
		wf.CreatedAt = now
	}
	wf.UpdatedAt = now

	data, err := json.MarshalIndent(wf, "", "  ")
	if err != nil {
		return err
	}

	// 原子写入
	path := filepath.Join(s.dir, wf.ID+".json")
	tmpPath := path + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0644); err != nil {
		return err
	}
	return os.Rename(tmpPath, path)
}

// Delete 删除工作流
func (s *WorkflowStore) Delete(id string) error {
	path := filepath.Join(s.dir, id+".json")
	return os.Remove(path)
}

func (s *WorkflowStore) loadFile(path string) (*Workflow, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var wf Workflow
	if err := json.Unmarshal(data, &wf); err != nil {
		return nil, err
	}
	return &wf, nil
}
