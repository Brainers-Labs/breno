package application

import (
	"context"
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
	return &domain.WorkflowVersion{ID: versionID, Definition: []byte(`{"steps":[{"node_id":"noop","agent_name":"TestAgent","goal":"noop"}]}`)}, nil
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

func (r *MockRepo) SaveRun(ctx context.Context, run *domain.WorkflowRun) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	// Storing under id
	r.tasks[run.ID] = &domain.Task{
		ID:        run.ID,
		Goal:      string(run.Status),
		Inputs:    run.Context,
		CreatedAt: run.CreatedAt,
	}
	return nil
}

func (r *MockRepo) GetRun(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.WorkflowRun, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tasks[id]
	if !ok {
		return nil, nil
	}
	return &domain.WorkflowRun{
		ID:                t.ID,
		OrgID:             orgID,
		WorkflowVersionID: uuid.Nil,
		Status:            domain.WorkflowRunStatus(t.Goal),
		Context:           t.Inputs,
		CreatedAt:         t.CreatedAt,
	}, nil
}

func (r *MockRepo) GetRunByID(ctx context.Context, id uuid.UUID) (*domain.WorkflowRun, error) {
	return r.GetRun(ctx, uuid.Nil, id)
}

func (r *MockRepo) ListRuns(ctx context.Context, orgID uuid.UUID) ([]*domain.WorkflowRun, error) {
	return nil, nil
}

func (r *MockRepo) ListRunsByStatus(ctx context.Context, status domain.WorkflowRunStatus) ([]*domain.WorkflowRun, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var out []*domain.WorkflowRun
	for _, t := range r.tasks {
		if domain.WorkflowRunStatus(t.Goal) == status {
			out = append(out, &domain.WorkflowRun{ID: t.ID, Status: status})
		}
	}
	return out, nil
}

func (r *MockRepo) SaveStep(ctx context.Context, s *domain.WorkflowStep) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tasks[s.ID] = &domain.Task{
		ID:        s.ID,
		Goal:      string(s.Status),
		AgentName: s.NodeID,
		Inputs:    s.RuntimeOutput,
	}
	return nil
}

func (r *MockRepo) GetStep(ctx context.Context, id uuid.UUID) (*domain.WorkflowStep, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tasks[id]
	if !ok {
		return nil, nil
	}
	return &domain.WorkflowStep{
		ID:            t.ID,
		RunID:         uuid.Nil,
		NodeID:        t.AgentName,
		AgentName:     "TestAgent",
		Status:        domain.WorkflowStepStatus(t.Goal),
		RuntimeOutput: t.Inputs,
	}, nil
}

func (r *MockRepo) GetStepByNode(ctx context.Context, runID uuid.UUID, nodeID string) (*domain.WorkflowStep, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, t := range r.tasks {
		if t.AgentName == nodeID {
			return &domain.WorkflowStep{
				ID:            t.ID,
				RunID:         runID,
				NodeID:        t.AgentName,
				AgentName:     "TestAgent",
				Status:        domain.WorkflowStepStatus(t.Goal),
				RuntimeOutput: t.Inputs,
			}, nil
		}
	}
	return nil, nil
}

func (r *MockRepo) ListSteps(ctx context.Context, runID uuid.UUID) ([]*domain.WorkflowStep, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var steps []*domain.WorkflowStep
	for _, t := range r.tasks {
		if t.AgentName != "" {
			steps = append(steps, &domain.WorkflowStep{
				ID:            t.ID,
				RunID:         runID,
				NodeID:        t.AgentName,
				AgentName:     "TestAgent",
				Status:        domain.WorkflowStepStatus(t.Goal),
				RuntimeOutput: t.Inputs,
			})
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

	run, _ := engine.SubmitRun(context.Background(), uuid.New(), uuid.New(), map[string]interface{}{}, map[string]interface{}{})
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

	// Seed a run marked Running (the MockRepo encodes run status in a task's
	// Goal field) and an orphaned Running step.
	runID := uuid.New()
	repo.mu.Lock()
	repo.tasks[runID] = &domain.Task{ID: runID, Goal: string(domain.RunRunning)}
	repo.mu.Unlock()
	orphan := &domain.WorkflowStep{
		ID:        uuid.New(),
		RunID:     runID,
		NodeID:    "orphan",
		AgentName: "TestAgent",
		Status:    domain.StepRunning,
	}
	_ = repo.SaveStep(context.Background(), orphan)

	recovered, err := engine.RecoverInFlightRuns(context.Background())
	if err != nil {
		t.Fatalf("recovery error: %v", err)
	}
	// The single-map mock encodes both runs and steps by status string, so
	// the exact count is unreliable here; the load-bearing property is that
	// at least one Running run was recovered and the orphaned step was reset.
	if recovered < 1 {
		t.Fatalf("expected at least 1 recovered run, got %d", recovered)
	}
	got, _ := repo.GetStep(context.Background(), orphan.ID)
	if got.Status == domain.StepRunning {
		t.Error("orphaned Running step should have been reset for recovery")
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

	orgID := uuid.New()
	run, err := engine.SubmitRun(context.Background(), orgID, uuid.New(), map[string]interface{}{}, map[string]interface{}{})
	if err != nil {
		t.Fatalf("failed to submit run: %v", err)
	}

	// Manually inject steps into memory repository
	step1 := &domain.WorkflowStep{
		ID:        uuid.New(),
		RunID:     run.ID,
		NodeID:    "step1",
		AgentName: "TestAgent",
		Goal:      "exec step 1",
		Status:    domain.StepPending,
		DependsOn: []string{},
	}
	step2 := &domain.WorkflowStep{
		ID:        uuid.New(),
		RunID:     run.ID,
		NodeID:    "step2",
		AgentName: "TestAgent",
		Goal:      "exec step 2",
		Status:    domain.StepPending,
		DependsOn: []string{"step1"},
	}

	_ = repo.SaveStep(context.Background(), step1)
	_ = repo.SaveStep(context.Background(), step2)

	// Trigger run DAG scheduler manually
	go engine.executeRun(run.ID)

	time.Sleep(150 * time.Millisecond)

	s1, _ := repo.GetStep(context.Background(), step1.ID)
	s2, _ := repo.GetStep(context.Background(), step2.ID)

	if s1.Status != domain.StepSucceeded {
		t.Errorf("expected step1 succeeded, got %s", s1.Status)
	}
	if s2.Status != domain.StepSucceeded {
		t.Errorf("expected step2 succeeded, got %s", s2.Status)
	}

	updatedRun, _ := repo.GetRun(context.Background(), orgID, run.ID)
	if updatedRun.Status != domain.RunSucceeded {
		t.Errorf("expected run succeeded, got %s", updatedRun.Status)
	}
}
