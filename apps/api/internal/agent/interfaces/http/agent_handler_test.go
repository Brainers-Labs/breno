package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"company-brain/api/internal/agent/application"
	"company-brain/api/internal/agent/domain"
	decisionApp "company-brain/api/internal/intelligence/decision"
	planningApp "company-brain/api/internal/intelligence/planning"
	reasoningApp "company-brain/api/internal/intelligence/reasoning"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// newTestHandler wires a real Orchestrator/WorkflowEngine/reasoning-decision-
// planning stack against one shared fake repo — so a handler test exercises
// the actual application-layer logic, not just HTTP plumbing.
func newTestHandler(t *testing.T) (*AgentHandler, *fakeRepo) {
	t.Helper()
	repo := newFakeRepo()
	registry := application.NewAgentRegistry()
	registry.Register(fakeAgent{name: "researcher", role: "research"})

	orch := application.NewOrchestrator(repo, registry, nil)
	workflow := application.NewWorkflowEngine(repo, registry, nil)
	reasoning := reasoningApp.NewReasoningEngine(repo, nil)
	planning := planningApp.NewPlanningEngine(repo)
	decision := decisionApp.NewDecisionEngine(repo)

	h := NewAgentHandler(orch, workflow, reasoning, planning, decision, nil, nil, nil)
	return h, repo
}

// fakeAccountTypeReader lets tests control what account_type ListAgents
// resolves for a given org, without a real database.
type fakeAccountTypeReader struct {
	accountType string
	err         error
}

func (f *fakeAccountTypeReader) AccountType(_ context.Context, _ uuid.UUID) (string, error) {
	return f.accountType, f.err
}

func decodeSuccess(t *testing.T, rec *httptest.ResponseRecorder, out interface{}) {
	t.Helper()
	var envelope struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("failed to decode response envelope: %v (body: %s)", err, rec.Body.String())
	}
	if !envelope.Success {
		t.Fatalf("expected success envelope, got: %s", rec.Body.String())
	}
	if out != nil {
		if err := json.Unmarshal(envelope.Data, out); err != nil {
			t.Fatalf("failed to decode data: %v", err)
		}
	}
}

func TestListAgents_RequiresIdentity(t *testing.T) {
	h, _ := newTestHandler(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ListAgents(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestListAgents_ReturnsRegisteredAgents(t *testing.T) {
	h, _ := newTestHandler(t)
	req := withIdentity(httptest.NewRequest(http.MethodGet, "/", nil), uuid.New().String())
	rec := httptest.NewRecorder()
	h.ListAgents(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var agents []struct {
		Name string `json:"name"`
		Role string `json:"role"`
	}
	decodeSuccess(t, rec, &agents)
	if len(agents) != 1 || agents[0].Name != "researcher" {
		t.Errorf("expected the one registered agent, got %+v", agents)
	}
}

// newMixedCatalogHandler registers both a personal-curated agent (SearchAgent)
// and an org-only one (ConnectorAgent), so filtering behavior is actually
// observable — newTestHandler's single "researcher" fake can't distinguish
// "filtered to nothing" from "filtered correctly."
func newMixedCatalogHandler(t *testing.T, accountType OrgAccountTypeReader) *AgentHandler {
	t.Helper()
	repo := newFakeRepo()
	registry := application.NewAgentRegistry()
	registry.Register(fakeAgent{name: "SearchAgent", role: "search"})
	registry.Register(fakeAgent{name: "ConnectorAgent", role: "connector"})

	orch := application.NewOrchestrator(repo, registry, nil)
	workflow := application.NewWorkflowEngine(repo, registry, nil)
	reasoning := reasoningApp.NewReasoningEngine(repo, nil)
	planning := planningApp.NewPlanningEngine(repo)
	decision := decisionApp.NewDecisionEngine(repo)

	return NewAgentHandler(orch, workflow, reasoning, planning, decision, nil, nil, accountType)
}

func TestListAgents_PersonalAccountSeesOnlyTheCuratedCatalog(t *testing.T) {
	h := newMixedCatalogHandler(t, &fakeAccountTypeReader{accountType: "personal"})
	req := withIdentity(httptest.NewRequest(http.MethodGet, "/", nil), uuid.New().String())
	rec := httptest.NewRecorder()
	h.ListAgents(rec, req)

	var agents []struct{ Name string }
	decodeSuccess(t, rec, &agents)
	if len(agents) != 1 || agents[0].Name != "SearchAgent" {
		t.Errorf("expected only SearchAgent for a personal account, got %+v", agents)
	}
}

func TestListAgents_OrganizationAccountSeesTheFullCatalog(t *testing.T) {
	h := newMixedCatalogHandler(t, &fakeAccountTypeReader{accountType: "organization"})
	req := withIdentity(httptest.NewRequest(http.MethodGet, "/", nil), uuid.New().String())
	rec := httptest.NewRecorder()
	h.ListAgents(rec, req)

	var agents []struct{ Name string }
	decodeSuccess(t, rec, &agents)
	if len(agents) != 2 {
		t.Errorf("expected both agents for an organization account, got %+v", agents)
	}
}

func TestListAgents_AccountTypeLookupErrorFailsOpenToFullCatalog(t *testing.T) {
	h := newMixedCatalogHandler(t, &fakeAccountTypeReader{err: context.DeadlineExceeded})
	req := withIdentity(httptest.NewRequest(http.MethodGet, "/", nil), uuid.New().String())
	rec := httptest.NewRecorder()
	h.ListAgents(rec, req)

	var agents []struct{ Name string }
	decodeSuccess(t, rec, &agents)
	if len(agents) != 2 {
		t.Errorf("expected a lookup error to fail open to the full catalog, got %+v", agents)
	}
}

func TestSubmitTask_CreatesAPendingTaskForARegisteredAgent(t *testing.T) {
	h, repo := newTestHandler(t)
	orgID := uuid.New()
	body, _ := json.Marshal(map[string]string{"agent_name": "researcher", "goal": "find facts"})
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/tasks", bytes.NewReader(body)), orgID.String())
	rec := httptest.NewRecorder()
	h.SubmitTask(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	// Decode as a raw map, not domain.Task: the orchestrator hands the task
	// off to a background worker the instant it's enqueued, and the fake
	// agent completes essentially instantly — re-reading repo.tasks after the
	// fact races the worker and can already observe "Succeeded". The
	// response body, captured synchronously inside SubmitTask before that
	// worker ever runs, is the only race-free place to observe "Pending".
	var raw map[string]interface{}
	decodeSuccess(t, rec, &raw)
	if raw["status"] != "pending" {
		t.Errorf("expected the synchronous response to report status pending, got %v", raw["status"])
	}
	taskID, err := uuid.Parse(raw["id"].(string))
	if err != nil {
		t.Fatalf("failed to parse task id from response: %v", err)
	}
	if !repo.taskExists(taskID) {
		t.Error("expected the task to actually be persisted via SaveTask")
	}
}

func TestSubmitTask_UnknownAgentFails(t *testing.T) {
	h, _ := newTestHandler(t)
	body, _ := json.Marshal(map[string]string{"agent_name": "nonexistent-agent", "goal": "x"})
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/tasks", bytes.NewReader(body)), uuid.New().String())
	rec := httptest.NewRecorder()
	h.SubmitTask(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected an error submitting a task for an unregistered agent, got %d", rec.Code)
	}
}

func TestGetTask_CrossTenantReadIsBlocked(t *testing.T) {
	h, repo := newTestHandler(t)
	ownerOrg := uuid.New()
	task := &domain.Task{ID: uuid.New(), OrgID: ownerOrg, AgentName: "researcher", Status: domain.StatusPending}
	repo.tasks[task.ID] = task

	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodGet, "/tasks/"+task.ID.String(), nil), uuid.New().String()), "id", task.ID.String())
	rec := httptest.NewRecorder()
	h.GetTask(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected a different org reading this task to get 404, got %d", rec.Code)
	}
}

func TestGetTask_OwnerCanRead(t *testing.T) {
	h, repo := newTestHandler(t)
	orgID := uuid.New()
	task := &domain.Task{ID: uuid.New(), OrgID: orgID, AgentName: "researcher", Status: domain.StatusPending}
	repo.tasks[task.ID] = task

	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodGet, "/tasks/"+task.ID.String(), nil), orgID.String()), "id", task.ID.String())
	rec := httptest.NewRecorder()
	h.GetTask(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateGoal_SavesTheGoalAndTriggersReasoning(t *testing.T) {
	h, repo := newTestHandler(t)
	orgID := uuid.New()
	body, _ := json.Marshal(map[string]interface{}{"title": "Ship feature X", "priority": "High", "business_value": 5.0})
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/intelligence/goals", bytes.NewReader(body)), orgID.String())
	rec := httptest.NewRecorder()
	h.CreateGoal(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var g domain.Goal
	decodeSuccess(t, rec, &g)
	if g.Title != "Ship feature X" || g.OrgID != orgID {
		t.Errorf("unexpected goal: %+v", g)
	}
	if _, ok := repo.goals[g.ID]; !ok {
		t.Error("expected the goal to be persisted")
	}
	// Reasoning runs synchronously with the default heuristic evaluator (no
	// external LLM call) — a decision should have been produced as a
	// consequence of CreateGoal, proving the deliberative pipeline actually
	// fired rather than being skipped.
	if len(repo.decisions) == 0 {
		t.Error("expected CreateGoal to trigger reasoning and persist at least one decision")
	}
}

func TestCreateGoal_RequiresIdentity(t *testing.T) {
	h, _ := newTestHandler(t)
	req := httptest.NewRequest(http.MethodPost, "/intelligence/goals", bytes.NewReader([]byte(`{}`)))
	rec := httptest.NewRecorder()
	h.CreateGoal(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 without identity, got %d", rec.Code)
	}
}

func TestGetGoal_CrossTenantReadIsBlocked(t *testing.T) {
	h, repo := newTestHandler(t)
	ownerOrg := uuid.New()
	g := &domain.Goal{ID: uuid.New(), OrgID: ownerOrg, Title: "secret"}
	repo.goals[g.ID] = g

	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodGet, "/intelligence/goals/"+g.ID.String(), nil), uuid.New().String()), "id", g.ID.String())
	rec := httptest.NewRecorder()
	h.GetGoal(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected a different org reading this goal to get 404, got %d", rec.Code)
	}
}

func TestListGoals_OnlyReturnsTheCallersOrg(t *testing.T) {
	h, repo := newTestHandler(t)
	orgA, orgB := uuid.New(), uuid.New()
	repo.goals[uuid.New()] = &domain.Goal{ID: uuid.New(), OrgID: orgA, Title: "A's goal"}
	repo.goals[uuid.New()] = &domain.Goal{ID: uuid.New(), OrgID: orgB, Title: "B's goal"}

	req := withIdentity(httptest.NewRequest(http.MethodGet, "/intelligence/goals", nil), orgA.String())
	rec := httptest.NewRecorder()
	h.ListGoals(rec, req)

	var goals []domain.Goal
	decodeSuccess(t, rec, &goals)
	if len(goals) != 1 || goals[0].OrgID != orgA {
		t.Errorf("expected only org A's goal, got %+v", goals)
	}
}

func TestCreateWorkflow_RejectsAnUnknownAgentInAStep(t *testing.T) {
	h, _ := newTestHandler(t)
	body, _ := json.Marshal(map[string]interface{}{
		"name": "My Workflow",
		"steps": []map[string]interface{}{
			{"node_id": "n1", "agent_name": "no-such-agent", "goal": "do a thing"},
		},
	})
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/workflows", bytes.NewReader(body)), uuid.New().String())
	rec := httptest.NewRecorder()
	h.CreateWorkflow(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for a step referencing an unregistered agent, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestCreateWorkflow_AcceptsAValidWorkflowAndSavesAnActiveVersion(t *testing.T) {
	h, repo := newTestHandler(t)
	body, _ := json.Marshal(map[string]interface{}{
		"name": "My Workflow",
		"steps": []map[string]interface{}{
			{"node_id": "n1", "agent_name": "researcher", "goal": "do a thing"},
		},
	})
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/workflows", bytes.NewReader(body)), uuid.New().String())
	rec := httptest.NewRecorder()
	h.CreateWorkflow(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var out struct {
		VersionID uuid.UUID `json:"version_id"`
	}
	decodeSuccess(t, rec, &out)
	v, ok := repo.versions[out.VersionID]
	if !ok {
		t.Fatal("expected the workflow version to be persisted")
	}
	if v.Status != "Active" {
		t.Errorf("expected the first version to be Active, got %q", v.Status)
	}
}

func TestCreateWorkflow_HumanApprovalIsAlwaysAllowedAsAStepAgent(t *testing.T) {
	h, _ := newTestHandler(t)
	body, _ := json.Marshal(map[string]interface{}{
		"name": "Approval Workflow",
		"steps": []map[string]interface{}{
			{"node_id": "n1", "agent_name": "HumanApproval", "goal": "approve"},
		},
	})
	req := withIdentity(httptest.NewRequest(http.MethodPost, "/workflows", bytes.NewReader(body)), uuid.New().String())
	rec := httptest.NewRecorder()
	h.CreateWorkflow(rec, req)
	if rec.Code != http.StatusCreated {
		t.Errorf("expected the built-in HumanApproval gate to always be an accepted step agent, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestGetRun_CrossTenantReadIsBlocked(t *testing.T) {
	h, repo := newTestHandler(t)
	ownerOrg := uuid.New()
	run := &domain.WorkflowRun{ID: uuid.New(), OrgID: ownerOrg, Status: domain.WorkflowRunStatus("Running")}
	repo.runs[run.ID] = run

	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodGet, "/workflows/runs/"+run.ID.String(), nil), uuid.New().String()), "id", run.ID.String())
	rec := httptest.NewRecorder()
	h.GetRun(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected a different org reading this run to get 404, got %d", rec.Code)
	}
}

func TestListSteps_RunMustExistInCallersOrgFirst(t *testing.T) {
	h, repo := newTestHandler(t)
	ownerOrg := uuid.New()
	run := &domain.WorkflowRun{ID: uuid.New(), OrgID: ownerOrg}
	repo.runs[run.ID] = run
	repo.steps[uuid.New()] = &domain.WorkflowStep{ID: uuid.New(), RunID: run.ID, NodeID: "n1"}

	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodGet, "/workflows/runs/"+run.ID.String()+"/steps", nil), uuid.New().String()), "id", run.ID.String())
	rec := httptest.NewRecorder()
	h.ListSteps(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected 404 when the run belongs to a different org, got %d", rec.Code)
	}
}

func TestListSteps_OwnerSeesTheSteps(t *testing.T) {
	h, repo := newTestHandler(t)
	orgID := uuid.New()
	run := &domain.WorkflowRun{ID: uuid.New(), OrgID: orgID}
	repo.runs[run.ID] = run
	repo.steps[uuid.New()] = &domain.WorkflowStep{ID: uuid.New(), RunID: run.ID, NodeID: "n1"}

	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodGet, "/workflows/runs/"+run.ID.String()+"/steps", nil), orgID.String()), "id", run.ID.String())
	rec := httptest.NewRecorder()
	h.ListSteps(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var steps []domain.WorkflowStep
	decodeSuccess(t, rec, &steps)
	if len(steps) != 1 {
		t.Errorf("expected 1 step, got %d", len(steps))
	}
}

func TestSubmitWorkflowRun_UnknownVersionFails(t *testing.T) {
	h, _ := newTestHandler(t)
	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodPost, "/workflows/versions/x/run", nil), uuid.New().String()), "version_id", uuid.New().String())
	rec := httptest.NewRecorder()
	h.SubmitWorkflowRun(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("expected an error submitting a run for a version that doesn't exist, got %d", rec.Code)
	}
}

func TestGetDecision_CrossTenantReadIsBlocked(t *testing.T) {
	h, repo := newTestHandler(t)
	ownerOrg := uuid.New()
	d := &domain.Decision{ID: uuid.New(), OrgID: ownerOrg}
	repo.decisions[d.ID] = d

	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodGet, "/intelligence/decisions/"+d.ID.String(), nil), uuid.New().String()), "id", d.ID.String())
	rec := httptest.NewRecorder()
	h.GetDecision(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected a different org reading this decision to get 404, got %d", rec.Code)
	}
}

func TestGetPlan_CrossTenantReadIsBlocked(t *testing.T) {
	h, repo := newTestHandler(t)
	ownerOrg := uuid.New()
	p := &domain.Plan{ID: uuid.New(), OrgID: ownerOrg}
	repo.plans[p.ID] = p

	req := withURLParam(withIdentity(httptest.NewRequest(http.MethodGet, "/intelligence/plans/"+p.ID.String(), nil), uuid.New().String()), "id", p.ID.String())
	rec := httptest.NewRecorder()
	h.GetPlan(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("expected a different org reading this plan to get 404, got %d", rec.Code)
	}
}

func TestListTemplates_ReturnsOnlyCallersOrg(t *testing.T) {
	h, repo := newTestHandler(t)
	orgA, orgB := uuid.New(), uuid.New()
	now := time.Now()
	repo.templates[uuid.New()] = &domain.WorkflowTemplate{ID: uuid.New(), OrgID: orgA, Name: "A", CreatedAt: now}
	repo.templates[uuid.New()] = &domain.WorkflowTemplate{ID: uuid.New(), OrgID: orgB, Name: "B", CreatedAt: now}

	req := withIdentity(httptest.NewRequest(http.MethodGet, "/workflows/templates", nil), orgA.String())
	rec := httptest.NewRecorder()
	h.ListTemplates(rec, req)

	var tmpls []domain.WorkflowTemplate
	decodeSuccess(t, rec, &tmpls)
	if len(tmpls) != 1 || tmpls[0].Name != "A" {
		t.Errorf("expected only org A's template, got %+v", tmpls)
	}
}

func TestRegisterRoutes_MountsExpectedPaths(t *testing.T) {
	h, _ := newTestHandler(t)
	r := chi.NewRouter()
	h.RegisterRoutes(r)

	req := withIdentity(httptest.NewRequest(http.MethodGet, "/", nil), uuid.New().String())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("expected the root agents list route to be mounted and return 200, got %d", rec.Code)
	}
}
