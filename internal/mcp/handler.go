package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	mcpprotocol "github.com/mark3labs/mcp-go/mcp"
	"go.uber.org/zap"

	"llmWebTools/internal/config"
	"llmWebTools/internal/server"
)

// Handler MCP API 路由处理
type Handler struct {
	manager *Manager
	logger  *zap.Logger
}

// NewHandler 创建 Handler
func NewHandler(manager *Manager, logger *zap.Logger) *Handler {
	return &Handler{manager: manager, logger: logger}
}

// RegisterRoutes 注册 MCP API 路由
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/mcp/servers", h.handleListServers)
	r.Post("/mcp/servers", h.handleAddServer)
	r.Delete("/mcp/servers/{id}", h.handleRemoveServer)
	r.Post("/mcp/servers/{id}/reconnect", h.handleReconnect)
	r.Get("/mcp/servers/{id}/tools", h.handleListTools)
	r.Post("/mcp/servers/{id}/tools/{name}/call", h.handleCallTool)
	r.Get("/mcp/servers/{id}/resources", h.handleListResources)
	r.Post("/mcp/servers/{id}/resources/read", h.handleReadResource)
	r.Get("/mcp/servers/{id}/prompts", h.handleListPrompts)
	r.Post("/mcp/servers/{id}/prompts/{name}/get", h.handleGetPrompt)
}

func (h *Handler) ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 30*time.Second)
}

// handleListServers GET /api/mcp/servers
func (h *Handler) handleListServers(w http.ResponseWriter, _ *http.Request) {
	statuses := h.manager.StatusAll()
	server.JSONOk(w, statuses)
}

// handleAddServer POST /api/mcp/servers
func (h *Handler) handleAddServer(w http.ResponseWriter, r *http.Request) {
	var sc config.MCPServerConfig
	if err := json.NewDecoder(r.Body).Decode(&sc); err != nil {
		server.JSONBadRequest(w, "invalid request body: "+err.Error())
		return
	}
	if sc.ID == "" || sc.Transport == "" {
		server.JSONBadRequest(w, "id and transport are required")
		return
	}

	if err := h.manager.Add(sc); err != nil {
		server.JSONInternalError(w, err.Error())
		return
	}

	h.logger.Info("MCP server added", zap.String("id", sc.ID))
	server.JSONCreated(w, map[string]string{"id": sc.ID})
}

// handleRemoveServer DELETE /api/mcp/servers/{id}
func (h *Handler) handleRemoveServer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.manager.Remove(id); err != nil {
		server.JSONNotFound(w, err.Error())
		return
	}
	h.logger.Info("MCP server removed", zap.String("id", id))
	server.JSONOk(w, map[string]string{"id": id})
}

// handleReconnect POST /api/mcp/servers/{id}/reconnect
func (h *Handler) handleReconnect(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	go func() {
		if err := h.manager.Reconnect(id); err != nil {
			h.logger.Error("MCP reconnect failed", zap.String("id", id), zap.Error(err))
		}
	}()
	server.JSONOk(w, map[string]string{"status": "reconnecting"})
}

// handleListTools GET /api/mcp/servers/{id}/tools
func (h *Handler) handleListTools(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	c, err := h.manager.GetClient(id)
	if err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}

	ctx, cancel := h.ctx()
	defer cancel()

	result, err := c.ListTools(ctx, mcpprotocol.ListToolsRequest{})
	if err != nil {
		server.JSONInternalError(w, "list tools failed: "+err.Error())
		return
	}
	server.JSONOk(w, result.Tools)
}

// handleCallTool POST /api/mcp/servers/{id}/tools/{name}/call
func (h *Handler) handleCallTool(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	name := chi.URLParam(r, "name")

	c, err := h.manager.GetClient(id)
	if err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}

	var args map[string]interface{}
	if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
		// 空 body 也可以
		args = make(map[string]interface{})
	}

	ctx, cancel := h.ctx()
	defer cancel()

	req := mcpprotocol.CallToolRequest{}
	req.Params.Name = name
	req.Params.Arguments = args

	result, err := c.CallTool(ctx, req)
	if err != nil {
		server.JSONInternalError(w, "call tool failed: "+err.Error())
		return
	}

	h.logger.Info("MCP tool called", zap.String("server", id), zap.String("tool", name))
	server.JSONOk(w, result)
}

// handleListResources GET /api/mcp/servers/{id}/resources
func (h *Handler) handleListResources(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	c, err := h.manager.GetClient(id)
	if err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}

	ctx, cancel := h.ctx()
	defer cancel()

	result, err := c.ListResources(ctx, mcpprotocol.ListResourcesRequest{})
	if err != nil {
		server.JSONInternalError(w, "list resources failed: "+err.Error())
		return
	}
	server.JSONOk(w, result.Resources)
}

// handleReadResource POST /api/mcp/servers/{id}/resources/read
func (h *Handler) handleReadResource(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	c, err := h.manager.GetClient(id)
	if err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}

	var body struct {
		URI string `json:"uri"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		server.JSONBadRequest(w, "invalid request body")
		return
	}

	ctx, cancel := h.ctx()
	defer cancel()

	req := mcpprotocol.ReadResourceRequest{}
	req.Params.URI = body.URI

	result, err := c.ReadResource(ctx, req)
	if err != nil {
		server.JSONInternalError(w, "read resource failed: "+err.Error())
		return
	}
	server.JSONOk(w, result)
}

// handleListPrompts GET /api/mcp/servers/{id}/prompts
func (h *Handler) handleListPrompts(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	c, err := h.manager.GetClient(id)
	if err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}

	ctx, cancel := h.ctx()
	defer cancel()

	result, err := c.ListPrompts(ctx, mcpprotocol.ListPromptsRequest{})
	if err != nil {
		server.JSONInternalError(w, "list prompts failed: "+err.Error())
		return
	}
	server.JSONOk(w, result.Prompts)
}

// handleGetPrompt POST /api/mcp/servers/{id}/prompts/{name}/get
func (h *Handler) handleGetPrompt(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	name := chi.URLParam(r, "name")

	c, err := h.manager.GetClient(id)
	if err != nil {
		server.JSONBadRequest(w, err.Error())
		return
	}

	var args map[string]string
	if err := json.NewDecoder(r.Body).Decode(&args); err != nil {
		args = make(map[string]string)
	}

	ctx, cancel := h.ctx()
	defer cancel()

	req := mcpprotocol.GetPromptRequest{}
	req.Params.Name = name
	req.Params.Arguments = args

	result, err := c.GetPrompt(ctx, req)
	if err != nil {
		server.JSONInternalError(w, "get prompt failed: "+err.Error())
		return
	}
	server.JSONOk(w, result)
}
