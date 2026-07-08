package events

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// outboxLockKey is the advisory-lock key that elects the single dispatcher
// across replicas. Arbitrary but stable.
const outboxLockKey int64 = 0x42_5241_494e // "BRAIN"

// EventSink is the delivery target for outbox rows — satisfied by
// AsynchronousEventBus.DeliverSync.
type EventSink interface {
	DeliverSync(ctx context.Context, event *CloudEvent) error
}

// OutboxWriter persists events into the outbox. Callers pass their own
// transaction so the event and the state change commit atomically.
type OutboxWriter struct{}

func NewOutboxWriter() *OutboxWriter { return &OutboxWriter{} }

// WriteTx inserts an event into the outbox within the caller's transaction.
// If the surrounding transaction rolls back, the event is never published —
// this is the whole point of the pattern.
func (w *OutboxWriter) WriteTx(ctx context.Context, tx pgx.Tx, event *CloudEvent) error {
	if event.ID == "" {
		event.ID = uuid.NewString()
	}
	payload, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("outbox: marshal event: %w", err)
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO event_outbox (id, org_id, event_type, payload)
		VALUES ($1, $2, $3, $4)`,
		uuid.MustParse(event.ID), event.OrgID, string(event.Type), payload)
	if err != nil {
		return fmt.Errorf("outbox: insert: %w", err)
	}
	return nil
}

// OutboxDispatcher drains the outbox to the event sink. Exactly one instance
// across all replicas is active at a time, elected by a Postgres advisory
// lock held on a dedicated connection; standbys idle until the leader's
// session ends (crash or shutdown releases the lock automatically).
type OutboxDispatcher struct {
	pool        *pgxpool.Pool
	sink        EventSink
	log         *slog.Logger
	batchSize   int
	interval    time.Duration
	maxAttempts int
}

func NewOutboxDispatcher(pool *pgxpool.Pool, sink EventSink, log *slog.Logger) *OutboxDispatcher {
	if log == nil {
		log = slog.Default()
	}
	return &OutboxDispatcher{
		pool:        pool,
		sink:        sink,
		log:         log,
		batchSize:   100,
		interval:    time.Second,
		maxAttempts: 10,
	}
}

// Run blocks until ctx is cancelled. It continuously tries to become the
// leader; while leader, it polls and dispatches.
func (d *OutboxDispatcher) Run(ctx context.Context) {
	ticker := time.NewTicker(d.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			d.tick(ctx)
		}
	}
}

// RunOnceForTest performs a single dispatch tick. Test-only.
func (d *OutboxDispatcher) RunOnceForTest(ctx context.Context) {
	d.tick(ctx)
}

// tick acquires the leader connection (holding the advisory lock only for the
// duration of the batch), then dispatches one batch. Holding the lock per
// batch — rather than for the process lifetime — keeps leadership fluid and
// avoids a wedged leader starving the queue.
func (d *OutboxDispatcher) tick(ctx context.Context) {
	conn, err := d.pool.Acquire(ctx)
	if err != nil {
		return
	}
	defer conn.Release()

	var locked bool
	if err := conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", outboxLockKey).Scan(&locked); err != nil || !locked {
		return // another replica is the leader this tick
	}
	defer conn.Exec(ctx, "SELECT pg_advisory_unlock($1)", outboxLockKey)

	d.dispatchBatch(ctx, conn.Conn())
}

func (d *OutboxDispatcher) dispatchBatch(ctx context.Context, conn *pgx.Conn) {
	rows, err := conn.Query(ctx, `
		SELECT id, payload, attempts
		FROM event_outbox
		WHERE dispatched_at IS NULL AND attempts < $1
		ORDER BY created_at
		LIMIT $2`, d.maxAttempts, d.batchSize)
	if err != nil {
		d.log.Error("outbox: poll failed", "error", err)
		return
	}

	type pending struct {
		id       uuid.UUID
		event    *CloudEvent
		attempts int
	}
	var batch []pending
	for rows.Next() {
		var id uuid.UUID
		var raw []byte
		var attempts int
		if err := rows.Scan(&id, &raw, &attempts); err != nil {
			continue
		}
		var ev CloudEvent
		if err := json.Unmarshal(raw, &ev); err != nil {
			// Poison row: mark dispatched with the parse error so it stops
			// blocking the queue.
			_, _ = conn.Exec(ctx, `UPDATE event_outbox SET dispatched_at = NOW(), last_error = $2 WHERE id = $1`, id, "unmarshal: "+err.Error())
			continue
		}
		batch = append(batch, pending{id: id, event: &ev, attempts: attempts})
	}
	rows.Close()

	for _, p := range batch {
		if err := d.sink.DeliverSync(ctx, p.event); err != nil {
			_, _ = conn.Exec(ctx, `UPDATE event_outbox SET attempts = attempts + 1, last_error = $2 WHERE id = $1`, p.id, err.Error())
			// Terminal: once the retry budget is exhausted, move the event to
			// the DLQ exactly once (not on every attempt) so it stops blocking
			// and is visible for manual inspection/replay.
			if p.attempts+1 >= d.maxAttempts {
				d.forwardToDLQ(ctx, conn, p.event, err)
			}
			continue
		}
		_, _ = conn.Exec(ctx, `UPDATE event_outbox SET dispatched_at = NOW() WHERE id = $1`, p.id)
	}
}

// forwardToDLQ records a permanently-failed outbox event in the DLQ. It is
// idempotent on (event_id) so a race between replicas cannot double-insert.
func (d *OutboxDispatcher) forwardToDLQ(ctx context.Context, conn *pgx.Conn, event *CloudEvent, cause error) {
	payload, _ := json.Marshal(event.Data)
	_, err := conn.Exec(ctx, `
		INSERT INTO event_dlq (org_id, event_id, event_type, payload, error_message)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (event_id) DO NOTHING`,
		event.OrgID, uuid.MustParse(event.ID), event.Type, payload, cause.Error())
	if err != nil {
		d.log.Error("outbox: failed to write DLQ", "event_id", event.ID, "error", err)
	}
}
