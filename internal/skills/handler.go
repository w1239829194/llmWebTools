package skills

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.uber.org/zap"

	"llmWebTools/internal/server"
)

// Handler Skills API 路由处理
type Handler struct {
	engine *Engine
	loader *Loader
	logger *zap.Logger
}

// NewHandler 创建 Handler
func NewHandler(engine *Engine, loader *Loader, logger *zap.Logger) *Handler {
	return &Handler{engine: engine, loader: loader, logger: logger}
}

// RegisterRoutes 注册 Skills API 路由
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/skills", h.handleList)
	r.Get("/skills/{name}", h.handleGet)
	r.Post("/skills/{name}/run", h.handleRun)
	r.Get("/skills/{name}/runs/{id}", h.handleGetRun)
}

// handleList GET /api/skills
func (h *Handler) handleList(w http.ResponseWriter, _ *http.Request) {
	skills := h.loader.List()

	type skillSummary struct {
		Name        string       `json:"name"`
		Description string       `json:"description"`
		Inputs      []SkillInput `json:"inputs"`
		StepCount   int          `json:"step_count"`
	}

	var summaries []skillSummary
	for _, s := range skills {
		summaries = append(summaries, skillSummary{
			Name:        s.Name,
			Description: s.Description,
			Inputs:      s.Inputs,
			StepCount:   len(s.Steps),
		})
	}
	server.JSONOk(w, summaries)
}

// handleGet GET /api/skills/{name}
func (h *Handler) handleGet(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	skill, ok := h.loader.Get(name)
	if !ok {
		server.JSONNotFound(w, "skill not found")
		return
	}
	server.JSONOk(w, skill)
}

// handleRun POST /api/skills/{name}/run
func (h *Handler) handleRun(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")

	var body struct {
		Inputs map[string]interface{} `json:"inputs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		body.Inputs = make(map[string]interface{})
	}

	runID, err := h.engine.Run(r.Context(), name, body.Inputs)
	if err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}

	h.logger.Info("skill run started", zap.String("skill", name), zap.String("run_id", runID))
	server.JSONOk(w, map[string]string{"run_id": runID})
}

// handleGetRun GET /api/skills/{name}/runs/{id}
func (h *Handler) handleGetRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	run, ok := h.engine.GetRun(id)
	if !ok {
		server.JSONNotFound(w, "run not found")
		return
	}
	server.JSONOk(w, run)
}
