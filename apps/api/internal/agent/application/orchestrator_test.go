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

// MockAgent implements domain.Agent. It records the goal of every Execute
// call so tests can assert exactly-once, dependency-ordered execution.
type MockAgent struct {
	name string
	role string

	mu       sync.Mutex
	executed []string
}

func (a *MockAgent) Name() string { return a.name }
func (a *MockAgent) Role() string { return a.role }

// Executions returns the goals passed to Execute, in call order.
func (a *MockAgent) Executions() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.executed...)
}

func (a *MockAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	a.mu.Lock()
	a.executed = append(a.executed, task.Goal)
	a.mu.Unlock()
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

// MockRepo implements domain.Repository. Runs and steps live in their own
// maps (an earlier version packed both into the tasks map, which dropped
// RunID and DependsOn — so the DAG tests never exercised dependency order).
type MockRepo struct {
	mu    sync.RWMutex
	tasks map[uuid.UUID]*domain.Task
	runs  map[uuid.UUID]*domain.WorkflowRun
	steps map[uuid.UUID]*domain.WorkflowStep
	// definition is returned by GetVersionByID; tests may set it before
	// SubmitRun. Defaults to a single-step noop workflow.
	definition json.RawMessage
}

func NewMockRepo() *MockRepo {
	return &MockRepo{
		tasks: make(map[uuid.UUID]*domain.Task),
		runs:  make(map[uuid.UUID]*domain.WorkflowRun),
		steps: make(map[uuid.UUID]*domain.WorkflowStep),
	}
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
func (r *MockMemoryRepo) GetRecordByID(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (r *MockMemoryRepo) DeleteRecord(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer, key string) error {
	return nil
}
func (r *MockMemoryRepo) ListRecords(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer) ([]*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (r *MockMemoryRepo) ListRecordsFiltered(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer, allowedSensitivities []string) ([]*memoryDom.MemoryRecord, error) {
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
func (r *MockMemoryRepo) ListRecordsByCategory(ctx context.Context, workspaceID uuid.UUID, category memoryDom.PersonalCategory, limit int) ([]*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (r *MockMemoryRepo) GetTaxonomyCounts(ctx context.Context, workspaceID uuid.UUID) (map[memoryDom.PersonalCategory]int, error) {
	return nil, nil
}
func (r *MockMemoryRepo) ListOrgIDs(ctx context.Context) ([]uuid.UUID, error) {
	return nil, nil
}

// blockingAgent never returns until released, so it pins a worker.
type blockingAgent struct{ release chan struct{} }

func (a *blockingAgent) Name() string { return "BlockingAgent" }
func (a *blockingAgent) Role() string { return "Blocker" }
func (a *blockingAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	<-a.release
	return &domain.TaskResult{Status: domain.StatusSucceeded, Outputs: json.RawMessage(`{}`)}, nil
}

// TestOrchestrator_BackpressureWhenSaturated is the H2.2 acceptance test: a
// full bounded queue sheds new work with ErrOrchestratorBusy instead of
// spawning unbounded goroutines. We shrink the pool to make saturation
// reachable deterministically.
func TestOrchestrator_BackpressureWhenSaturated(t *testing.T) {
	repo := NewMockRepo()
	registry := NewAgentRegistry()
	release := make(chan struct{})
	registry.Register(&blockingAgent{release: release})

	memEngine := memoryApp.NewMemoryEngine(&MockMemoryRepo{}, nil, memoryApp.NewEventBus(), 30.0)
	orch := NewOrchestrator(repo, registry, memEngine)
	orch.Stop() // stop the default pool

	// Rebuild with a tiny pool + queue we can saturate.
	orch.workers = 1
	orch.jobs = make(chan taskJob, 1)
	orch.stop = make(chan struct{})
	orch.once = sync.Once{}
	orch.Start()
	defer func() { close(release); orch.Stop() }()

	// With a 1-worker, 1-deep pool and every task blocking, submitting many
	// tasks must saturate and shed at least one with backpressure — the pool
	// cannot accept unbounded work. (We don't assert which submissions
	// succeed, only that saturation produces ErrOrchestratorBusy.)
	accepted, shed := 0, 0
	for i := 0; i < 50; i++ {
		if _, err := orch.SubmitTask(context.Background(), uuid.New(), nil, "BlockingAgent", "g", json.RawMessage(`{}`)); err == ErrOrchestratorBusy {
			shed++
		} else if err == nil {
			accepted++
		} else {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if shed == 0 {
		t.Fatalf("expected backpressure under saturation; accepted=%d shed=%d", accepted, shed)
	}
	// The pool is bounded: it cannot have accepted anywhere near all 50.
	if accepted > 5 {
		t.Errorf("bounded pool accepted too many blocked tasks: %d", accepted)
	}
}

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
	task, err := orch.SubmitTask(context.Background(), orgID, nil, "TestAgent", "test goal", json.RawMessage(`{}`))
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
