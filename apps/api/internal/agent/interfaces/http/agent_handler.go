package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"company-brain/api/internal/agent/application"
	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/approvals"
	"company-brain/api/internal/infrastructure/storage"
	decisionApp "company-brain/api/internal/intelligence/decision"
	planningApp "company-brain/api/internal/intelligence/planning"
	reasoningApp "company-brain/api/internal/intelligence/reasoning"
	reflectionApp "company-brain/api/internal/intelligence/reflection"
	"company-brain/api/internal/shared/response"
	"company-brain/api/internal/shared/types"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type AgentHandler struct {
	orchestrator *application.Orchestrator
	workflow     *application.WorkflowEngine
	reasoning    *reasoningApp.ReasoningEngine
	planning     *planningApp.PlanningEngine
	decision     *decisionApp.DecisionEngine
	reflection   *reflectionApp.ReflectionEngine
	storage      storage.Storage
}

func NewAgentHandler(
	orch *application.Orchestrator,
	workflow *application.WorkflowEngine,
	reasoning *reasoningApp.ReasoningEngine,
	planning *planningApp.PlanningEngine,
	decision *decisionApp.DecisionEngine,
	reflection *reflectionApp.ReflectionEngine,
	store storage.Storage,
) *AgentHandler {
	return &AgentHandler{
		orchestrator: orch,
		workflow:     workflow,
		reasoning:    reasoning,
		planning:     planning,
		decision:     decision,
		reflection:   reflection,
		storage:      store,
	}
}

func (h *AgentHandler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.ListAgents)
	r.Post("/tasks", h.SubmitTask)
	r.Get("/tasks", h.ListTasks)
	r.Get("/tasks/{id}", h.GetTask)
	r.Get("/tasks/{id}/download", h.DownloadTaskFile)

	r.Route("/workflows", func(r chi.Router) {
		r.Post("/", h.CreateWorkflow)
		r.Get("/templates", h.ListTemplates)
		r.Get("/runs", h.ListRuns)
		r.Get("/runs/{id}", h.GetRun)
		r.Get("/runs/{id}/steps", h.ListSteps)
		r.Post("/steps/{step_id}/approve", h.ApproveStep)
		r.Post("/steps/{step_id}/reject", h.RejectStep)
		r.Post("/versions/{version_id}/run", h.SubmitWorkflowRun)
		r.Post("/runs/{id}/cancel", h.CancelRun)
		r.Post("/runs/{id}/retry", h.ResumeRun)
	})

	r.Route("/intelligence", func(r chi.Router) {
		r.Get("/goals", h.ListGoals)
		r.Post("/goals", h.CreateGoal)
		r.Get("/goals/{id}", h.GetGoal)
		r.Get("/decisions", h.ListDecisions)
		r.Get("/decisions/{id}", h.GetDecision)
		r.Get("/plans/{id}", h.GetPlan)
		r.Get("/reflections/{run_id}", h.GetReflection)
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

	// Every workspace gets the same agents (one product).
	agents := h.orchestrator.GetRegistry().List()

	type agentResp struct {
		Name string `json:"name"`
		Role string `json:"role"`
	}
	var resp []agentResp
	for _, a := range agents {
		// The Custom runtime only runs agents defined under /agents/definitions.
		if a.Name() == "Custom" {
			continue
		}
		resp = append(resp, agentResp{Name: a.Name(), Role: a.Role()})
	}

	response.JSON(w, http.StatusOK, resp, nil)
}

func (h *AgentHandler) SubmitTask(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	// getIdentity discards everything but OrganizationID (shared by every
	// other handler here); NotificationAgent specifically needs to know
	// which user submitted the task (who "notify me" refers to), so read it
	// directly from context rather than widening getIdentity's signature
	// for the ~20 call sites that don't need it.
	var userID *uuid.UUID
	if reqCtx := types.FromContext(r.Context()); reqCtx != nil && reqCtx.Identity != nil {
		id := reqCtx.Identity.UserID
		userID = &id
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
	if req.AgentName == "Custom" {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "custom agents run from their definition: POST /agents/definitions/{id}/run", nil)
		return
	}

	t, err := h.orchestrator.SubmitTask(r.Context(), orgID, userID, req.AgentName, req.Goal, req.Inputs)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	response.JSON(w, http.StatusOK, t, nil)
}

// ListTasks handles GET /agents/tasks — the org's task history, most recent
// first, so the Agents page survives a refresh instead of losing every
// submitted task back to an empty in-memory list. Optional ?agent_name=
// filters to one agent, matching the repository's existing filter.
func (h *AgentHandler) ListTasks(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}

	tasks, err := h.orchestrator.ListTasks(r.Context(), orgID, r.URL.Query().Get("agent_name"))
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "LIST_FAILED", "could not list tasks", nil)
		return
	}
	if tasks == nil {
		tasks = []*domain.Task{}
	}
	response.JSON(w, http.StatusOK, tasks, nil)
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

// downloadableFileTypes maps a task output's file_type to its MIME type. Only
// types an agent actually generates are listed — anything else falls back to
// a generic octet-stream rather than guessing.
var downloadableFileTypes = map[string]string{
	"docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"pdf":  "application/pdf",
	"xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
}

// DownloadTaskFile streams the file a task generated (e.g. ReportAgent's
// .docx), re-checking org ownership via the same org-scoped GetTask every
// other task read uses — the storage path in the task's outputs grants
// nothing on its own without also passing this check.
func (h *AgentHandler) DownloadTaskFile(w http.ResponseWriter, r *http.Request) {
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
	if t.Status != domain.StatusSucceeded {
		response.Error(w, http.StatusConflict, "NOT_READY", "this task has no completed file to download", nil)
		return
	}

	var out struct {
		StoragePath string `json:"storage_path"`
		FileName    string `json:"file_name"`
		FileType    string `json:"file_type"`
	}
	if jsonErr := json.Unmarshal(t.Outputs, &out); jsonErr != nil || out.StoragePath == "" || out.FileName == "" {
		response.Error(w, http.StatusNotFound, "NO_FILE", "this task did not produce a downloadable file", nil)
		return
	}

	rc, err := h.storage.Get(r.Context(), out.StoragePath)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "stored file not found", nil)
		return
	}
	defer rc.Close()

	contentType := downloadableFileTypes[out.FileType]
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", out.FileName))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, rc)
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

// SubmitWorkflowRun starts a run of the given workflow version (P5.4).
func (h *AgentHandler) SubmitWorkflowRun(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	versionID, err := uuid.Parse(chi.URLParam(r, "version_id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid version ID format", nil)
		return
	}
	var body struct {
		Context map[string]interface{} `json:"context"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	source := map[string]interface{}{"source": "api"}
	if rc := types.FromContext(r.Context()); rc != nil && rc.Identity != nil {
		source["user_id"] = rc.Identity.UserID.String()
	}
	run, err := h.workflow.SubmitRun(r.Context(), orgID, versionID, body.Context, source)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusAccepted, run, nil)
}

func (h *AgentHandler) ApproveStep(w http.ResponseWriter, r *http.Request) { h.decideStep(w, r, true) }
func (h *AgentHandler) RejectStep(w http.ResponseWriter, r *http.Request)  { h.decideStep(w, r, false) }

// decideStep settles a workflow approval gate through the approval system:
// the caller must hold an approver role and the approval must be unexpired.
func (h *AgentHandler) decideStep(w http.ResponseWriter, r *http.Request, approve bool) {
	rc := types.FromContext(r.Context())
	if rc == nil || rc.Identity == nil {
		response.Error(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthenticated request", nil)
		return
	}
	stepID, err := uuid.Parse(chi.URLParam(r, "step_id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid step ID format", nil)
		return
	}
	var body struct {
		Note string `json:"note"`
	}
	if r.ContentLength > 0 {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	role := ""
	if len(rc.Identity.Roles) > 0 {
		role = rc.Identity.Roles[0].Name
	}
	res, err := h.workflow.DecideStep(r.Context(), rc.Identity.OrganizationID, stepID, rc.Identity.UserID, role, approve, body.Note)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrStepNotFound):
			response.Error(w, http.StatusNotFound, "NOT_FOUND", "workflow step not found", nil)
		case errors.Is(err, application.ErrStepNotSuspended):
			response.Error(w, http.StatusConflict, "NOT_SUSPENDED", err.Error(), nil)
		case errors.Is(err, approvals.ErrNotEligible):
			response.Error(w, http.StatusForbidden, "NOT_AN_APPROVER", "You can't decide this approval.", nil)
		case errors.Is(err, approvals.ErrExpired):
			response.Error(w, http.StatusGone, "APPROVAL_EXPIRED", "This approval expired.", nil)
		case errors.Is(err, approvals.ErrNotPending):
			response.Error(w, http.StatusConflict, "APPROVAL_DECIDED", "This approval has already been decided.", nil)
		default:
			response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", "could not decide the step", nil)
		}
		return
	}
	response.JSON(w, http.StatusOK, res, nil)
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

func (h *AgentHandler) ListGoals(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	goals, err := h.workflow.GetRepo().ListGoals(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, goals, nil)
}

func (h *AgentHandler) CreateGoal(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	var req struct {
		Title         string  `json:"title"`
		Priority      string  `json:"priority"`
		BusinessValue float64 `json:"business_value"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error(), nil)
		return
	}
	g := &domain.Goal{
		ID:            uuid.New(),
		OrgID:         orgID,
		Title:         req.Title,
		Priority:      req.Priority,
		BusinessValue: req.BusinessValue,
		Status:        domain.GoalCreated,
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	}
	if err := h.workflow.GetRepo().SaveGoal(r.Context(), g); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}

	// Trigger deliberative reasoning automatically!
	reasonResult, errReason := h.reasoning.Reason(r.Context(), g.ID, "Evaluate implementation roadmap for goal: "+g.Title)
	if errReason == nil && reasonResult != nil {
		// Evaluate cost function and strategy selection
		_, _ = h.decision.EvaluateDecision(r.Context(), orgID, reasonResult.Decision.ID)
		// Generate immutable planning graph version 1
		_, _ = h.planning.GeneratePlan(r.Context(), g.ID, reasonResult.Decision.ID, reasonResult.ChosenAlternative.Strategy)
	}

	response.JSON(w, http.StatusCreated, g, nil)
}

func (h *AgentHandler) GetGoal(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid UUID format", nil)
		return
	}
	g, err := h.workflow.GetRepo().GetGoal(r.Context(), orgID, id)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "goal not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, g, nil)
}

func (h *AgentHandler) ListDecisions(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	decisions, err := h.workflow.GetRepo().ListDecisions(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, decisions, nil)
}

func (h *AgentHandler) GetDecision(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid UUID format", nil)
		return
	}
	d, err := h.workflow.GetRepo().GetDecision(r.Context(), orgID, id)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "decision not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, d, nil)
}

func (h *AgentHandler) GetPlan(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid UUID format", nil)
		return
	}
	p, err := h.workflow.GetRepo().GetPlan(r.Context(), orgID, id)
	if err != nil {
		response.Error(w, http.StatusNotFound, "NOT_FOUND", "plan not found", nil)
		return
	}
	response.JSON(w, http.StatusOK, p, nil)
}

func (h *AgentHandler) GetReflection(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	runID, err := uuid.Parse(chi.URLParam(r, "run_id"))
	if err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid UUID format", nil)
		return
	}
	reflections, err := h.workflow.GetRepo().GetReflectionByRun(r.Context(), orgID, runID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusOK, reflections, nil)
}

// CreateWorkflow authors a new workflow template plus its first Active version
// from a submitted step definition, and returns the runnable version id so the
// caller can immediately start a run.
func (h *AgentHandler) CreateWorkflow(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Steps       []struct {
			NodeID    string   `json:"node_id"`
			AgentName string   `json:"agent_name"`
			Goal      string   `json:"goal"`
			DependsOn []string `json:"depends_on"`
		} `json:"steps"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body", nil)
		return
	}
	if req.Name == "" || len(req.Steps) == 0 {
		response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "name and at least one step are required", nil)
		return
	}
	// Every step needs a registered agent (or the HumanApproval gate).
	registered := map[string]bool{"HumanApproval": true}
	for _, a := range h.orchestrator.GetRegistry().List() {
		registered[a.Name()] = true
	}
	for _, s := range req.Steps {
		if _, governed := application.GovernedDefinitionID(s.AgentName); governed {
			continue // resolved (and checked) when the step runs
		}
		if !registered[s.AgentName] {
			response.Error(w, http.StatusBadRequest, "INVALID_REQUEST", "unknown agent in step: "+s.AgentName, nil)
			return
		}
	}

	now := time.Now()
	tmpl := &domain.WorkflowTemplate{
		ID: uuid.New(), OrgID: orgID, Name: req.Name, Description: req.Description,
		TriggerEvent: "manual", CreatedAt: now, UpdatedAt: now,
	}
	if err := h.workflow.GetRepo().SaveTemplate(r.Context(), tmpl); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	def, _ := json.Marshal(map[string]interface{}{"steps": req.Steps})
	ver := &domain.WorkflowVersion{
		ID: uuid.New(), WorkflowTemplateID: tmpl.ID, VersionNumber: 1,
		Definition: def, Status: "Active", CreatedAt: now,
	}
	if err := h.workflow.GetRepo().SaveVersion(r.Context(), ver); err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	response.JSON(w, http.StatusCreated, map[string]interface{}{"template": tmpl, "version_id": ver.ID}, nil)
}

// ListTemplates returns the org's workflow templates.
func (h *AgentHandler) ListTemplates(w http.ResponseWriter, r *http.Request) {
	orgID, ok := h.getIdentity(w, r)
	if !ok {
		return
	}
	tmpls, err := h.workflow.GetRepo().ListTemplates(r.Context(), orgID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "INTERNAL_ERROR", err.Error(), nil)
		return
	}
	// Each template with its active version: its steps and, for workflows
	// that run a workspace agent, which one.
	type item struct {
		*domain.WorkflowTemplate
		VersionID  *uuid.UUID      `json:"version_id,omitempty"`
		Definition json.RawMessage `json:"definition,omitempty"`
	}
	out := make([]item, 0, len(tmpls))
	for _, t := range tmpls {
		it := item{WorkflowTemplate: t}
		if v, err := h.workflow.GetRepo().GetActiveVersion(r.Context(), t.ID); err == nil && v != nil {
			it.VersionID, it.Definition = &v.ID, v.Definition
		}
		out = append(out, it)
	}
	response.JSON(w, http.StatusOK, out, nil)
}
