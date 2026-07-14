package application

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"company-brain/api/internal/agent/domain"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	"github.com/google/uuid"
)

// Extend MockRepo with workflow helpers
func (r *MockRepo) SaveTemplate(ctx context.Context, t *domain.WorkflowTemplate) error { return nil }
func (r *MockRepo) GetVersionByID(ctx context.Context, versionID uuid.UUID) (*domain.WorkflowVersion, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	def := r.definition
	if def == nil {
		def = json.RawMessage(`{"steps":[{"node_id":"noop","agent_name":"TestAgent","goal":"noop"}]}`)
	}
	return &domain.WorkflowVersion{ID: versionID, Definition: def}, nil
}
func (r *MockRepo) GetTemplate(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.WorkflowTemplate, error) {
	return nil, nil
}
func (r *MockRepo) ListTemplates(ctx context.Context, orgID uuid.UUID) ([]*domain.WorkflowTemplate, error) {
	return nil, nil
}

func (r *MockRepo) SaveGoal(ctx context.Context, g *domain.Goal) error { return nil }
func (r *MockRepo) GetGoal(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.Goal, error) {
	return nil, nil
}
func (r *MockRepo) GetGoalByID(ctx context.Context, id uuid.UUID) (*domain.Goal, error) {
	return nil, nil
}
func (r *MockRepo) ListGoals(ctx context.Context, orgID uuid.UUID) ([]*domain.Goal, error) {
	return nil, nil
}

func (r *MockRepo) SaveDecision(ctx context.Context, d *domain.Decision) error { return nil }
func (r *MockRepo) GetDecision(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.Decision, error) {
	return nil, nil
}
func (r *MockRepo) ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*domain.Decision, error) {
	return nil, nil
}
func (r *MockRepo) GetDecisionByGoal(ctx context.Context, orgID uuid.UUID, goalID uuid.UUID) (*domain.Decision, error) {
	return nil, nil
}

func (r *MockRepo) SavePlan(ctx context.Context, p *domain.Plan) error { return nil }
func (r *MockRepo) GetPlan(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.Plan, error) {
	return nil, nil
}
func (r *MockRepo) GetPlanByVersion(ctx context.Context, orgID uuid.UUID, goalID uuid.UUID, version int) (*domain.Plan, error) {
	return nil, nil
}
func (r *MockRepo) ListPlansByGoal(ctx context.Context, orgID uuid.UUID, goalID uuid.UUID) ([]*domain.Plan, error) {
	return nil, nil
}

func (r *MockRepo) SaveReflection(ctx context.Context, ref *domain.Reflection) error { return nil }
func (r *MockRepo) GetReflectionByRun(ctx context.Context, orgID uuid.UUID, runID uuid.UUID) ([]*domain.Reflection, error) {
	return nil, nil
}
func (r *MockRepo) GetTemplateByName(ctx context.Context, orgID uuid.UUID, name string) (*domain.WorkflowTemplate, error) {
	return nil, nil
}

func (r *MockRepo) SaveVersion(ctx context.Context, v *domain.WorkflowVersion) error { return nil }
func (r *MockRepo) GetActiveVersion(ctx context.Context, templateID uuid.UUID) (*domain.WorkflowVersion, error) {
	return nil, nil
}

// Run and step storage mirrors the Postgres repository's semantics: store
// and return copies (callers never share memory through the repo), scope
// lookups by run, and preserve every field — including DependsOn, which the
// DAG scheduler's dependency check reads.
func (r *MockRepo) SaveRun(ctx context.Context, run *domain.WorkflowRun) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *run
	r.runs[run.ID] = &cp
	return nil
}

func (r *MockRepo) GetRun(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.WorkflowRun, error) {
	return r.GetRunByID(ctx, id)
}

func (r *MockRepo) GetRunByID(ctx context.Context, id uuid.UUID) (*domain.WorkflowRun, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	run, ok := r.runs[id]
	if !ok {
		return nil, errors.New("run not found")
	}
	cp := *run
	return &cp, nil
}

func (r *MockRepo) ListRuns(ctx context.Context, orgID uuid.UUID) ([]*domain.WorkflowRun, error) {
	return nil, nil
}

func (r *MockRepo) ListRunsByStatus(ctx context.Context, status domain.WorkflowRunStatus) ([]*domain.WorkflowRun, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []*domain.WorkflowRun
	for _, run := range r.runs {
		if run.Status == status {
			cp := *run
			out = append(out, &cp)
		}
	}
	return out, nil
}

func (r *MockRepo) SaveStep(ctx context.Context, s *domain.WorkflowStep) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *s
	r.steps[s.ID] = &cp
	return nil
}

func (r *MockRepo) GetStep(ctx context.Context, id uuid.UUID) (*domain.WorkflowStep, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s, ok := r.steps[id]
	if !ok {
		return nil, errors.New("step not found")
	}
	cp := *s
	return &cp, nil
}

func (r *MockRepo) GetStepByNode(ctx context.Context, runID uuid.UUID, nodeID string) (*domain.WorkflowStep, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, s := range r.steps {
		if s.RunID == runID && s.NodeID == nodeID {
			cp := *s
			return &cp, nil
		}
	}
	return nil, errors.New("step not found")
}

func (r *MockRepo) ListSteps(ctx context.Context, runID uuid.UUID) ([]*domain.WorkflowStep, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var steps []*domain.WorkflowStep
	for _, s := range r.steps {
		if s.RunID == runID {
			cp := *s
			steps = append(steps, &cp)
		}
	}
	return steps, nil
}

// denyEnforcer denies every action — stands in for a governance policy
// that blocks a workflow step.
type denyEnforcer struct{ called bool }

func (d *denyEnforcer) Enforce(ctx context.Context, orgID, userID uuid.UUID, userRole, location, classification, action, payload string) (string, error) {
	d.called = true
	return "", errors.New("action blocked by policy engine: data residency violation")
}

// TestWorkflowStep_GovernanceDenyHaltsExecution is the H1.6 acceptance test:
// when the PEP denies a step, the agent must not run and the step must fail
// with the policy reason.
func TestWorkflowStep_GovernanceDenyHaltsExecution(t *testing.T) {
	repo := NewMockRepo()
	registry := NewAgentRegistry()
	registry.Register(&MockAgent{name: "TestAgent", role: "Tester"})

	memRepo := &MockMemoryRepo{}
	memEngine := memoryApp.NewMemoryEngine(memRepo, nil, memoryApp.NewEventBus(), 30.0)

	engine := NewWorkflowEngine(repo, registry, memEngine)
	enforcer := &denyEnforcer{}
	engine.SetPolicyEnforcer(enforcer)

	// Seed the run directly rather than via SubmitRun: SubmitRun spawns a
	// scheduler goroutine that would race this test's own executeStep call
	// for the claim on the step.
	run := &domain.WorkflowRun{
		ID:        uuid.New(),
		OrgID:     uuid.New(),
		Status:    domain.RunRunning,
		Context:   json.RawMessage(`{}`),
		CreatedAt: time.Now(),
	}
	_ = repo.SaveRun(context.Background(), run)
	step := &domain.WorkflowStep{
		ID:        uuid.New(),
		RunID:     run.ID,
		NodeID:    "restricted",
		AgentName: "TestAgent",
		Goal:      "exfiltrate EU-SECRET",
		Status:    domain.StepPending,
	}
	_ = repo.SaveStep(context.Background(), step)

	engine.executeStep(run.ID, step.ID)

	if !enforcer.called {
		t.Fatal("policy enforcer was not consulted before agent execution")
	}
	got, _ := repo.GetStep(context.Background(), step.ID)
	if got.Status != domain.StepFailed {
		t.Fatalf("expected denied step to be StepFailed, got %s", got.Status)
	}
}

// TestWorkflowEngine_RecoverInFlightRuns is the H2.3 acceptance test: a run
// left Running with an orphaned Running step (as after a crash) is picked up
// at boot, the orphaned step is reset to Pending, and recovery reports it.
func TestWorkflowEngine_RecoverInFlightRuns(t *testing.T) {
	repo := NewMockRepo()
	registry := NewAgentRegistry()
	registry.Register(&MockAgent{name: "TestAgent", role: "Tester"})
	memEngine := memoryApp.NewMemoryEngine(&MockMemoryRepo{}, nil, memoryApp.NewEventBus(), 30.0)
	engine := NewWorkflowEngine(repo, registry, memEngine)

	// Seed a run marked Running and an orphaned Running step.
	runID := uuid.New()
	_ = repo.SaveRun(context.Background(), &domain.WorkflowRun{
		ID:        runID,
		OrgID:     uuid.New(),
		Status:    domain.RunRunning,
		Context:   json.RawMessage(`{}`),
		CreatedAt: time.Now(),
	})
	orphan := &domain.WorkflowStep{
		ID:        uuid.New(),
		RunID:     runID,
		NodeID:    "orphan",
		AgentName: "TestAgent",
		Goal:      "recover orphan",
		Status:    domain.StepRunning,
	}
	_ = repo.SaveStep(context.Background(), orphan)

	recovered, err := engine.RecoverInFlightRuns(context.Background())
	if err != nil {
		t.Fatalf("recovery error: %v", err)
	}
	if recovered != 1 {
		t.Fatalf("expected 1 recovered run, got %d", recovered)
	}
	// Recovery resets the orphan to Pending and re-drives the run, so the
	// step must reach Succeeded. Poll rather than sample: the re-spawned
	// scheduler legitimately moves it back through Running on the way.
	deadline := time.Now().Add(10 * time.Second)
	for {
		got, errGet := repo.GetStep(context.Background(), orphan.ID)
		if errGet == nil && got.Status == domain.StepSucceeded {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("orphaned step was never re-executed to completion; last status %v", got)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestWorkflowEngineDAGExecution(t *testing.T) {
	repo := NewMockRepo()
	registry := NewAgentRegistry()
	mockAgent := &MockAgent{name: "TestAgent", role: "Tester"}
	registry.Register(mockAgent)

	memRepo := &MockMemoryRepo{}
	memBus := memoryApp.NewEventBus()
	memEngine := memoryApp.NewMemoryEngine(memRepo, nil, memBus, 30.0)

	engine := NewWorkflowEngine(repo, registry, memEngine)

	// The DAG comes from the workflow definition, as in production: SubmitRun
	// scaffolds every step before it spawns its scheduler goroutine. (An
	// earlier version of this test injected the steps AFTER SubmitRun, racing
	// the already-live scheduler — which could finish the run off the
	// scaffolded noop step before the injected steps existed, leaving them
	// Pending forever. That race failed once on CI.)
	repo.definition = json.RawMessage(`{"steps":[
		{"node_id":"step1","agent_name":"TestAgent","goal":"exec step 1"},
		{"node_id":"step2","agent_name":"TestAgent","goal":"exec step 2","depends_on":["step1"]}
	]}`)

	orgID := uuid.New()
	run, err := engine.SubmitRun(context.Background(), orgID, uuid.New(), map[string]interface{}{}, map[string]interface{}{})
	if err != nil {
		t.Fatalf("failed to submit run: %v", err)
	}

	// Poll for a terminal state instead of a fixed sleep: the scheduler loop
	// ticks every 100ms, so a fixed 150ms was one CI hiccup away from flaking.
	var updatedRun *domain.WorkflowRun
	deadline := time.Now().Add(10 * time.Second)
	for {
		updatedRun, _ = repo.GetRun(context.Background(), orgID, run.ID)
		if updatedRun != nil && (updatedRun.Status == domain.RunSucceeded || updatedRun.Status == domain.RunFailed) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("run never reached a terminal state; last: %+v", updatedRun)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if updatedRun.Status != domain.RunSucceeded {
		t.Fatalf("expected run succeeded, got %s", updatedRun.Status)
	}

	steps, _ := repo.ListSteps(context.Background(), run.ID)
	if len(steps) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(steps))
	}
	for _, s := range steps {
		if s.Status != domain.StepSucceeded {
			t.Errorf("expected %s succeeded, got %s", s.NodeID, s.Status)
		}
	}

	// The depends_on edge must order execution, and the engine's step claim
	// must keep it exactly-once even with overlapping scheduler loops.
	if got := mockAgent.Executions(); len(got) != 2 || got[0] != "exec step 1" || got[1] != "exec step 2" {
		t.Errorf("expected exactly-once ordered execution [exec step 1, exec step 2], got %v", got)
	}
}
