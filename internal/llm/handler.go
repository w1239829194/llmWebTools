package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"llmWebTools/internal/config"
	"llmWebTools/internal/server"
)

// Handler LLM API 路由处理
type Handler struct {
	router *Router
	logger *zap.Logger
}

// NewHandler 创建 Handler
func NewHandler(router *Router, logger *zap.Logger) *Handler {
	return &Handler{router: router, logger: logger}
}

// RegisterRoutes 注册 API 路由
func (h *Handler) RegisterRoutes(r chi.Router) {
	// Chat completions
	r.Post("/chat/completions", h.handleChatCompletions)

	// Provider CRUD
	r.Get("/llm/providers", h.handleListProviders)
	r.Post("/llm/providers", h.handleAddProvider)
	r.Get("/llm/providers/{id}/models", h.handleListModels)
	r.Get("/llm/providers/{id}/health", h.handleHealthCheck)
	r.Put("/llm/providers/{id}", h.handleUpdateProvider)
	r.Delete("/llm/providers/{id}", h.handleDeleteProvider)
}

// handleChatCompletions POST /api/chat/completions
func (h *Handler) handleChatCompletions(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ChatRequest
		Provider string `json:"provider"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		server.JSONBadRequest(w, "invalid request body: "+err.Error())
		return
	}

	// 确定 Provider
	providerID := req.Provider
	if providerID == "" {
		cfg := config.Get()
		providerID = cfg.LLM.DefaultProvider
	}
	if providerID == "" {
		server.JSONBadRequest(w, "no provider specified and no default provider configured")
		return
	}

	p, ok := h.router.Get(providerID)
	if !ok {
		server.JSONNotFound(w, fmt.Sprintf("provider '%s' not found", providerID))
		return
	}

	// 流式 or 非流式
	if req.Stream {
		h.handleStreamResponse(w, r, p, req.ChatRequest)
	} else {
		h.handleNormalResponse(w, r, p, req.ChatRequest)
	}
}

func (h *Handler) handleNormalResponse(w http.ResponseWriter, r *http.Request, p Provider, req ChatRequest) {
	resp, err := p.ChatCompletion(r.Context(), req)
	if err != nil {
		h.handleProviderError(w, err)
		return
	}
	server.JSONOk(w, resp)
}

func (h *Handler) handleStreamResponse(w http.ResponseWriter, r *http.Request, p Provider, req ChatRequest) {
	// 先检查 flusher 支持, 在 WriteHeader 之前
	flusher, ok := w.(http.Flusher)
	if !ok {
		server.JSONInternalError(w, "streaming not supported")
		return
	}

	ch, err := p.ChatCompletionStream(r.Context(), req)
	if err != nil {
		h.handleProviderError(w, err)
		return
	}

	// SSE 响应头
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-ch:
			if !ok {
				return
			}

			if event.Err != nil {
				// 流中错误, 发送错误事件
				errData, _ := json.Marshal(map[string]string{"error": event.Err.Error()})
				fmt.Fprintf(w, "data: %s\n\n", errData)
				flusher.Flush()
				return
			}

			if event.Done {
				fmt.Fprintf(w, "data: [DONE]\n\n")
				flusher.Flush()
				return
			}

			if event.Chunk != nil {
				data, err := json.Marshal(event.Chunk)
				if err != nil {
					continue
				}
				fmt.Fprintf(w, "data: %s\n\n", data)
				flusher.Flush()
			}
		}
	}
}

// handleListProviders GET /api/llm/providers
func (h *Handler) handleListProviders(w http.ResponseWriter, _ *http.Request) {
	infos := h.router.List()
	server.JSONOk(w, infos)
}

// handleAddProvider POST /api/llm/providers
func (h *Handler) handleAddProvider(w http.ResponseWriter, r *http.Request) {
	var pc config.ProviderConfig
	if err := json.NewDecoder(r.Body).Decode(&pc); err != nil {
		server.JSONBadRequest(w, "invalid request body: "+err.Error())
		return
	}

	if pc.ID == "" || pc.Type == "" {
		server.JSONBadRequest(w, "id and type are required")
		return
	}

	if err := h.router.Add(pc); err != nil {
		server.JSONInternalError(w, err.Error())
		return
	}

	h.logger.Info("provider added", zap.String("id", pc.ID), zap.String("type", pc.Type))
	server.JSONCreated(w, map[string]string{"id": pc.ID})
}

// handleUpdateProvider PUT /api/llm/providers/{id}
func (h *Handler) handleUpdateProvider(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var incoming config.ProviderConfig
	if err := json.NewDecoder(r.Body).Decode(&incoming); err != nil {
		server.JSONBadRequest(w, "invalid request body: "+err.Error())
		return
	}
	incoming.ID = id

	// 合并: 以已有配置为基础, 用前端传入的非零值覆盖
	cfg := config.Get()
	var existing config.ProviderConfig
	for _, p := range cfg.LLM.Providers {
		if p.ID == id {
			existing = p
			break
		}
	}

	merged := existing
	merged.ID = id
	if incoming.Type != "" {
		merged.Type = incoming.Type
	}
	if incoming.Name != "" {
		merged.Name = incoming.Name
	}
	if incoming.Endpoint != "" {
		merged.Endpoint = incoming.Endpoint
	}
	if incoming.APIKey != "" {
		merged.APIKey = incoming.APIKey
	}
	if incoming.DefaultModel != "" {
		merged.DefaultModel = incoming.DefaultModel
	}
	if incoming.ProcessID != "" {
		merged.ProcessID = incoming.ProcessID
	}
	if incoming.ExtraHeaders != nil {
		merged.ExtraHeaders = incoming.ExtraHeaders
	}

	if err := h.router.Update(merged); err != nil {
		server.JSONInternalError(w, err.Error())
		return
	}

	h.logger.Info("provider updated", zap.String("id", id))
	server.JSONOk(w, map[string]string{"id": id})
}

// handleDeleteProvider DELETE /api/llm/providers/{id}
func (h *Handler) handleDeleteProvider(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if err := h.router.Remove(id); err != nil {
		server.JSONInternalError(w, err.Error())
		return
	}

	h.logger.Info("provider deleted", zap.String("id", id))
	server.JSONOk(w, map[string]string{"id": id})
}

// handleListModels GET /api/llm/providers/{id}/models
func (h *Handler) handleListModels(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, ok := h.router.Get(id)
	if !ok {
		server.JSONNotFound(w, fmt.Sprintf("provider '%s' not found", id))
		return
	}

	ctx2, cancel := context.WithTimeout(r.Context(), h.clientTimeout())
	defer cancel()

	models, err := p.ListModels(ctx2)
	if err != nil {
		h.handleProviderError(w, err)
		return
	}

	server.JSONOk(w, models)
}

// handleHealthCheck GET /api/llm/providers/{id}/health
func (h *Handler) handleHealthCheck(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	p, ok := h.router.Get(id)
	if !ok {
		server.JSONNotFound(w, fmt.Sprintf("provider '%s' not found", id))
		return
	}

	ctx2, cancel := context.WithTimeout(r.Context(), h.clientTimeout())
	defer cancel()

	if err := p.HealthCheck(ctx2); err != nil {
		server.JSONOk(w, map[string]interface{}{
			"healthy": false,
			"error":   err.Error(),
		})
		return
	}

	server.JSONOk(w, map[string]interface{}{
		"healthy": true,
	})
}

func (h *Handler) handleProviderError(w http.ResponseWriter, err error) {
	if pe, ok := err.(*ProviderError); ok {
		status := pe.StatusCode
		if status == 0 {
			status = http.StatusBadGateway
		}
		server.JSONError(w, status, pe.StatusCode, pe.Message)
		return
	}

	msg := err.Error()
	if strings.Contains(msg, "connection refused") || strings.Contains(msg, "no such host") {
		server.JSONError(w, http.StatusBadGateway, 502, "cannot connect to LLM provider: "+msg)
		return
	}
	if strings.Contains(msg, "context deadline exceeded") || strings.Contains(msg, "timeout") {
		server.JSONError(w, http.StatusGatewayTimeout, 504, "LLM provider timeout: "+msg)
		return
	}

	server.JSONInternalError(w, msg)
}

func (h *Handler) clientTimeout() time.Duration {
	return 15 * time.Second
}
