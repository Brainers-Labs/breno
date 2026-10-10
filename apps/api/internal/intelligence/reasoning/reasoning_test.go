package reasoning

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"company-brain/api/internal/agent/domain"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	memoryDom "company-brain/api/internal/intelligence/memory/domain"
	"company-brain/api/internal/intelligence/reflection"
	"github.com/google/uuid"
)

type mockAgentRepo struct {
	goals       map[uuid.UUID]*domain.Goal
	decisions   map[uuid.UUID]*domain.Decision
	plans       map[uuid.UUID]*domain.Plan
	reflections map[uuid.UUID][]*domain.Reflection
	steps       map[uuid.UUID][]*domain.WorkflowStep
}

func (m *mockAgentRepo) SaveTask(ctx context.Context, t *domain.Task) error { return nil }
func (m *mockAgentRepo) GetTask(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.Task, error) {
	return nil, nil
}
func (m *mockAgentRepo) ListTasks(ctx context.Context, orgID uuid.UUID, agentName string) ([]*domain.Task, error) {
	return nil, nil
}
func (m *mockAgentRepo) SaveMessage(ctx context.Context, msg *domain.AgentMessage) error { return nil }
func (m *mockAgentRepo) ListMessages(ctx context.Context, taskID uuid.UUID) ([]*domain.AgentMessage, error) {
	return nil, nil
}
func (m *mockAgentRepo) SaveTemplate(ctx context.Context, t *domain.WorkflowTemplate) error {
	return nil
}
func (m *mockAgentRepo) GetTemplate(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.WorkflowTemplate, error) {
	return nil, nil
}
func (m *mockAgentRepo) ListTemplates(ctx context.Context, orgID uuid.UUID) ([]*domain.WorkflowTemplate, error) {
	return nil, nil
}
func (m *mockAgentRepo) GetTemplateByName(ctx context.Context, orgID uuid.UUID, name string) (*domain.WorkflowTemplate, error) {
	return nil, nil
}
func (m *mockAgentRepo) SaveVersion(ctx context.Context, v *domain.WorkflowVersion) error { return nil }
func (m *mockAgentRepo) GetVersionByID(ctx context.Context, versionID uuid.UUID) (*domain.WorkflowVersion, error) {
	return nil, nil
}

func (m *mockAgentRepo) GetActiveVersion(ctx context.Context, templateID uuid.UUID) (*domain.WorkflowVersion, error) {
	return nil, nil
}
func (m *mockAgentRepo) SaveRun(ctx context.Context, r *domain.WorkflowRun) error { return nil }
func (m *mockAgentRepo) GetRun(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.WorkflowRun, error) {
	return nil, nil
}
func (m *mockAgentRepo) GetRunByID(ctx context.Context, id uuid.UUID) (*domain.WorkflowRun, error) {
	return nil, nil
}
func (m *mockAgentRepo) ListRuns(ctx context.Context, orgID uuid.UUID) ([]*domain.WorkflowRun, error) {
	return nil, nil
}
func (m *mockAgentRepo) ListRunsByStatus(ctx context.Context, status domain.WorkflowRunStatus) ([]*domain.WorkflowRun, error) {
	return nil, nil
}
func (m *mockAgentRepo) SaveStep(ctx context.Context, s *domain.WorkflowStep) error { return nil }
func (m *mockAgentRepo) GetStep(ctx context.Context, id uuid.UUID) (*domain.WorkflowStep, error) {
	return nil, nil
}
func (m *mockAgentRepo) GetStepByNode(ctx context.Context, runID uuid.UUID, nodeID string) (*domain.WorkflowStep, error) {
	return nil, nil
}
func (m *mockAgentRepo) ListSteps(ctx context.Context, runID uuid.UUID) ([]*domain.WorkflowStep, error) {
	return m.steps[runID], nil
}

func (m *mockAgentRepo) SaveGoal(ctx context.Context, g *domain.Goal) error {
	m.goals[g.ID] = g
	return nil
}
func (m *mockAgentRepo) GetGoal(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.Goal, error) {
	g, ok := m.goals[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return g, nil
}
func (m *mockAgentRepo) GetGoalByID(ctx context.Context, id uuid.UUID) (*domain.Goal, error) {
	return m.GetGoal(ctx, uuid.Nil, id)
}
func (m *mockAgentRepo) ListGoals(ctx context.Context, orgID uuid.UUID) ([]*domain.Goal, error) {
	var list []*domain.Goal
	for _, g := range m.goals {
		list = append(list, g)
	}
	return list, nil
}

func (m *mockAgentRepo) SaveDecision(ctx context.Context, d *domain.Decision) error {
	m.decisions[d.ID] = d
	return nil
}
func (m *mockAgentRepo) GetDecision(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.Decision, error) {
	d, ok := m.decisions[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return d, nil
}
func (m *mockAgentRepo) ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*domain.Decision, error) {
	var list []*domain.Decision
	for _, d := range m.decisions {
		list = append(list, d)
	}
	return list, nil
}
func (m *mockAgentRepo) GetDecisionByGoal(ctx context.Context, orgID uuid.UUID, goalID uuid.UUID) (*domain.Decision, error) {
	for _, d := range m.decisions {
		if d.GoalID != nil && *d.GoalID == goalID {
			return d, nil
		}
	}
	return nil, fmt.Errorf("not found")
}

func (m *mockAgentRepo) SavePlan(ctx context.Context, p *domain.Plan) error {
	m.plans[p.ID] = p
	return nil
}
func (m *mockAgentRepo) GetPlan(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.Plan, error) {
	p, ok := m.plans[id]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	return p, nil
}
func (m *mockAgentRepo) GetPlanByVersion(ctx context.Context, orgID uuid.UUID, goalID uuid.UUID, version int) (*domain.Plan, error) {
	for _, p := range m.plans {
		if p.GoalID == goalID && p.Version == version {
			return p, nil
		}
	}
	return nil, fmt.Errorf("not found")
}
func (m *mockAgentRepo) ListPlansByGoal(ctx context.Context, orgID uuid.UUID, goalID uuid.UUID) ([]*domain.Plan, error) {
	var list []*domain.Plan
	for _, p := range m.plans {
		if p.GoalID == goalID {
			list = append(list, p)
		}
	}
	return list, nil
}

func (m *mockAgentRepo) SaveReflection(ctx context.Context, r *domain.Reflection) error {
	m.reflections[r.WorkflowRunID] = append(m.reflections[r.WorkflowRunID], r)
	return nil
}
func (m *mockAgentRepo) GetReflectionByRun(ctx context.Context, orgID uuid.UUID, runID uuid.UUID) ([]*domain.Reflection, error) {
	return m.reflections[runID], nil
}

type mockMemoryRepo struct{}

func (mr *mockMemoryRepo) SaveRecord(ctx context.Context, r *memoryDom.MemoryRecord) error {
	return nil
}
func (mr *mockMemoryRepo) GetRecord(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer, key string) (*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (mr *mockMemoryRepo) GetRecordByID(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (mr *mockMemoryRepo) DeleteRecord(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer, key string) error {
	return nil
}
func (mr *mockMemoryRepo) ListRecords(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer) ([]*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (mr *mockMemoryRepo) ListRecordsFiltered(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer, allowedSensitivities []string) ([]*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (mr *mockMemoryRepo) SaveDecision(ctx context.Context, d *memoryDom.DecisionMemory) error {
	return nil
}
func (mr *mockMemoryRepo) GetDecision(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*memoryDom.DecisionMemory, error) {
	return nil, nil
}
func (mr *mockMemoryRepo) ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*memoryDom.DecisionMemory, error) {
	return nil, nil
}
func (mr *mockMemoryRepo) SaveExecution(ctx context.Context, e *memoryDom.ExecutionMemory) error {
	return nil
}
func (mr *mockMemoryRepo) ListExecutions(ctx context.Context, orgID uuid.UUID, agentName string) ([]*memoryDom.ExecutionMemory, error) {
	return nil, nil
}
func (mr *mockMemoryRepo) SaveConversation(ctx context.Context, c *memoryDom.ConversationMemory) error {
	return nil
}
func (mr *mockMemoryRepo) GetConversation(ctx context.Context, orgID uuid.UUID, sessionID uuid.UUID) (*memoryDom.ConversationMemory, error) {
	return nil, nil
}
func (mr *mockMemoryRepo) SaveSignal(ctx context.Context, s *memoryDom.KnowledgeSignal) error {
	return nil
}
func (mr *mockMemoryRepo) ListSignals(ctx context.Context, orgID uuid.UUID, entityID uuid.UUID) ([]*memoryDom.KnowledgeSignal, error) {
	return nil, nil
}
func (mr *mockMemoryRepo) ApplyTimeDecay(ctx context.Context, halfLifeDays float64) error { return nil }
func (mr *mockMemoryRepo) ListRecordsByCategory(ctx context.Context, workspaceID uuid.UUID, category memoryDom.PersonalCategory, limit int) ([]*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (mr *mockMemoryRepo) GetTaxonomyCounts(ctx context.Context, workspaceID uuid.UUID) (map[memoryDom.PersonalCategory]int, error) {
	return nil, nil
}
func (mr *mockMemoryRepo) ListOrgIDs(ctx context.Context) ([]uuid.UUID, error) {
	return nil, nil
}

func TestDeliberativeReasoningAndReflection(t *testing.T) {
	repo := &mockAgentRepo{
		goals:       make(map[uuid.UUID]*domain.Goal),
		decisions:   make(map[uuid.UUID]*domain.Decision),
		plans:       make(map[uuid.UUID]*domain.Plan),
		reflections: make(map[uuid.UUID][]*domain.Reflection),
		steps:       make(map[uuid.UUID][]*domain.WorkflowStep),
	}

	// 1. Deliberative Reasoning Engine Test
	re := NewReasoningEngine(repo, &DefaultStrategyEvaluator{})
	goalID := uuid.New()
	orgID := uuid.New()
	goal := &domain.Goal{
		ID:        goalID,
		OrgID:     orgID,
		Title:     "Compliance Audit Goal",
		Priority:  "High",
		Status:    domain.GoalCreated,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	_ = repo.SaveGoal(context.Background(), goal)

	res, err := re.Reason(context.Background(), goalID, "Establish security scan rules")
	if err != nil {
		t.Fatalf("reasoning failed: %v", err)
	}

	if res.ChosenAlternative.Strategy != "Balanced" {
		t.Errorf("expected strategy Balanced, got %s", res.ChosenAlternative.Strategy)
	}

	var chain map[string]interface{}
	_ = json.Unmarshal(res.Decision.ReasoningChain, &chain)
	if len(chain["assumptions"].([]interface{})) == 0 {
		t.Errorf("expected assumptions in reasoning chain, got empty")
	}

	// 2. Reflection Engine & Learning Signal Test
	memBus := memoryApp.NewEventBus()
	memEngine := memoryApp.NewMemoryEngine(&mockMemoryRepo{}, nil, memBus, 30.0)
	refEngine := reflection.NewReflectionEngine(repo, memEngine)

	runID := uuid.New()
	repo.steps[runID] = []*domain.WorkflowStep{
		{
			ID:     uuid.New(),
			RunID:  runID,
			NodeID: "compliance_check",
			Status: domain.StepSucceeded,
		},
	}

	ref, errRef := refEngine.Reflect(context.Background(), orgID, runID)
	if errRef != nil {
		t.Fatalf("reflection failed: %v", errRef)
	}

	if ref.ExecutionAccuracy != 1.0 {
		t.Errorf("expected execution accuracy 1.0, got %f", ref.ExecutionAccuracy)
	}

	var cf map[string]interface{}
	_ = json.Unmarshal(ref.CounterfactualAnalysis, &cf)
	if cf["chosen_strategy"] != "Balanced" {
		t.Errorf("expected chosen strategy Balanced in counterfactual analysis, got %v", cf["chosen_strategy"])
	}
}
