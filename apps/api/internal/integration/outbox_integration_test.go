package integration

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"company-brain/api/internal/events"
	"company-brain/api/internal/infrastructure/database/postgres/postgrestest"
)

// countingSink records delivered events (stands in for the bus).
type countingSink struct {
	mu      sync.Mutex
	seen    map[string]int
	failIDs map[string]bool
}

func newCountingSink() *countingSink {
	return &countingSink{seen: map[string]int{}, failIDs: map[string]bool{}}
}

func (s *countingSink) DeliverSync(ctx context.Context, e *events.CloudEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.seen[e.ID]++
	if s.failIDs[e.ID] {
		return context.DeadlineExceeded // simulate a subscriber failure
	}
	return nil
}

func (s *countingSink) count(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seen[id]
}

// outboxTestPool is testPool's pool, and shares its tenant-scoping hook: the
// outbox is a global queue (event_outbox is deliberately exempt from row-level
// security) but the rows it delivers are not, so the tests here read and write
// tenant tables through the same scoped path the API uses.
func outboxTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return postgrestest.Pool(t)
}

// outboxTestOrg creates the workspace the events belong to. An event always
// belongs to a workspace — the outbox row carries org_id and the FK says so —
// so a test that invents an org id is testing a state the database will not
// accept.
func outboxTestOrg(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	return seedOrg(t, pool, "Outbox Org")
}

// TestOutbox_CommittedEventsDeliverExactlyOnce is the H2.1 acceptance test:
// an event written in a committed transaction is delivered, a rolled-back one
// never is, and delivery marks the row so it is not redelivered.
func TestOutbox_CommittedEventsDeliverExactlyOnce(t *testing.T) {
	pool := outboxTestPool(t)
	ctx := context.Background()
	org := outboxTestOrg(t, pool)
	writer := events.NewOutboxWriter()
	sink := newCountingSink()
	dispatcher := events.NewOutboxDispatcher(pool, sink, nil)

	committedID := uuid.NewString()
	rolledBackID := uuid.NewString()
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, "DELETE FROM event_outbox WHERE id = ANY($1)", []string{committedID, rolledBackID})
	})

	// Committed transaction → event must be delivered.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	if err := writer.WriteTx(ctx, tx, &events.CloudEvent{ID: committedID, Type: events.SystemBooted, OrgID: org}); err != nil {
		t.Fatalf("write committed: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}

	// Rolled-back transaction → event must NOT be delivered.
	tx2, _ := pool.Begin(ctx)
	_ = writer.WriteTx(ctx, tx2, &events.CloudEvent{ID: rolledBackID, Type: events.SystemBooted, OrgID: org})
	_ = tx2.Rollback(ctx)

	// Drain a few times; delivery must be exactly once for the committed event.
	for i := 0; i < 5; i++ {
		dispatcher.RunOnceForTest(ctx)
		time.Sleep(10 * time.Millisecond)
	}

	if got := sink.count(committedID); got != 1 {
		t.Errorf("committed event should deliver exactly once, got %d", got)
	}
	if got := sink.count(rolledBackID); got != 0 {
		t.Errorf("rolled-back event must never deliver, got %d", got)
	}
}

// TestOutbox_FailedDeliveryRetains proves a failing delivery leaves the row
// undispatched (durable, retried) rather than dropping it — the "lose zero
// events on failure" property.
func TestOutbox_FailedDeliveryRetains(t *testing.T) {
	pool := outboxTestPool(t)
	ctx := context.Background()
	org := outboxTestOrg(t, pool)
	writer := events.NewOutboxWriter()
	sink := newCountingSink()
	dispatcher := events.NewOutboxDispatcher(pool, sink, nil)

	id := uuid.NewString()
	sink.failIDs[id] = true
	t.Cleanup(func() { _, _ = pool.Exec(ctx, "DELETE FROM event_outbox WHERE id = $1", id) })

	tx, _ := pool.Begin(ctx)
	_ = writer.WriteTx(ctx, tx, &events.CloudEvent{ID: id, Type: events.SystemBooted, OrgID: org})
	_ = tx.Commit(ctx)

	dispatcher.RunOnceForTest(ctx)

	var dispatchedAt *time.Time
	var attempts int
	if err := pool.QueryRow(ctx, "SELECT dispatched_at, attempts FROM event_outbox WHERE id = $1", id).Scan(&dispatchedAt, &attempts); err != nil {
		t.Fatalf("query: %v", err)
	}
	if dispatchedAt != nil {
		t.Error("a failed delivery must not mark the row dispatched")
	}
	if attempts != 1 {
		t.Errorf("expected attempts=1 after one failed delivery, got %d", attempts)
	}
}
