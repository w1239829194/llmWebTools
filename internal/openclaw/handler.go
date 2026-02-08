package openclaw

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"llmWebTools/internal/server"
)

// Handler OpenClaw API 路由处理
type Handler struct {
	client Client
	logger *zap.Logger
}

// NewHandler 创建 Handler
func NewHandler(client Client, logger *zap.Logger) *Handler {
	return &Handler{client: client, logger: logger}
}

// RegisterRoutes 注册 OpenClaw API 路由
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/openclaw/tasks", h.handleCreateTask)
	r.Get("/openclaw/tasks", h.handleListTasks)
	r.Get("/openclaw/tasks/{id}", h.handleGetTask)
	r.Get("/openclaw/health", h.handleHealth)
}

func (h *Handler) handleCreateTask(w http.ResponseWriter, r *http.Request) {
	var req CreateTaskRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		server.JSONBadRequest(w, "invalid request: "+err.Error())
		return
	}
	if req.Prompt == "" {
		server.JSONBadRequest(w, "prompt is required")
		return
	}

	task, err := h.client.CreateTask(req)
	if err != nil {
		server.JSONInternalError(w, err.Error())
		return
	}

	h.logger.Info("OpenClaw task created", zap.String("id", task.ID))
	server.JSONCreated(w, task)
}

func (h *Handler) handleListTasks(w http.ResponseWriter, _ *http.Request) {
	tasks, err := h.client.ListTasks(50, 0)
	if err != nil {
		server.JSONInternalError(w, err.Error())
		return
	}
	server.JSONOk(w, tasks)
}

func (h *Handler) handleGetTask(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	task, err := h.client.GetTask(id)
	if err != nil {
		server.JSONNotFound(w, err.Error())
		return
	}
	server.JSONOk(w, task)
}

func (h *Handler) handleHealth(w http.ResponseWriter, _ *http.Request) {
	if err := h.client.HealthCheck(); err != nil {
		server.JSONOk(w, map[string]interface{}{"healthy": false, "error": err.Error()})
		return
	}
	server.JSONOk(w, map[string]interface{}{"healthy": true})
}
