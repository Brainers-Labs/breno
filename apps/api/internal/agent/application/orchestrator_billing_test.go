package application

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/billing"
	memoryApp "company-brain/api/internal/intelligence/memory/application"

	"github.com/google/uuid"
)

// fakeBilling is an in-memory stand-in for *billing.Service — a real wallet
// balance (so a refused reserve is a genuine consequence, not a canned
// answer) plus a record of every call, so tests can assert exactly what was
// charged and why.
type fakeBilling struct {
	mu      sync.Mutex
	balance int64
	debits  []ledgerCall
	refunds []ledgerCall
}

type ledgerCall struct {
	coins  int64
	key    string
	reason string
}

func newFakeBilling(startingBalance int64) *fakeBilling {
	return &fakeBilling{balance: startingBalance}
}

func (f *fakeBilling) Debit(ctx context.Context, orgID uuid.UUID, coins int64, key, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.balance-coins < 0 {
		return billing.ErrInsufficientBalance
	}
	f.balance -= coins
	f.debits = append(f.debits, ledgerCall{coins, key, reason})
	return nil
}

func (f *fakeBilling) Refund(ctx context.Context, orgID uuid.UUID, coins int64, key, reason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.balance += coins
	f.refunds = append(f.refunds, ledgerCall{coins, key, reason})
	return nil
}

func (f *fakeBilling) snapshot() (bal int64, debits, refunds []ledgerCall) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.balance, append([]ledgerCall(nil), f.debits...), append([]ledgerCall(nil), f.refunds...)
}

func newTestOrchestrator(t *testing.T, agent domain.Agent) (*Orchestrator, *MockRepo, *fakeBilling) {
	t.Helper()
	repo := NewMockRepo()
	registry := NewAgentRegistry()
	registry.Register(agent)
	memRepo := &MockMemoryRepo{}
	memEngine := memoryApp.NewMemoryEngine(memRepo, nil, memoryApp.NewEventBus(), 30.0)
	orch := NewOrchestrator(repo, registry, memEngine)
	fb := newFakeBilling(100)
	orch.SetBilling(fb)
	return orch, repo, fb
}

func TestOrchestratorReservesThenSettlesExtraOnExpensiveRun(t *testing.T) {
	// Cost high enough that actual coins (cost * margin * 100) exceeds the
	// 2-coin reserve, so a real settle debit must follow.
	agent := &mockCostAgent{name: "Expensive", cost: 0.02} // 0.02 * 2 * 100 = 4 coins
	orch, repo, fb := newTestOrchestrator(t, agent)

	orgID := uuid.New()
	task, err := orch.SubmitTask(context.Background(), orgID, nil, "Expensive", "goal", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("SubmitTask: %v", err)
	}

	bal, _, _ := fb.snapshot()
	if bal != 98 {
		t.Fatalf("balance right after reserve = %d, want 98 (100 - 2 reserved)", bal)
	}

	waitForTaskStatus(t, repo, orgID, task.ID, domain.StatusSucceeded)

	bal, debits, refunds := fb.snapshot()
	if bal != 96 {
		t.Fatalf("final balance = %d, want 96 (100 - 2 reserved - 2 settled)", bal)
	}
	if len(debits) != 2 {
		t.Fatalf("expected 2 debits (reserve + settle), got %d: %+v", len(debits), debits)
	}
	if len(refunds) != 0 {
		t.Fatalf("expected no refunds on a succeeded run, got %+v", refunds)
	}
	if debits[0].coins != agentRunReserveCoins {
		t.Errorf("reserve debit = %d, want %d", debits[0].coins, agentRunReserveCoins)
	}
	if debits[1].coins != 2 {
		t.Errorf("settle debit = %d, want 2 (4 actual - 2 already reserved)", debits[1].coins)
	}
	// Reserve and settle must use *different* idempotency keys — if they
	// matched, the settle debit would be silently skipped as a duplicate of
	// the reserve (the ledger's whole point is deduping same-key writes).
	if debits[0].key == debits[1].key {
		t.Errorf("reserve and settle must not share an idempotency key, both were %q", debits[0].key)
	}
	if debits[1].key != "agent_settle_"+task.ID.String() {
		t.Errorf("settle key = %q, want to contain the task id", debits[1].key)
	}
}

func TestOrchestratorSettlesNoExtraWhenCostAtOrBelowReserve(t *testing.T) {
	// MockAgent's default result has Cost: 0.002 -> 0.002*2*100 = 0.4 -> floored
	// well under the 2-coin reserve, so no additional debit should happen.
	agent := &MockAgent{name: "Cheap", role: "Tester"}
	orch, repo, fb := newTestOrchestrator(t, agent)

	orgID := uuid.New()
	task, err := orch.SubmitTask(context.Background(), orgID, nil, "Cheap", "goal", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("SubmitTask: %v", err)
	}
	waitForTaskStatus(t, repo, orgID, task.ID, domain.StatusSucceeded)

	bal, debits, refunds := fb.snapshot()
	if bal != 98 {
		t.Fatalf("final balance = %d, want 98 (just the 2-coin reserve, no extra settle)", bal)
	}
	if len(debits) != 1 {
		t.Fatalf("expected exactly 1 debit (the reserve, no settle-extra), got %d: %+v", len(debits), debits)
	}
	if len(refunds) != 0 {
		t.Fatalf("expected no refunds on a succeeded run, got %+v", refunds)
	}
}

func TestOrchestratorRefundsReserveOnExecutionFailure(t *testing.T) {
	agent := &MockAgent{name: "Failer", role: "Tester"}
	orch, repo, fb := newTestOrchestrator(t, agent)

	orgID := uuid.New()
	task, err := orch.SubmitTask(context.Background(), orgID, nil, "Failer", "fail", json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("SubmitTask: %v", err)
	}
	waitForTaskStatus(t, repo, orgID, task.ID, domain.StatusFailed)

	bal, debits, refunds := fb.snapshot()
	if bal != 100 {
		t.Fatalf("final balance = %d, want 100 (reserve fully refunded — a failed operation is not charged)", bal)
	}
	if len(debits) != 1 {
		t.Fatalf("expected exactly 1 debit (the reserve), got %d", len(debits))
	}
	if len(refunds) != 1 || refunds[0].coins != agentRunReserveCoins {
		t.Fatalf("expected the full reserve refunded, got %+v", refunds)
	}
}

func TestOrchestratorRefusesSubmitWhenBalanceCantCoverReserve(t *testing.T) {
	agent := &MockAgent{name: "Broke", role: "Tester"}
	repo := NewMockRepo()
	registry := NewAgentRegistry()
	registry.Register(agent)
	memRepo := &MockMemoryRepo{}
	memEngine := memoryApp.NewMemoryEngine(memRepo, nil, memoryApp.NewEventBus(), 30.0)
	orch := NewOrchestrator(repo, registry, memEngine)
	fb := newFakeBilling(1) // less than the 2-coin reserve
	orch.SetBilling(fb)

	orgID := uuid.New()
	task, err := orch.SubmitTask(context.Background(), orgID, nil, "Broke", "goal", json.RawMessage(`{}`))
	if err == nil {
		t.Fatal("expected SubmitTask to refuse when the wallet can't cover the reserve")
	}
	if task != nil {
		t.Fatal("expected no task to be returned on refusal")
	}
	bal, debits, _ := fb.snapshot()
	if bal != 1 {
		t.Fatalf("balance = %d, want unchanged at 1 (nothing should be charged for a refused submission)", bal)
	}
	if len(debits) != 0 {
		t.Fatalf("expected no debits recorded for a refused reserve attempt, got %+v", debits)
	}
	// No task should ever have been persisted — a refused reserve means the
	// task never existed, not that it exists in some ghost state.
	if len(repo.tasks) != 0 {
		t.Fatalf("expected no task to be persisted, repo has %d", len(repo.tasks))
	}
}

// mockCostAgent is like MockAgent but with a configurable Cost, to exercise
// the settle-extra-debit path without changing MockAgent's fixed 0.002 and
// risking breaking other tests that depend on it.
type mockCostAgent struct {
	name string
	cost float64
}

func (a *mockCostAgent) Name() string { return a.name }
func (a *mockCostAgent) Role() string { return "Tester" }
func (a *mockCostAgent) Execute(ctx context.Context, task *domain.Task) (*domain.TaskResult, error) {
	return &domain.TaskResult{Status: domain.StatusSucceeded, Outputs: json.RawMessage(`{}`), DurationMS: 10, Cost: a.cost}, nil
}

func waitForTaskStatus(t *testing.T, repo *MockRepo, orgID, taskID uuid.UUID, want domain.TaskStatus) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		task, err := repo.GetTask(context.Background(), orgID, taskID)
		if err == nil && task.Status == want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("task never reached status %s", want)
}
