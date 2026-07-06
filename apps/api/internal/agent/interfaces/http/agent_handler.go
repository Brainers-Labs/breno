package http

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"company-brain/api/internal/agent/application"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
)

type AgentHandler struct {
	orchestrator *application.Orchestrator
}

func NewAgentHandler(orch *application.Orchestrator) *AgentHandler {
	return &AgentHandler{orchestrator: orch}
}

func (h *AgentHandler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.ListAgents)
	r.Post("/tasks", h.SubmitTask)
	r.Get("/tasks/{id}", h.GetTask)
}

func (h *AgentHandler) getIdentity(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	reqCtx := types.FromContext(r.Context())
	if reqCtx == nil || reqCtx.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request", nil)
		return uuid.Nil, false
	}
	return reqCtx.Identity.OrganizationID, true
}

func (h *AgentHandler) ListAgents(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.getIdentity(w, r); !ok {
		return
	}

	agents := h.orchestrator.GetRegistry().List()
	
	type agentResp struct {
		Name string `json:"name"`
		Role string `json:"role"`
	}
	var resp []agentResp
	for _, a := range agents {
		resp = append(resp, agentResp{Name: a.Name(), Role: a.Role()})
	}

	response.JSON(w, http.StatusOK, resp, nil)
}

func (h *AgentHandler) SubmitTask(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	var req struct {
		AgentName string          `json:"agent_name"`
		Goal      string          `json:"goal"`
		Inputs    json.RawMessage `json:"inputs"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body", nil)
		return
	}

	if req.Inputs == nil {
		req.Inputs = json.RawMessage("{}")
	}

	t, err := h.orchestrator.SubmitTask(r.Context(), orgID, req.AgentName, req.Goal, req.Inputs)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, t, nil)
}

func (h *AgentHandler) GetTask(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid task ID format", nil)
		return
	}

	t, err := h.orchestrator.GetTask(r.Context(), orgID, id)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "task not found", nil)
		return
	}

	response.JSON(w, http.StatusOK, t, nil)
}
