package events

import (
	"context"
	"sync"
	"testing"
	"time"

	memoryApp "company-brain/api/internal/intelligence/memory/application"
	memoryDom "company-brain/api/internal/intelligence/memory/domain"
	"github.com/google/uuid"
)

// recordingMemoryRepo captures SaveExecution calls so we can prove the
// learning loop actually wrote memory from an outcome event.
type recordingMemoryRepo struct {
	mu         sync.Mutex
	executions []*memoryDom.ExecutionMemory
}

func (r *recordingMemoryRepo) SaveExecution(ctx context.Context, e *memoryDom.ExecutionMemory) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.executions = append(r.executions, e)
	return nil
}
func (r *recordingMemoryRepo) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.executions)
}

// Unused repository methods (no-ops for this test).
func (r *recordingMemoryRepo) SaveRecord(ctx context.Context, rec *memoryDom.MemoryRecord) error {
	return nil
}
func (r *recordingMemoryRepo) GetRecord(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer, key string) (*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (r *recordingMemoryRepo) GetRecordByID(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (r *recordingMemoryRepo) DeleteRecord(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer, key string) error {
	return nil
}
func (r *recordingMemoryRepo) ListRecords(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer) ([]*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (r *recordingMemoryRepo) ListRecordsFiltered(ctx context.Context, orgID uuid.UUID, layer memoryDom.MemoryLayer, allowedSensitivities []string) ([]*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (r *recordingMemoryRepo) SaveDecision(ctx context.Context, d *memoryDom.DecisionMemory) error {
	return nil
}
func (r *recordingMemoryRepo) GetDecision(ctx context.Context, orgID uuid.UUID, id uuid.UUID) (*memoryDom.DecisionMemory, error) {
	return nil, nil
}
func (r *recordingMemoryRepo) ListDecisions(ctx context.Context, orgID uuid.UUID) ([]*memoryDom.DecisionMemory, error) {
	return nil, nil
}
func (r *recordingMemoryRepo) ListExecutions(ctx context.Context, orgID uuid.UUID, agentName string) ([]*memoryDom.ExecutionMemory, error) {
	return nil, nil
}
func (r *recordingMemoryRepo) SaveConversation(ctx context.Context, c *memoryDom.ConversationMemory) error {
	return nil
}
func (r *recordingMemoryRepo) GetConversation(ctx context.Context, orgID uuid.UUID, sessionID uuid.UUID) (*memoryDom.ConversationMemory, error) {
	return nil, nil
}
func (r *recordingMemoryRepo) SaveSignal(ctx context.Context, s *memoryDom.KnowledgeSignal) error {
	return nil
}
func (r *recordingMemoryRepo) ListSignals(ctx context.Context, orgID uuid.UUID, entityID uuid.UUID) ([]*memoryDom.KnowledgeSignal, error) {
	return nil, nil
}
func (r *recordingMemoryRepo) ApplyTimeDecay(ctx context.Context, halfLifeDays float64) error {
	return nil
}
func (r *recordingMemoryRepo) ListRecordsByCategory(ctx context.Context, workspaceID uuid.UUID, category memoryDom.PersonalCategory, limit int) ([]*memoryDom.MemoryRecord, error) {
	return nil, nil
}
func (r *recordingMemoryRepo) GetTaxonomyCounts(ctx context.Context, workspaceID uuid.UUID) (map[memoryDom.PersonalCategory]int, error) {
	return nil, nil
}
func (r *recordingMemoryRepo) ListOrgIDs(ctx context.Context) ([]uuid.UUID, error) {
	return nil, nil
}

// TestLearningLoop_WorkflowCompletedRecordsMemory is the H3.1 acceptance test:
// publishing a Workflow.Completed event through the bus causes the
// MemoryEventSubscriber to record an execution memory — the loop the audit
// found severed (log-only no-ops) is connected end to end.
func TestLearningLoop_WorkflowCompletedRecordsMemory(t *testing.T) {
	repo := &recordingMemoryRepo{}
	engine := memoryApp.NewMemoryEngine(repo, nil, memoryApp.NewEventBus(), 30.0)

	bus := NewAsynchronousEventBus(nil, nil)
	bus.Start()
	defer bus.Stop()

	sub := NewMemoryEventSubscriber(engine, bus, nil)
	sub.Start(context.Background())

	orgID := uuid.New()
	bus.Publish(context.Background(), &CloudEvent{
		SpecVersion: "1.0",
		ID:          uuid.NewString(),
		Type:        WorkflowCompleted,
		Time:        time.Now(),
		OrgID:       orgID,
		Data: map[string]interface{}{
			"agent_name": "workflow-engine",
			"goal":       "quarterly compliance review",
		},
	})

	// Delivery is async; poll briefly.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if repo.count() > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if repo.count() == 0 {
		t.Fatal("Workflow.Completed did not record an execution memory — learning loop is not connected")
	}
	got := repo.executions[0]
	if got.Status != "succeeded" || got.OrgID != orgID {
		t.Errorf("recorded execution has wrong status/org: %+v", got)
	}
}
