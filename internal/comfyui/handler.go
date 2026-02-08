package comfyui

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"llmWebTools/internal/server"
)

// Handler ComfyUI API 路由处理
type Handler struct {
	client    *Client
	workflows *WorkflowStore
	logger    *zap.Logger
}

// NewHandler 创建 Handler
func NewHandler(client *Client, workflows *WorkflowStore, logger *zap.Logger) *Handler {
	return &Handler{client: client, workflows: workflows, logger: logger}
}

// RegisterRoutes 注册 ComfyUI API 路由
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/comfyui/run", h.handleRun)
	r.Get("/comfyui/queue", h.handleQueue)
	r.Get("/comfyui/history", h.handleHistory)
	r.Get("/comfyui/image/{filename}", h.handleImage)
	r.Get("/comfyui/health", h.handleHealth)

	// 工作流 CRUD
	r.Get("/comfyui/workflows", h.handleListWorkflows)
	r.Get("/comfyui/workflows/{id}", h.handleGetWorkflow)
	r.Post("/comfyui/workflows", h.handleCreateWorkflow)
	r.Put("/comfyui/workflows/{id}", h.handleUpdateWorkflow)
	r.Delete("/comfyui/workflows/{id}", h.handleDeleteWorkflow)
}

// handleRun POST /api/comfyui/run
func (h *Handler) handleRun(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Workflow json.RawMessage `json:"workflow"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		server.JSONBadRequest(w, "invalid request body: "+err.Error())
		return
	}

	if len(req.Workflow) == 0 {
		server.JSONBadRequest(w, "workflow is required")
		return
	}

	result, err := h.client.QueuePrompt(req.Workflow)
	if err != nil {
		server.JSONInternalError(w, err.Error())
		return
	}

	h.logger.Info("ComfyUI workflow submitted", zap.String("prompt_id", result.PromptID))
	server.JSONOk(w, result)
}

// handleQueue GET /api/comfyui/queue
func (h *Handler) handleQueue(w http.ResponseWriter, _ *http.Request) {
	result, err := h.client.GetQueue()
	if err != nil {
		server.JSONInternalError(w, err.Error())
		return
	}
	server.JSONOk(w, result)
}

// handleHistory GET /api/comfyui/history
func (h *Handler) handleHistory(w http.ResponseWriter, _ *http.Request) {
	result, err := h.client.GetHistory(20)
	if err != nil {
		server.JSONInternalError(w, err.Error())
		return
	}
	server.JSONOk(w, result)
}

// handleImage GET /api/comfyui/image/{filename}
func (h *Handler) handleImage(w http.ResponseWriter, r *http.Request) {
	filename := chi.URLParam(r, "filename")
	subfolder := r.URL.Query().Get("subfolder")
	imageType := r.URL.Query().Get("type")

	resp, err := h.client.GetImage(filename, subfolder, imageType)
	if err != nil {
		server.JSONInternalError(w, "failed to fetch image: "+err.Error())
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		server.JSONError(w, resp.StatusCode, resp.StatusCode, "ComfyUI image error")
		return
	}

	// Stream 直接转发
	contentType := resp.Header.Get("Content-Type")
	if contentType != "" {
		w.Header().Set("Content-Type", contentType)
	}
	contentLength := resp.Header.Get("Content-Length")
	if contentLength != "" {
		w.Header().Set("Content-Length", contentLength)
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	io.Copy(w, resp.Body)
}

// handleHealth GET /api/comfyui/health
func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	if err := h.client.HealthCheck(); err != nil {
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

// handleListWorkflows GET /api/comfyui/workflows
func (h *Handler) handleListWorkflows(w http.ResponseWriter, _ *http.Request) {
	metas, err := h.workflows.List()
	if err != nil {
		server.JSONInternalError(w, err.Error())
		return
	}
	server.JSONOk(w, metas)
}

// handleGetWorkflow GET /api/comfyui/workflows/{id}
func (h *Handler) handleGetWorkflow(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	wf, err := h.workflows.Get(id)
	if err != nil {
		server.JSONNotFound(w, "workflow not found")
		return
	}
	server.JSONOk(w, wf)
}

// handleCreateWorkflow POST /api/comfyui/workflows
func (h *Handler) handleCreateWorkflow(w http.ResponseWriter, r *http.Request) {
	var wf Workflow
	if err := json.NewDecoder(r.Body).Decode(&wf); err != nil {
		server.JSONBadRequest(w, "invalid request body: "+err.Error())
		return
	}
	if wf.ID == "" || wf.Name == "" {
		server.JSONBadRequest(w, "id and name are required")
		return
	}

	if err := h.workflows.Save(&wf); err != nil {
		server.JSONInternalError(w, err.Error())
		return
	}

	h.logger.Info("workflow created", zap.String("id", wf.ID))
	server.JSONCreated(w, map[string]string{"id": wf.ID})
}

// handleUpdateWorkflow PUT /api/comfyui/workflows/{id}
func (h *Handler) handleUpdateWorkflow(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var wf Workflow
	if err := json.NewDecoder(r.Body).Decode(&wf); err != nil {
		server.JSONBadRequest(w, "invalid request body: "+err.Error())
		return
	}
	wf.ID = id

	// 保留原创建时间
	existing, _ := h.workflows.Get(id)
	if existing != nil {
		wf.CreatedAt = existing.CreatedAt
	}

	if err := h.workflows.Save(&wf); err != nil {
		server.JSONInternalError(w, err.Error())
		return
	}

	server.JSONOk(w, map[string]string{"id": id})
}

// handleDeleteWorkflow DELETE /api/comfyui/workflows/{id}
func (h *Handler) handleDeleteWorkflow(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.workflows.Delete(id); err != nil {
		server.JSONNotFound(w, "workflow not found")
		return
	}

	h.logger.Info("workflow deleted", zap.String("id", id))
	server.JSONOk(w, map[string]string{"id": id})
}
