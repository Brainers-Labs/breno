package application

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"company-brain/api/internal/agent/domain"
	memoryApp "company-brain/api/internal/intelligence/memory/application"
	memoryDom "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// MockAgent implements domain.Agent
type MockAgent struct {
	name string
	role string
}

func (a *MockAgent) Name() string { return a.name }
func (a *MockAgent) Role() string { return a.role }
func (a *MockAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	if task.Goal == "fail" {
		return nil, errors.New("mock execution failure")
	}
	return &domain.TaskResult{
		Status:     domain.StatusSucceeded,
		Outputs:    json.RawMessage(`{"result":"mock_ok"}`),
		DurationMS: 50,
		Cost:       0.002,
	}, nil
}

// MockRepo implements domain.Repository
type MockRepo struct {
	mu    sync.RWMutex
	tasks map[uuid.UUID]*domain.Task
}

func NewMockRepo() *MockRepo {
	return &MockRepo{tasks: make(map[uuid.UUID]*domain.Task)}
}

// SaveTask and GetTask store and return copies, matching the Postgres
// repository's semantics: callers never share memory through the repo.
// Storing the raw pointer lets the orchestrator's background goroutine
// race with test readers.
func (r *MockRepo) SaveTask(ctx context.Context, t *domain.Task) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *t
	r.tasks[t.ID] = &cp
	return nil
}

func (r *MockRepo) GetTask(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*domain.Task, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tasks[id]
	if !ok {
		return nil, errors.New("task not found")
	}
	cp := *t
	return &cp, nil
}

func (r *MockRepo) ListTasks(ctx context.Context, orgID uuid.UUID, agentName string) ([]*domain.Task, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	var list []*domain.Task
	for _, t := range r.tasks {
		if agentName == "" || t.AgentName == agentName {
			list = append(list, t)
		}
	}
	return list, nil
}

func (r *MockRepo) SaveMessage(ctx context.Context, m *domain.AgentMessage) error { return nil }
func (r *MockRepo) ListMessages(ctx context.Context, taskID uuid.UUID) ([]*domain.AgentMessage, error) {
	return nil, nil
}

// MockMemoryRepo implements memoryDom.Repository
type MockMemoryRepo struct{}

func (r *MockMemoryRepo) SaveRecord(ctx context.Context, rec *memoryDom.MemoryRecord) error {
	return nil
}
func (r *MockMemoryRepo) GetRecord(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer, key string) (*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (r *MockMemoryRepo) GetRecordByID(ctx context.Context, id uuid.UUID) (*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (r *MockMemoryRepo) DeleteRecord(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer, key string) error {
	return nil
}
func (r *MockMemoryRepo) ListRecords(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer) ([]*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (r *MockMemoryRepo) SaveDecision(ctx context.Context, d *memoryDom.DecisionMemory) error {
	return nil
}
func (r *MockMemoryRepo) GetDecision(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*memoryDom.DecisionMemory, error) {
	return nil, nil
}
func (r *MockMemoryRepo) ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*memoryDom.DecisionMemory, error) {
	return nil, nil
}
func (r *MockMemoryRepo) SaveExecution(ctx context.Context, e *memoryDom.ExecutionMemory) error {
	return nil
}
func (r *MockMemoryRepo) ListExecutions(ctx context.Context, orgID uuid.UUID, agentName string) ([]*memoryDom.ExecutionMemory, error) {
	return nil, nil
}
func (r *MockMemoryRepo) SaveConversation(ctx context.Context, c *memoryDom.ConversationMemory) error {
	return nil
}
func (r *MockMemoryRepo) GetConversation(ctx context.Context, orgID uuid.UUID, sessionID uuid.UUID) (*memoryDom.ConversationMemory, error) {
	return nil, nil
}
func (r *MockMemoryRepo) SaveSignal(ctx context.Context, s *memoryDom.KnowledgeSignal) error {
	return nil
}
func (r *MockMemoryRepo) ListSignals(ctx context.Context, orgID uuid.UUID, entityID uuid.UUID) ([]*memoryDom.KnowledgeSignal, error) {
	return nil, nil
}
func (r *MockMemoryRepo) ApplyTimeDecay(ctx context.Context, halfLifeDays float64) error { return nil }

func TestOrchestratorTaskExecution(t *testing.T) {
	repo := NewMockRepo()
	registry := NewAgentRegistry()
	mockAgent := &MockAgent{name: "TestAgent", role: "Tester"}
	registry.Register(mockAgent)

	memRepo := &MockMemoryRepo{}
	memBus := memoryApp.NewEventBus()
	memEngine := memoryApp.NewMemoryEngine(memRepo, nil, memBus, 30.0)

	orch := NewOrchestrator(repo, registry, memEngine)

	orgID := uuid.New()
	task, err := orch.SubmitTask(context.Background(), orgID, "TestAgent", "test goal", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("failed to submit task: %v", err)
	}

	if task.Status != domain.StatusPending {
		t.Errorf("expected pending task status, got %s", task.Status)
	}

	// Give goroutine time to complete execution
	time.Sleep(100 * time.Millisecond)

	executedTask, errGet := repo.GetTask(context.Background(), orgID, task.ID)
	if errGet != nil {
		t.Fatalf("failed to fetch task: %v", errGet)
	}

	if executedTask.Status != domain.StatusSucceeded {
		t.Errorf("expected succeeded task status, got %s", executedTask.Status)
	}

	var outputs map[string]string
	_ = json.Unmarshal(executedTask.Outputs, &outputs)
	if outputs["result"] != "mock_ok" {
		t.Errorf("expected mock output result to be mock_ok, got %s", outputs["result"])
	}
}
