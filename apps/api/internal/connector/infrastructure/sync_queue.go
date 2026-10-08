package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/connector/scheduler"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Advisory-lock keys (transaction-scoped) of the sync queue. They serialize
// the two read-then-write steps that SKIP LOCKED alone can't make exact:
//   - claiming, so per-tenant and per-provider running caps hold across
//     every worker on every replica;
//   - enqueueing due connections, so two replicas' scheduler ticks can't
//     both enqueue a connection whose job one of them just claimed.
//
// Both are held for one short statement pair, never across a sync.
const (
	lockClaim   int64 = 0x4252_5351_0001
	lockEnqueue int64 = 0x4252_5351_0002
)

// QueueConfig bounds the queue.
type QueueConfig struct {
	// Lease is how long a claim is held without renewal (default 2m).
	Lease time.Duration
	// TenantCap is the most jobs one workspace may run at once, across
	// replicas (default 4).
	TenantCap int
	// ProviderCap is the most jobs one provider may run at once (default 16).
	ProviderCap int
	// MaxAttempts per job before it fails (default 5).
	MaxAttempts int
}

func (c QueueConfig) withDefaults() QueueConfig {
	if c.Lease <= 0 {
		c.Lease = 2 * time.Minute
	}
	if c.TenantCap <= 0 {
		c.TenantCap = 4
	}
	if c.ProviderCap <= 0 {
		c.ProviderCap = 16
	}
	if c.MaxAttempts <= 0 {
		c.MaxAttempts = 5
	}
	return c
}

// PGQueue is the durable connector sync queue over sync_jobs (migration
// 092). It implements application.SyncQueue (engine writes),
// application.JobSource (worker claims) and scheduler.Queue (enqueue due,
// reap, sweep, depth).
type PGQueue struct {
	db  *pgxpool.Pool
	cfg QueueConfig
}

var (
	_ application.SyncQueue     = (*PGQueue)(nil)
	_ application.JobSource     = (*PGQueue)(nil)
	_ application.RouteRecorder = (*PGQueue)(nil)
	_ scheduler.Queue           = (*PGQueue)(nil)
)

// NewPGQueue creates the queue.
func NewPGQueue(db *pgxpool.Pool, cfg QueueConfig) *PGQueue {
	return &PGQueue{db: db, cfg: cfg.withDefaults()}
}

// Config returns the effective configuration.
func (q *PGQueue) Config() QueueConfig { return q.cfg }

// ErrConnectionNotFound: no such connection in the workspace.
var ErrConnectionNotFound = errors.New("connector not found")

// ErrConnectionUnusable: the connection is disconnected or disabled.
var ErrConnectionUnusable = errors.New("the connection is disconnected — reconnect it first")

const jobCols = `id::text, connector_id::text, org_id::text, state, items_processed, items_failed, bytes_downloaded,
	api_calls_count, error_message, retry_count, started_at, finished_at, created_at,
	provider, triggered_by, attempts, max_attempts, batches, next_attempt_at, lease_expires_at, COALESCE(worker_id, ''), progress`

func scanJob(row pgx.Row) (*domain.SyncJob, error) {
	j := &domain.SyncJob{}
	var state, trigger string
	var progress []byte
	var next time.Time
	if err := row.Scan(&j.ID, &j.ConnectorID, &j.OrgID, &state, &j.ItemsProcessed, &j.ItemsFailed, &j.BytesDownloaded,
		&j.APICallsCount, &j.ErrorMessage, &j.RetryCount, &j.StartedAt, &j.FinishedAt, &j.CreatedAt,
		&j.Provider, &trigger, &j.Attempts, &j.MaxAttempts, &j.Batches, &next, &j.LeaseExpiresAt, &j.WorkerID, &progress); err != nil {
		return nil, err
	}
	j.State, j.Trigger = domain.SyncJobState(state), domain.SyncTrigger(trigger)
	if !j.State.Terminal() {
		j.NextAttemptAt = &next
	}
	if len(progress) > 2 {
		_ = json.Unmarshal(progress, &j.Kinds)
	}
	j.FillErrorsByKind()
	return j, nil
}

func progressJSON(j *domain.SyncJob) []byte {
	if len(j.Kinds) == 0 {
		return []byte(`{}`)
	}
	b, _ := json.Marshal(j.Kinds)
	return b
}

func priorityOf(t domain.SyncTrigger) int {
	switch t {
	case domain.TriggerManual:
		return 10
	case domain.TriggerWebhook:
		return 5
	}
	return 0
}

// Enqueue adds a job for a connection, or returns its already-waiting job.
// A waiting job that has never run is pulled forward to the requested time
// (a "Sync now" doesn't wait behind a debounce); one deferred after a failed
// or rate-limited attempt keeps its time — Retry-After is honoured.
func (q *PGQueue) Enqueue(ctx context.Context, req application.EnqueueRequest) (*domain.SyncJob, error) {
	if _, err := uuid.Parse(req.OrgID); err != nil {
		return nil, ErrConnectionNotFound
	}
	if _, err := uuid.Parse(req.ConnectorID); err != nil {
		return nil, ErrConnectionNotFound
	}
	if req.Trigger == "" {
		req.Trigger = domain.TriggerManual
	}
	var state string
	err := q.db.QueryRow(ctx, `SELECT state::text FROM connectors WHERE id = $1 AND org_id = $2 AND deleted_at IS NULL`,
		req.ConnectorID, req.OrgID).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrConnectionNotFound
	}
	if err != nil {
		return nil, err
	}
	if state == string(domain.StateDisconnected) || state == string(domain.StateDisabled) {
		return nil, ErrConnectionUnusable
	}
	delay := req.Delay.Seconds()
	job, err := scanJob(q.db.QueryRow(ctx, `
		INSERT INTO sync_jobs (id, connector_id, org_id, state, provider, triggered_by, priority, max_attempts,
		                       next_attempt_at, created_at, updated_at)
		SELECT $1, c.id, c.org_id, 'Queued', c.provider_name, $4, $5, $6, now() + make_interval(secs => $7), now(), now()
		FROM connectors c WHERE c.id = $2 AND c.org_id = $3
		ON CONFLICT (connector_id) WHERE state = 'Queued' DO NOTHING
		RETURNING `+jobCols, uuid.NewString(), req.ConnectorID, req.OrgID, string(req.Trigger), priorityOf(req.Trigger),
		q.cfg.MaxAttempts, delay))
	if err == nil {
		return job, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	// Coalesce into the waiting job.
	job, err = scanJob(q.db.QueryRow(ctx, `
		UPDATE sync_jobs SET
		    next_attempt_at = CASE WHEN attempts = 0 THEN LEAST(next_attempt_at, now() + make_interval(secs => $3)) ELSE next_attempt_at END,
		    priority = GREATEST(priority, $4),
		    triggered_by = CASE WHEN $2 = 'manual' THEN 'manual' ELSE triggered_by END,
		    updated_at = now()
		WHERE connector_id = $1 AND state = 'Queued'
		RETURNING `+jobCols, req.ConnectorID, string(req.Trigger), delay, priorityOf(req.Trigger)))
	if errors.Is(err, pgx.ErrNoRows) {
		// Claimed between the two statements: queue a follow-up.
		return q.Enqueue(ctx, req)
	}
	return job, err
}

// EnqueueDue enqueues every connection whose schedule says it is due,
// round-robin across workspaces, and returns how many were enqueued.
//
// A connection is due when its policy interval has passed since its last
// finished sync — stretched exponentially after consecutive failures
// (interval·2^failures, capped at max(interval, 6h)), so a broken source is
// not re-polled every minute — and it has no job queued or running. A
// (re)connected source ('Connected') is not held back by old failures.
//
// Idempotent and leaderless: the one-queued-per-connection index makes a
// repeat a no-op, and the enqueue lock makes concurrent ticks on several
// replicas see each other's jobs.
func (q *PGQueue) EnqueueDue(ctx context.Context, now time.Time, limit int) (int, error) {
	if limit <= 0 {
		limit = 500
	}
	tx, err := q.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lockEnqueue); err != nil {
		return 0, err
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO sync_jobs (connector_id, org_id, state, provider, triggered_by, priority, max_attempts, next_attempt_at, created_at, updated_at)
		SELECT d.id, d.org_id, 'Queued', d.provider_name, 'schedule', 0, $3,
		       GREATEST(d.due_at, $1::timestamptz - interval '5 minutes'), now(), now()
		FROM (`+dueSQL+`) d
		ORDER BY d.org_turn, d.due_at
		LIMIT $2
		ON CONFLICT (connector_id) WHERE state = 'Queued' DO NOTHING`, now, limit, q.cfg.MaxAttempts)
	if err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return int(tag.RowsAffected()), nil
}

// dueSQL lists due connections ($1 = now) with their due time and their
// turn within their workspace (for round-robin across workspaces).
const dueSQL = `
	SELECT c.id, c.org_id, c.provider_name, s.due_at,
	       row_number() OVER (PARTITION BY c.org_id ORDER BY s.due_at, c.id) AS org_turn
	FROM connectors c
	CROSS JOIN LATERAL (
		SELECT CASE c.sync_policy WHEN 'EveryHour' THEN interval '1 hour'
		                          WHEN 'EveryDay' THEN interval '1 day'
		                          ELSE interval '1 minute' END AS base
	) p
	CROSS JOIN LATERAL (
		SELECT CASE WHEN c.last_sync_at IS NULL THEN $1::timestamptz
		            WHEN c.sync_failures > 0 AND c.state::text <> 'Connected'
		                THEN c.last_sync_at + LEAST(p.base * power(2, LEAST(c.sync_failures, 10)), GREATEST(p.base, interval '6 hours'))
		            ELSE c.last_sync_at + p.base END AS due_at
	) s
	WHERE c.enabled AND c.deleted_at IS NULL
	  AND c.sync_policy IN ('Realtime', 'EveryMinute', 'EveryHour', 'EveryDay')
	  AND c.state::text NOT IN ('Disconnected', 'Disabled', 'Expired')
	  AND s.due_at - interval '20 seconds' <= $1::timestamptz
	  AND NOT EXISTS (SELECT 1 FROM sync_jobs j WHERE j.connector_id = c.id AND j.state IN ('Queued', 'Running'))`

// DueForSync lists the connections EnqueueDue would enqueue at now.
func (q *PGQueue) DueForSync(ctx context.Context, now time.Time) ([]scheduler.DueConnector, error) {
	rows, err := q.db.Query(ctx, `SELECT d.id::text, d.org_id::text FROM (`+dueSQL+`) d ORDER BY d.org_turn, d.due_at`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []scheduler.DueConnector
	for rows.Next() {
		var d scheduler.DueConnector
		if err := rows.Scan(&d.ID, &d.OrgID); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// claimSQL picks the next job to run fairly: due queued jobs of workspaces
// and providers under their running caps, on connections not already
// running, ordered by "how many jobs this workspace would then be running"
// (its running count + the job's rank within the workspace) — round-robin
// across workspaces, so one with 500 connections can't starve one with a
// single connection — then priority (manual > webhook > schedule) and due
// time.
const claimSQL = `
	WITH running AS (
		SELECT org_id, provider FROM sync_jobs WHERE state = 'Running'
	), org_load AS (
		SELECT org_id, count(*) AS n FROM running GROUP BY org_id
	), provider_load AS (
		SELECT provider, count(*) AS n FROM running GROUP BY provider
	), candidates AS (
		SELECT j.id, j.priority, j.next_attempt_at, COALESCE(o.n, 0) AS org_running,
		       row_number() OVER (PARTITION BY j.org_id ORDER BY j.priority DESC, j.next_attempt_at, j.created_at) AS org_rank
		FROM sync_jobs j
		LEFT JOIN org_load o ON o.org_id = j.org_id
		LEFT JOIN provider_load p ON p.provider = j.provider
		WHERE j.state = 'Queued' AND j.next_attempt_at <= now()
		  AND COALESCE(o.n, 0) < $1
		  AND COALESCE(p.n, 0) < $2
		  AND NOT EXISTS (SELECT 1 FROM sync_jobs r WHERE r.connector_id = j.connector_id AND r.state = 'Running')
	)
	SELECT id FROM candidates
	ORDER BY org_running + org_rank, priority DESC, next_attempt_at
	LIMIT 1`

// Claim takes the next job for workerID under a lease, or (nil, nil) when
// nothing is runnable. Claims are serialized by a transaction-scoped lock
// (milliseconds) so the caps are exact across replicas; the row itself is
// taken with FOR UPDATE SKIP LOCKED and the one-running-per-connection
// index is the last line of defence.
func (q *PGQueue) Claim(ctx context.Context, workerID string) (*domain.SyncJob, error) {
	tx, err := q.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lockClaim); err != nil {
		return nil, err
	}
	var id string
	if err := tx.QueryRow(ctx, claimSQL, q.cfg.TenantCap, q.cfg.ProviderCap).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	job, err := q.takeLocked(ctx, tx, id, workerID)
	if err != nil || job == nil {
		return nil, err
	}
	return job, tx.Commit(ctx)
}

// ClaimByID claims one specific queued job (tests, inline runs). (nil, nil)
// when it is not claimable now.
func (q *PGQueue) ClaimByID(ctx context.Context, jobID, workerID string) (*domain.SyncJob, error) {
	tx, err := q.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, lockClaim); err != nil {
		return nil, err
	}
	job, err := q.takeLocked(ctx, tx, jobID, workerID)
	if err != nil || job == nil {
		return nil, err
	}
	return job, tx.Commit(ctx)
}

func (q *PGQueue) takeLocked(ctx context.Context, tx pgx.Tx, id, workerID string) (*domain.SyncJob, error) {
	job, err := scanJob(tx.QueryRow(ctx, `
		UPDATE sync_jobs j SET state = 'Running', worker_id = $2, attempts = j.attempts + 1,
		       lease_expires_at = now() + make_interval(secs => $3),
		       started_at = COALESCE(j.started_at, now()), updated_at = now()
		WHERE j.id = (SELECT id FROM sync_jobs WHERE id = $1 AND state = 'Queued' AND next_attempt_at <= now()
		              FOR UPDATE SKIP LOCKED)
		RETURNING `+jobColsJ, id, workerID, q.cfg.Lease.Seconds()))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return nil, nil // its connection is already running a job
	}
	if err != nil {
		return nil, err
	}
	// next_attempt_at was the due time; RETURNING shows it unchanged, which
	// is what schedule-lag needs.
	return job, nil
}

const jobColsJ = `j.id::text, j.connector_id::text, j.org_id::text, j.state, j.items_processed, j.items_failed, j.bytes_downloaded,
	j.api_calls_count, j.error_message, j.retry_count, j.started_at, j.finished_at, j.created_at,
	j.provider, j.triggered_by, j.attempts, j.max_attempts, j.batches, j.next_attempt_at, j.lease_expires_at, COALESCE(j.worker_id, ''), j.progress`

// RenewLease extends a running job's lease; ErrLeaseLost when it is no
// longer this worker's.
func (q *PGQueue) RenewLease(ctx context.Context, job *domain.SyncJob) error {
	tag, err := q.db.Exec(ctx, `UPDATE sync_jobs SET lease_expires_at = now() + make_interval(secs => $3), updated_at = now()
		WHERE id = $1 AND worker_id = $2 AND state = 'Running'`, job.ID, job.WorkerID, q.cfg.Lease.Seconds())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return application.ErrLeaseLost
	}
	return nil
}

// SaveProgress checkpoints a running job (lease-guarded).
func (q *PGQueue) SaveProgress(ctx context.Context, job *domain.SyncJob) error {
	tag, err := q.db.Exec(ctx, `UPDATE sync_jobs SET items_processed = $3, items_failed = $4, bytes_downloaded = $5,
		    api_calls_count = $6, retry_count = $7, batches = $8, progress = $9, provider = COALESCE(NULLIF($10, ''), provider),
		    started_at = COALESCE(started_at, $11), updated_at = now()
		WHERE id = $1 AND worker_id = $2 AND state = 'Running'`,
		job.ID, job.WorkerID, job.ItemsProcessed, job.ItemsFailed, job.BytesDownloaded, job.APICallsCount, job.RetryCount,
		job.Batches, progressJSON(job), job.Provider, job.StartedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return application.ErrLeaseLost
	}
	return nil
}

// Requeue puts a running job back in the queue to run at `at` (backfill
// continuation, durable retry, Retry-After). A follow-up job queued for the
// same connection while this one ran is merged into it (cancelled): the
// resumed job syncs everything from the saved cursors anyway.
func (q *PGQueue) Requeue(ctx context.Context, job *domain.SyncJob, at time.Time, progressed bool) error {
	return q.backToQueue(ctx, job, `
		UPDATE sync_jobs SET state = 'Queued', worker_id = NULL, lease_expires_at = NULL,
		    next_attempt_at = $3, attempts = CASE WHEN $4 THEN 0 ELSE attempts END,
		    items_processed = $5, items_failed = $6, api_calls_count = $7, retry_count = $8, batches = $9,
		    progress = $10, error_message = $11, updated_at = now()
		WHERE id = $1 AND worker_id = $2 AND state = 'Running'`,
		job.ID, job.WorkerID, at, progressed, job.ItemsProcessed, job.ItemsFailed, job.APICallsCount, job.RetryCount,
		job.Batches, progressJSON(job), job.ErrorMessage)
}

// Release gives a running job back without counting the attempt (graceful
// shutdown): it runs again at once on another worker, from its checkpoint.
func (q *PGQueue) Release(ctx context.Context, job *domain.SyncJob) error {
	return q.backToQueue(ctx, job, `
		UPDATE sync_jobs SET state = 'Queued', worker_id = NULL, lease_expires_at = NULL, next_attempt_at = now(),
		    attempts = GREATEST(attempts - 1, 0), updated_at = now()
		WHERE id = $1 AND worker_id = $2 AND state = 'Running'`, job.ID, job.WorkerID)
}

func (q *PGQueue) backToQueue(ctx context.Context, job *domain.SyncJob, update string, args ...any) error {
	tx, err := q.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var mine bool
	if err := tx.QueryRow(ctx, `SELECT TRUE FROM sync_jobs WHERE id = $1 AND worker_id = $2 AND state = 'Running' FOR UPDATE`,
		job.ID, job.WorkerID).Scan(&mine); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return application.ErrLeaseLost
		}
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE sync_jobs SET state = 'Cancelled', finished_at = now(), updated_at = now(),
		    error_message = 'Merged into the running sync of this connection'
		WHERE connector_id = $1 AND state = 'Queued' AND id <> $2`, job.ConnectorID, job.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, update, args...); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Finish records a job's final state and the connection's schedule: its
// last sync time, and its consecutive-failure count (reset on success, +1 on
// failure) that stretches the next interval.
func (q *PGQueue) Finish(ctx context.Context, job *domain.SyncJob) error {
	tx, err := q.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	tag, err := tx.Exec(ctx, `UPDATE sync_jobs SET state = $3, items_processed = $4, items_failed = $5, bytes_downloaded = $6,
		    api_calls_count = $7, retry_count = $8, batches = $9, progress = $10, error_message = $11,
		    finished_at = COALESCE($12, now()), worker_id = NULL, lease_expires_at = NULL, updated_at = now()
		WHERE id = $1 AND worker_id = $2 AND state = 'Running'`,
		job.ID, job.WorkerID, string(job.State), job.ItemsProcessed, job.ItemsFailed, job.BytesDownloaded, job.APICallsCount,
		job.RetryCount, job.Batches, progressJSON(job), job.ErrorMessage, job.FinishedAt)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return application.ErrLeaseLost
	}
	if _, err := tx.Exec(ctx, `UPDATE connectors SET last_sync_at = now(),
		    sync_failures = CASE WHEN $2 = 'Failed' THEN sync_failures + 1 ELSE 0 END
		WHERE id = $1`, job.ConnectorID, string(job.State)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Reap returns running jobs whose lease lapsed (their worker died or hung)
// to the queue — they resume from their saved progress and cursors — or
// fails them once their attempts are used up. Returns how many it reaped.
func (q *PGQueue) Reap(ctx context.Context, limit int) (int, error) {
	if limit <= 0 {
		limit = 100
	}
	tx, err := q.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	rows, err := tx.Query(ctx, `SELECT id::text, connector_id::text, attempts >= max_attempts FROM sync_jobs
		WHERE state = 'Running' AND lease_expires_at < now()
		ORDER BY lease_expires_at LIMIT $1 FOR UPDATE SKIP LOCKED`, limit)
	if err != nil {
		return 0, err
	}
	type expired struct {
		id, connector string
		exhausted     bool
	}
	var list []expired
	for rows.Next() {
		var e expired
		if err := rows.Scan(&e.id, &e.connector, &e.exhausted); err != nil {
			rows.Close()
			return 0, err
		}
		list = append(list, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, e := range list {
		if e.exhausted {
			if _, err := tx.Exec(ctx, `UPDATE sync_jobs SET state = 'Failed', worker_id = NULL, lease_expires_at = NULL,
				    finished_at = now(), updated_at = now(),
				    error_message = 'The sync was interrupted ' || attempts || ' time(s) (worker stopped or timed out); giving up.'
				WHERE id = $1`, e.id); err != nil {
				return 0, err
			}
			if _, err := tx.Exec(ctx, `UPDATE connectors SET last_sync_at = now(), sync_failures = sync_failures + 1,
				    state = 'Error', updated_at = now() WHERE id = $1`, e.connector); err != nil {
				return 0, err
			}
			continue
		}
		if _, err := tx.Exec(ctx, `UPDATE sync_jobs SET state = 'Cancelled', finished_at = now(), updated_at = now(),
			    error_message = 'Merged into an interrupted sync that resumed'
			WHERE connector_id = $1 AND state = 'Queued'`, e.connector); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(ctx, `UPDATE sync_jobs SET state = 'Queued', worker_id = NULL, lease_expires_at = NULL,
			    next_attempt_at = now(), updated_at = now(),
			    error_message = COALESCE(error_message, 'Interrupted (worker stopped); resuming from the saved checkpoint.')
			WHERE id = $1`, e.id); err != nil {
			return 0, err
		}
	}
	return len(list), tx.Commit(ctx)
}

// Depth counts jobs by queue state: due, deferred (queued for later) and
// running.
func (q *PGQueue) Depth(ctx context.Context) (due, deferred, running int, err error) {
	err = q.db.QueryRow(ctx, `SELECT
		    count(*) FILTER (WHERE state = 'Queued' AND next_attempt_at <= now()),
		    count(*) FILTER (WHERE state = 'Queued' AND next_attempt_at > now()),
		    count(*) FILTER (WHERE state = 'Running')
		FROM sync_jobs WHERE state IN ('Queued', 'Running')`).Scan(&due, &deferred, &running)
	return
}

// Sweep deletes sync log lines older than logAge and finished jobs older
// than jobAge — always keeping each connection's latest job — in bounded
// batches. Returns (logs, jobs) deleted.
func (q *PGQueue) Sweep(ctx context.Context, logAge, jobAge time.Duration) (int64, int64, error) {
	var logs, jobs int64
	if logAge > 0 {
		for {
			tag, err := q.db.Exec(ctx, `DELETE FROM sync_logs WHERE id IN (
				SELECT id FROM sync_logs WHERE created_at < now() - make_interval(secs => $1) LIMIT 5000)`, logAge.Seconds())
			if err != nil {
				return logs, jobs, err
			}
			logs += tag.RowsAffected()
			if tag.RowsAffected() < 5000 || ctx.Err() != nil {
				break
			}
		}
	}
	if jobAge > 0 {
		for {
			tag, err := q.db.Exec(ctx, `DELETE FROM sync_jobs WHERE id IN (
				SELECT j.id FROM sync_jobs j
				WHERE j.finished_at < now() - make_interval(secs => $1)
				  AND j.state IN ('Completed', 'PartiallyFailed', 'Failed', 'Cancelled', 'TimedOut')
				  AND j.id <> (SELECT l.id FROM sync_jobs l WHERE l.connector_id = j.connector_id ORDER BY l.created_at DESC LIMIT 1)
				LIMIT 1000)`, jobAge.Seconds())
			if err != nil {
				return logs, jobs, err
			}
			jobs += tag.RowsAffected()
			if tag.RowsAffected() < 1000 || ctx.Err() != nil {
				break
			}
		}
	}
	return logs, jobs, nil
}

// SaveRoutes records webhook routing keys for a connection.
func (q *PGQueue) SaveRoutes(ctx context.Context, provider, orgID, connectorID string, keys []string) error {
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" || len(k) > 300 {
			continue
		}
		if _, err := q.db.Exec(ctx, `INSERT INTO connector_webhook_routes (provider, route_key, connector_id, org_id)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (provider, route_key, connector_id) DO UPDATE SET updated_at = now()`,
			provider, k, connectorID, orgID); err != nil {
			return err
		}
	}
	return nil
}

// Route is a connection a webhook event maps to.
type Route struct {
	ConnectorID, OrgID string
}

// Routes finds the live connections a provider's webhook routing keys map to
// — from routes the engine recorded and from each connection's own settings
// (GitHub repository, Slack team id).
func (q *PGQueue) Routes(ctx context.Context, provider string, keys []string) ([]Route, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	lowered := make([]string, len(keys))
	for i, k := range keys {
		lowered[i] = strings.ToLower(k)
	}
	rows, err := q.db.Query(ctx, `
		SELECT DISTINCT c.id::text, c.org_id::text FROM connectors c
		WHERE c.deleted_at IS NULL AND c.enabled AND c.state::text NOT IN ('Disconnected', 'Disabled')
		  AND (
		    EXISTS (SELECT 1 FROM connector_webhook_routes r
		            WHERE r.connector_id = c.id AND r.provider = $1 AND lower(r.route_key) = ANY($2))
		    OR EXISTS (SELECT 1 FROM connector_configurations cc WHERE cc.connector_id = c.id AND (
		         ($1 = 'github' AND (c.provider_name = 'github' OR c.provider_name LIKE 'github-%')
		              AND 'repo:' || lower(cc.config->>'repository') = ANY($2))
		      OR ($1 = 'slack' AND c.provider_name = 'slack' AND 'team:' || lower(cc.config->>'team_id') = ANY($2))))
		  )`, provider, lowered)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Route
	for rows.Next() {
		var r Route
		if err := rows.Scan(&r.ConnectorID, &r.OrgID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetJob loads one job.
func (q *PGQueue) GetJob(ctx context.Context, id string) (*domain.SyncJob, error) {
	j, err := scanJob(q.db.QueryRow(ctx, `SELECT `+jobCols+` FROM sync_jobs WHERE id = $1`, id))
	if err != nil {
		return nil, fmt.Errorf("sync job %s: %w", id, err)
	}
	return j, nil
}
