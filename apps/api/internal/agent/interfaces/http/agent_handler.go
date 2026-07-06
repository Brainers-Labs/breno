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
	workflow     *application.WorkflowEngine
}

func NewAgentHandler(orch *application.Orchestrator, workflow *application.WorkflowEngine) *AgentHandler {
	return &AgentHandler{
		orchestrator: orch,
		workflow:     workflow,
	}
}

func (h *AgentHandler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.ListAgents)
	r.Post("/tasks", h.SubmitTask)
	r.Get("/tasks/{id}", h.GetTask)

	r.Route("/workflows", func(r chi.Router) {
		r.Get("/runs", h.ListRuns)
		r.Get("/runs/{id}", h.GetRun)
		r.Get("/runs/{id}/steps", h.ListSteps)
		r.Post("/steps/{step_id}/approve", h.ApproveStep)
		r.Post("/runs/{id}/cancel", h.CancelRun)
		r.Post("/runs/{id}/retry", h.ResumeRun)
	})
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

func (h *AgentHandler) ListRuns(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	runs, err := h.workflow.GetRepo().ListRuns(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, runs, nil)
}

func (h *AgentHandler) GetRun(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid run ID format", nil)
		return
	}

	run, err := h.workflow.GetRepo().GetRun(r.Context(), orgID, id)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "run not found", nil)
		return
	}

	response.JSON(w, http.StatusOK, run, nil)
}

func (h *AgentHandler) ListSteps(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid run ID format", nil)
		return
	}

	// Verify run exists first
	_, errRun := h.workflow.GetRepo().GetRun(r.Context(), orgID, id)
	if errRun != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "run not found", nil)
		return
	}

	steps, err := h.workflow.GetRepo().ListSteps(r.Context(), id)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, steps, nil)
}

func (h *AgentHandler) ApproveStep(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	stepIDStr := chi.URLParam(r, "step_id")
	stepID, err := uuid.Parse(stepIDStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid step ID format", nil)
		return
	}

	if errApprove := h.workflow.ApproveStep(r.Context(), orgID, stepID); errApprove != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", errApprove.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "approved"}, nil)
}

func (h *AgentHandler) CancelRun(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid run ID format", nil)
		return
	}

	if errCancel := h.workflow.CancelRun(r.Context(), orgID, id); errCancel != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", errCancel.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "cancelled"}, nil)
}

func (h *AgentHandler) ResumeRun(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid run ID format", nil)
		return
	}

	if errResume := h.workflow.ResumeRun(r.Context(), orgID, id); errResume != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", errResume.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{"status": "resumed"}, nil)
}
