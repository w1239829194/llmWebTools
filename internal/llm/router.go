package llm

import (
	"fmt"
	"sync"

	"llmWebTools/internal/config"
)

// Router 管理多个 Provider 实例, 按 ID 路由
type Router struct {
	mu        sync.RWMutex
	providers map[string]Provider
}

// NewRouter 创建 Router
func NewRouter() *Router {
	return &Router{
		providers: make(map[string]Provider),
	}
}

// LoadFromConfig 从配置加载所有 Provider
func (r *Router) LoadFromConfig(cfg *config.Config) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.providers = make(map[string]Provider)

	for _, pc := range cfg.LLM.Providers {
		p, err := createProvider(pc)
		if err != nil {
			return fmt.Errorf("create provider %s: %w", pc.ID, err)
		}
		r.providers[pc.ID] = p
	}
	return nil
}

// Get 获取指定 Provider
func (r *Router) Get(id string) (Provider, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	p, ok := r.providers[id]
	return p, ok
}

// GetDefault 获取默认 Provider
func (r *Router) GetDefault() (Provider, bool) {
	cfg := config.Get()
	if cfg == nil || cfg.LLM.DefaultProvider == "" {
		return nil, false
	}
	return r.Get(cfg.LLM.DefaultProvider)
}

// List 列出所有 Provider 信息 (API Key 脱敏)
func (r *Router) List() []ProviderInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	cfg := config.Get()
	var infos []ProviderInfo
	for _, pc := range cfg.LLM.Providers {
		infos = append(infos, ProviderInfo{
			ID:           pc.ID,
			Type:         pc.Type,
			Name:         pc.Name,
			Endpoint:     pc.Endpoint,
			APIKey:       MaskAPIKey(pc.APIKey),
			DefaultModel: pc.DefaultModel,
			ProcessID:    pc.ProcessID,
			ExtraHeaders: pc.ExtraHeaders,
		})
	}
	return infos
}

// Add 动态添加 Provider
func (r *Router) Add(pc config.ProviderConfig) error {
	p, err := createProvider(pc)
	if err != nil {
		return err
	}

	r.mu.Lock()
	r.providers[pc.ID] = p
	r.mu.Unlock()

	// 持久化到配置文件
	return config.Update(func(cfg *config.Config) {
		cfg.LLM.Providers = append(cfg.LLM.Providers, pc)
	})
}

// Update 更新 Provider
func (r *Router) Update(pc config.ProviderConfig) error {
	p, err := createProvider(pc)
	if err != nil {
		return err
	}

	r.mu.Lock()
	r.providers[pc.ID] = p
	r.mu.Unlock()

	return config.Update(func(cfg *config.Config) {
		for i, existing := range cfg.LLM.Providers {
			if existing.ID == pc.ID {
				cfg.LLM.Providers[i] = pc
				return
			}
		}
		// 如果不存在则添加
		cfg.LLM.Providers = append(cfg.LLM.Providers, pc)
	})
}

// Remove 删除 Provider
func (r *Router) Remove(id string) error {
	r.mu.Lock()
	delete(r.providers, id)
	r.mu.Unlock()

	return config.Update(func(cfg *config.Config) {
		for i, existing := range cfg.LLM.Providers {
			if existing.ID == id {
				cfg.LLM.Providers = append(cfg.LLM.Providers[:i], cfg.LLM.Providers[i+1:]...)
				return
			}
		}
	})
}

// IDs 返回所有 Provider ID
func (r *Router) IDs() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	ids := make([]string, 0, len(r.providers))
	for id := range r.providers {
		ids = append(ids, id)
	}
	return ids
}

func createProvider(pc config.ProviderConfig) (Provider, error) {
	switch pc.Type {
	case "openai_compatible":
		return NewOpenAIProvider(OpenAIProviderConfig{
			ID:           pc.ID,
			Name:         pc.Name,
			Endpoint:     pc.Endpoint,
			APIKey:       pc.APIKey,
			DefaultModel: pc.DefaultModel,
			ExtraHeaders: pc.ExtraHeaders,
		}), nil
	case "anthropic":
		return NewAnthropicProvider(AnthropicProviderConfig{
			ID:           pc.ID,
			Name:         pc.Name,
			Endpoint:     pc.Endpoint,
			APIKey:       pc.APIKey,
			DefaultModel: pc.DefaultModel,
		}), nil
	default:
		return nil, fmt.Errorf("unsupported provider type: %s", pc.Type)
	}
}
