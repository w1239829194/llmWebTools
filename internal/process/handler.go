package process

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"llmWebTools/internal/server"
)

// Handler 进程管理 API 处理
type Handler struct {
	manager *Manager
	logger  *zap.Logger
}

// NewHandler 创建 Handler
func NewHandler(manager *Manager, logger *zap.Logger) *Handler {
	return &Handler{manager: manager, logger: logger}
}

// RegisterRoutes 注册进程管理 API 路由
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/processes", h.handleListProcesses)
	r.Post("/processes/{name}/start", h.handleStart)
	r.Post("/processes/{name}/stop", h.handleStop)
	r.Post("/processes/{name}/restart", h.handleRestart)
	r.Get("/processes/{name}/status", h.handleStatus)
	r.Get("/processes/{name}/logs", h.handleLogs)
	r.Put("/processes/{name}/config", h.handleUpdateConfig)
}

// handleListProcesses GET /api/processes
func (h *Handler) handleListProcesses(w http.ResponseWriter, _ *http.Request) {
	statuses := h.manager.StatusAll()
	server.JSONOk(w, statuses)
}

// handleStart POST /api/processes/{name}/start
func (h *Handler) handleStart(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if err := h.manager.Start(name); err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}
	h.logger.Info("process started via API", zap.String("name", name))
	server.JSONOk(w, map[string]string{"status": "starting"})
}

// handleStop POST /api/processes/{name}/stop
func (h *Handler) handleStop(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	if err := h.manager.Stop(name); err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}
	h.logger.Info("process stopped via API", zap.String("name", name))
	server.JSONOk(w, map[string]string{"status": "stopped"})
}

// handleRestart POST /api/processes/{name}/restart
func (h *Handler) handleRestart(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	go func() {
		if err := h.manager.Restart(name); err != nil {
			h.logger.Error("restart failed", zap.String("name", name), zap.Error(err))
		}
	}()
	h.logger.Info("process restart initiated via API", zap.String("name", name))
	server.JSONOk(w, map[string]string{"status": "restarting"})
}

// handleStatus GET /api/processes/{name}/status
func (h *Handler) handleStatus(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	status, err := h.manager.Status(name)
	if err != nil {
		server.JSONNotFound(w, err.Error())
		return
	}
	server.JSONOk(w, status)
}

// handleLogs GET /api/processes/{name}/logs?lines=100
func (h *Handler) handleLogs(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	lines := 100
	if l := r.URL.Query().Get("lines"); l != "" {
		if n, err := strconv.Atoi(l); err == nil && n > 0 {
			lines = n
		}
	}

	logs, err := h.manager.GetLogs(name, lines)
	if err != nil {
		server.JSONNotFound(w, err.Error())
		return
	}
	server.JSONOk(w, map[string]interface{}{
		"name":  name,
		"lines": logs,
	})
}

// handleUpdateConfig PUT /api/processes/{name}/config
func (h *Handler) handleUpdateConfig(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	var pc ProcessConfig
	if err := json.NewDecoder(r.Body).Decode(&pc); err != nil {
		server.JSONBadRequest(w, "invalid request body: "+err.Error())
		return
	}

	if err := h.manager.UpdateConfig(name, pc); err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}

	h.logger.Info("process config updated via API", zap.String("name", name))
	server.JSONOk(w, map[string]string{"status": "updated"})
}
