package integration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	connApp "company-brain/api/internal/connector/application"
	connDomain "company-brain/api/internal/connector/domain"
	connInfra "company-brain/api/internal/connector/infrastructure"
	connWebhooks "company-brain/api/internal/connector/webhooks"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Durable sync queue (M5/M9): claiming, leases, fairness, backfill, error
// classes, partial failure and retention, against real Postgres.

func quietLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// queueOrg creates a workspace removed (with its connections and jobs) at
// cleanup.
func queueOrg(t *testing.T, pool *pgxpool.Pool, name string) uuid.UUID {
	t.Helper()
	org := uuid.New()
	mustExec(t, context.Background(), pool, `INSERT INTO organizations (id, name) VALUES ($1, $2)`, org, name)
	t.Cleanup(func() {
		_, _ = pool.Exec(orgScope(org), `DELETE FROM documents WHERE org_id = $1`, org)
		_, _ = pool.Exec(context.Background(), `DELETE FROM connectors WHERE org_id = $1`, org)
		_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, org)
	})
	return org
}

// queueConn creates a native connection with a credential. connectors is a
// pre-tenant lookup (exempt from RLS) but connector_credentials is tenant-scoped,
// so the credential row is written under the org's scope.
func queueConn(t *testing.T, pool *pgxpool.Pool, org uuid.UUID, provider, policy string) string {
	t.Helper()
	id := uuid.New()
	mustExec(t, orgScope(org), pool, `INSERT INTO connectors (id, org_id, name, provider_name, state, sync_policy, enabled)
		VALUES ($1, $2, $3, $4, 'Connected', $5, TRUE)`, id, org, provider+"-"+id.String()[:6], provider, policy)
	mustExec(t, orgScope(org), pool, `INSERT INTO connector_credentials (connector_id, org_id, auth_type, encrypted_payload)
		VALUES ($1, $2, 'token', '{"token":"t"}')`, id, org)
	return id.String()
}

// isolateQueue cancels queued jobs left by other tests in this (throwaway)
// database, so claim-order assertions see only this test's jobs.
func isolateQueue(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	mustExec(t, context.Background(), pool, `UPDATE sync_jobs SET state = 'Cancelled', finished_at = now() WHERE state IN ('Queued', 'Running')`)
}

func enqueue(t *testing.T, q *connInfra.PGQueue, org uuid.UUID, conn string, trigger connDomain.SyncTrigger) *connDomain.SyncJob {
	t.Helper()
	j, err := q.Enqueue(context.Background(), connApp.EnqueueRequest{OrgID: org.String(), ConnectorID: conn, Trigger: trigger})
	if err != nil {
		t.Fatal(err)
	}
	return j
}

// Concurrent claimers (16 workers racing, as on several replicas) never take
// the same job, and never run two jobs of one connection.
func TestSyncQueue_ConcurrentClaimersNeverShareAJob(t *testing.T) {
	pool := testPool(t)
	isolateQueue(t, pool)
	q := connInfra.NewPGQueue(pool, connInfra.QueueConfig{TenantCap: 1000, ProviderCap: 1000})
	want := map[string]bool{}
	for o := 0; o < 3; o++ {
		org := queueOrg(t, pool, fmt.Sprintf("Claim Org %d", o))
		for i := 0; i < 20; i++ {
			c := queueConn(t, pool, org, "claimsrc", "ManualOnly")
			want[enqueue(t, q, org, c, connDomain.TriggerSchedule).ID] = true
		}
	}

	var mu sync.Mutex
	claimed := map[string]int{}
	byConn := map[string]int{}
	var wg sync.WaitGroup
	for w := 0; w < 16; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for {
				j, err := q.Claim(context.Background(), fmt.Sprintf("w%d", w))
				if err != nil {
					t.Error(err)
					return
				}
				if j == nil {
					return
				}
				mu.Lock()
				claimed[j.ID]++
				byConn[j.ConnectorID]++
				mu.Unlock()
			}
		}(w)
	}
	wg.Wait()
	for id, n := range claimed {
		if n != 1 {
			t.Fatalf("job %s claimed %d times", id, n)
		}
	}
	for c, n := range byConn {
		if n != 1 {
			t.Fatalf("connection %s ran %d jobs at once", c, n)
		}
	}
	for id := range want {
		if claimed[id] != 1 {
			t.Fatalf("job %s never claimed (claimed %d of %d)", id, len(claimed), len(want))
		}
	}
	var running int
	_ = pool.QueryRow(context.Background(), `SELECT count(*) FROM sync_jobs WHERE state = 'Running' AND provider = 'claimsrc'`).Scan(&running)
	if running != len(want) {
		t.Fatalf("running %d, want %d", running, len(want))
	}
}

// A workspace with 50 connections can't starve one with a single
// connection: with 2 workers, the small workspace's job runs among the
// first claims, not after the large one's backlog. The per-tenant cap holds.
func TestSyncQueue_TenantFairness(t *testing.T) {
	pool := testPool(t)
	isolateQueue(t, pool)
	q := connInfra.NewPGQueue(pool, connInfra.QueueConfig{TenantCap: 2, ProviderCap: 1000})
	big := queueOrg(t, pool, "Big Org")
	small := queueOrg(t, pool, "Small Org")
	for i := 0; i < 50; i++ {
		enqueue(t, q, big, queueConn(t, pool, big, "fairsrc", "ManualOnly"), connDomain.TriggerSchedule)
	}
	time.Sleep(10 * time.Millisecond) // the small workspace's job is the newest
	smallJob := enqueue(t, q, small, queueConn(t, pool, small, "fairsrc", "ManualOnly"), connDomain.TriggerSchedule)

	ctx := context.Background()
	// Two workers: claim up to two, finish the oldest, claim again.
	var running []*connDomain.SyncJob
	smallAt := -1
	for n := 1; n <= 51 && smallAt < 0; n++ {
		if len(running) == 2 {
			finishJob(t, q, running[0])
			running = running[1:]
		}
		j, err := q.Claim(ctx, "w")
		if err != nil || j == nil {
			t.Fatalf("claim %d: %v %v", n, j, err)
		}
		if j.ID == smallJob.ID {
			smallAt = n
		}
		running = append(running, j)
	}
	if smallAt < 0 || smallAt > 2 {
		t.Fatalf("the single-connection workspace's job was claimed %dth — starved behind the large workspace", smallAt)
	}

	// Per-tenant cap: the big workspace never runs more than 2 at once.
	for _, j := range running {
		finishJob(t, q, j)
	}
	a, _ := q.Claim(ctx, "w")
	b, _ := q.Claim(ctx, "w")
	c, err := q.Claim(ctx, "w")
	if a == nil || b == nil || c != nil || err != nil {
		t.Fatalf("tenant cap 2: third claim %v (err %v)", c, err)
	}
}

func finishJob(t *testing.T, q *connInfra.PGQueue, j *connDomain.SyncJob) {
	t.Helper()
	j.State = connDomain.SyncJobCompleted
	if err := q.Finish(context.Background(), j); err != nil {
		t.Fatal(err)
	}
}

// pagedSource reports `pages` pages of `per` documents, one page per call,
// with HasMore until the last; its checkpoint is the page number. It can
// block on a page (to simulate a worker dying mid-batch) and records the
// checkpoint each call started from.
type pagedSource struct {
	connDomain.ConnectorProvider
	name       string
	pages, per int
	mu         sync.Mutex
	startedAt  []string
	blockOn    int // page number (1-based) that blocks until ctx ends; 0 = never
}

func (p *pagedSource) Manifest() connDomain.ConnectorManifest {
	return connDomain.ConnectorManifest{ProviderName: p.name, Implemented: true}
}
func (p *pagedSource) Capabilities() connDomain.ConnectorCapabilities {
	return connDomain.ConnectorCapabilities{IngestKinds: []string{"documents"}}
}
func (p *pagedSource) Initialize(context.Context, *connDomain.ConnectorConfiguration) error {
	return nil
}
func (p *pagedSource) Authenticate(context.Context, *connDomain.ConnectorCredential) error {
	return nil
}
func (p *pagedSource) SyncDocuments(ctx context.Context, cp *connDomain.SyncCheckpoint) (*connDomain.SyncResult, error) {
	p.mu.Lock()
	p.startedAt = append(p.startedAt, cp.CheckpointValue)
	p.mu.Unlock()
	done, _ := strconv.Atoi(cp.CheckpointValue)
	page := done + 1
	if page == p.blockOn {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	res := &connDomain.SyncResult{ObjectType: "documents", NewCheckpoint: strconv.Itoa(page), HasMore: page < p.pages}
	for i := 0; i < p.per; i++ {
		id := fmt.Sprintf("%s-%d-%d", p.name, page, i)
		res.Documents = append(res.Documents, &connDomain.CanonicalDocument{ExternalID: id, Title: id, Content: "body " + id})
	}
	res.ItemsTotal = len(res.Documents)
	return res, nil
}

type queueSink struct {
	mu  sync.Mutex
	ids map[string]int
}

func (s *queueSink) IngestItem(_ context.Context, _ string, it connDomain.SourceItem) (connDomain.ItemOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ids == nil {
		s.ids = map[string]int{}
	}
	s.ids[it.ExternalID]++
	return connDomain.ItemCreated, nil
}
func (s *queueSink) ReconcileListing(context.Context, string, string, string, []string) (int, error) {
	return 0, nil
}

func queueEngine(t *testing.T, pool *pgxpool.Pool, q *connInfra.PGQueue, providers ...connDomain.ConnectorProvider) (*connApp.SyncEngine, *queueSink) {
	t.Helper()
	reg := connApp.NewConnectorRegistry()
	for _, p := range providers {
		p := p
		reg.RegisterFactory(func() connDomain.ConnectorProvider { return p })
	}
	e := connApp.NewSyncEngine(reg, connInfra.NewPostgresConnectorRepository(pool), connApp.NewEventBus(), quietLog())
	e.SetQueue(q)
	e.SetInlineSleep(func(context.Context, time.Duration) error { return nil })
	sink := &queueSink{}
	e.SetContentSink(sink)
	return e, sink
}

// Backfill: a job keeps going while the provider reports more — re-queued
// between batches (so other work interleaves), a checkpoint after each —
// until the source is drained: a 10,000-item source in 20 batches.
func TestSyncQueue_BackfillDrainsHasMore(t *testing.T) {
	pool := testPool(t)
	isolateQueue(t, pool)
	q := connInfra.NewPGQueue(pool, connInfra.QueueConfig{})
	src := &pagedSource{name: "backfillsrc", pages: 20, per: 500}
	engine, sink := queueEngine(t, pool, q, src)
	org := queueOrg(t, pool, "Backfill Org")
	conn := queueConn(t, pool, org, "backfillsrc", "ManualOnly")

	job, err := engine.TriggerSync(context.Background(), org.String(), conn)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	continued := 0
	for i := 0; i < 50; i++ {
		claimed, err := q.ClaimByID(ctx, job.ID, "w")
		if err != nil || claimed == nil {
			t.Fatalf("claim batch %d: %v %v", i, claimed, err)
		}
		out := engine.Execute(ctx, claimed)
		if out == connApp.OutcomeFinished {
			break
		}
		if out != connApp.OutcomeContinue {
			t.Fatalf("batch %d outcome %s", i, out)
		}
		between, _ := q.GetJob(ctx, job.ID)
		if between.State != connDomain.SyncJobQueued || between.Attempts != 0 {
			t.Fatalf("between batches the job waits in the queue with attempts reset: %+v", between)
		}
		continued++
	}
	final, _ := q.GetJob(ctx, job.ID)
	if final.State != connDomain.SyncJobCompleted || final.Batches != 20 || final.ItemsProcessed != 10000 || continued != 19 {
		t.Fatalf("final %+v (continued %d)", final, continued)
	}
	if len(sink.ids) != 10000 {
		t.Fatalf("ingested %d distinct items", len(sink.ids))
	}
	for id, n := range sink.ids {
		if n != 1 {
			t.Fatalf("%s ingested %d times", id, n)
		}
	}
	var cp string
	_ = pool.QueryRow(ctx, `SELECT checkpoint_value FROM sync_checkpoints WHERE connector_id = $1 AND object_type = 'documents'`, conn).Scan(&cp)
	if cp != "20" {
		t.Fatalf("checkpoint %q", cp)
	}
}

// A worker that dies mid-job stops renewing its lease; the reaper re-queues
// the job and the next worker resumes from the last saved checkpoint — not
// from the start. The dead worker's late writes are refused.
func TestSyncQueue_LeaseExpiryResumesFromCheckpoint(t *testing.T) {
	pool := testPool(t)
	isolateQueue(t, pool)
	q := connInfra.NewPGQueue(pool, connInfra.QueueConfig{Lease: time.Minute})
	src := &pagedSource{name: "leasesrc", pages: 4, per: 3, blockOn: 3}
	engine, sink := queueEngine(t, pool, q, src)
	org := queueOrg(t, pool, "Lease Org")
	conn := queueConn(t, pool, org, "leasesrc", "ManualOnly")
	ctx := context.Background()
	job, err := engine.TriggerSync(ctx, org.String(), conn)
	if err != nil {
		t.Fatal(err)
	}

	// Worker A: batches 1 and 2 complete, batch 3 hangs; then A "dies".
	for i := 0; i < 2; i++ {
		a := mustClaim(t, q, job.ID, "worker-a")
		if out := engine.Execute(ctx, a); out != connApp.OutcomeContinue {
			t.Fatalf("batch %d: %s", i+1, out)
		}
	}
	a := mustClaim(t, q, job.ID, "worker-a")
	dying, die := context.WithCancel(ctx)
	done := make(chan connApp.BatchOutcome)
	go func() { done <- engine.Execute(dying, a) }()
	// Wait for worker A to actually hang *inside* its third provider call
	// before killing it. A fixed sleep races the connection setup under a
	// slower role: cancelling before the batch reaches the source turns a
	// mid-batch death into a no-op batch, which is not the scenario here.
	hangDeadline := time.Now().Add(5 * time.Second)
	for {
		src.mu.Lock()
		started := len(src.startedAt)
		src.mu.Unlock()
		if started >= 3 {
			break
		}
		if time.Now().After(hangDeadline) {
			die()
			<-done
			t.Fatalf("worker A never reached its third batch (started %d calls)", started)
		}
		time.Sleep(5 * time.Millisecond)
	}
	die()
	if out := <-done; out != connApp.OutcomeInterrupted {
		t.Fatalf("a killed batch writes nothing final, got %s", out)
	}
	// Its lease lapses; the reaper puts the job back.
	mustExec(t, context.Background(), pool, `UPDATE sync_jobs SET lease_expires_at = now() - interval '1 second' WHERE id = $1`, job.ID)
	if n, err := q.Reap(ctx, 10); err != nil || n != 1 {
		t.Fatalf("reaped %d: %v", n, err)
	}
	if err := q.SaveProgress(ctx, a); err != connApp.ErrLeaseLost {
		t.Fatalf("the dead worker's late write must be refused, got %v", err)
	}

	// Worker B resumes from checkpoint "2" and finishes.
	src.blockOn = 0
	final := drainJob(t, q, engine, job.ID)
	if final.State != connDomain.SyncJobCompleted || final.ItemsProcessed != 12 {
		t.Fatalf("final %+v", final)
	}
	src.mu.Lock()
	starts := strings.Join(src.startedAt, ",")
	src.mu.Unlock()
	if starts != ",1,2,2,3" {
		t.Fatalf("calls started from checkpoints %q; want the resumed run to continue from 2", starts)
	}
	if len(sink.ids) != 12 {
		t.Fatalf("items %d", len(sink.ids))
	}
}

// errSource fails each kind as configured.
type errSource struct {
	connDomain.ConnectorProvider
	name      string
	docsErr   []error // successive SyncDocuments results (nil = success)
	issuesErr error
	docsCalls int
	mu        sync.Mutex
}

func (p *errSource) Manifest() connDomain.ConnectorManifest {
	return connDomain.ConnectorManifest{ProviderName: p.name, Implemented: true}
}
func (p *errSource) Capabilities() connDomain.ConnectorCapabilities {
	kinds := []string{"documents"}
	if p.issuesErr != nil {
		kinds = append(kinds, "issues")
	}
	return connDomain.ConnectorCapabilities{IngestKinds: kinds}
}
func (p *errSource) Initialize(context.Context, *connDomain.ConnectorConfiguration) error { return nil }
func (p *errSource) Authenticate(context.Context, *connDomain.ConnectorCredential) error  { return nil }
func (p *errSource) RefreshCredentials(context.Context, *connDomain.ConnectorCredential) (*connDomain.ConnectorCredential, error) {
	return nil, fmt.Errorf("refresh token revoked")
}
func (p *errSource) SyncDocuments(context.Context, *connDomain.SyncCheckpoint) (*connDomain.SyncResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	i := p.docsCalls
	p.docsCalls++
	if i < len(p.docsErr) && p.docsErr[i] != nil {
		return nil, p.docsErr[i]
	}
	return &connDomain.SyncResult{ObjectType: "documents", ItemsTotal: 1, NewCheckpoint: "x",
		Documents: []*connDomain.CanonicalDocument{{ExternalID: p.name + "-doc", Title: "Doc", Content: "text"}}}, nil
}
func (p *errSource) SyncIssues(context.Context, *connDomain.SyncCheckpoint) (*connDomain.SyncResult, error) {
	return nil, p.issuesErr
}

func httpErr(status int, retryAfter time.Duration) error {
	return fmt.Errorf("fake: %w", &connDomain.HTTPError{Op: "fake /items", Status: status, RetryAfter: retryAfter})
}

func runOnce(t *testing.T, q *connInfra.PGQueue, e *connApp.SyncEngine, id string) (connApp.BatchOutcome, *connDomain.SyncJob) {
	t.Helper()
	c, err := q.ClaimByID(context.Background(), id, "w")
	if err != nil || c == nil {
		t.Fatalf("claim: %v %v", c, err)
	}
	out := e.Execute(context.Background(), c)
	j, _ := q.GetJob(context.Background(), id)
	return out, j
}

// Permanent errors are not retried; Retry-After is honoured; transient
// errors are retried (in process, then durably with backoff) until they
// succeed or attempts run out; a revoked grant marks the connection for
// re-authentication.
func TestSyncQueue_ErrorClasses(t *testing.T) {
	pool := testPool(t)
	isolateQueue(t, pool)
	ctx := context.Background()
	q := connInfra.NewPGQueue(pool, connInfra.QueueConfig{MaxAttempts: 3})
	org := queueOrg(t, pool, "Errors Org")

	t.Run("permanent 404 is not retried", func(t *testing.T) {
		src := &errSource{name: "perm404", docsErr: []error{httpErr(404, 0)}}
		e, _ := queueEngine(t, pool, q, src)
		conn := queueConn(t, pool, org, "perm404", "ManualOnly")
		job, _ := e.TriggerSync(ctx, org.String(), conn)
		out, j := runOnce(t, q, e, job.ID)
		if out != connApp.OutcomeFinished || j.State != connDomain.SyncJobFailed || src.docsCalls != 1 || j.Attempts != 1 ||
			j.Kinds["documents"].ErrorClass != "permanent" {
			t.Fatalf("out %s job %+v calls %d", out, j, src.docsCalls)
		}
	})

	t.Run("429 Retry-After defers the job", func(t *testing.T) {
		src := &errSource{name: "ratelim", docsErr: []error{httpErr(429, 2*time.Minute)}}
		e, _ := queueEngine(t, pool, q, src)
		conn := queueConn(t, pool, org, "ratelim", "ManualOnly")
		job, _ := e.TriggerSync(ctx, org.String(), conn)
		before := time.Now()
		out, j := runOnce(t, q, e, job.ID)
		if out != connApp.OutcomeRetry || j.State != connDomain.SyncJobQueued || src.docsCalls != 1 || j.NextAttemptAt == nil {
			t.Fatalf("out %s job %+v calls %d", out, j, src.docsCalls)
		}
		if d := j.NextAttemptAt.Sub(before); d < 115*time.Second || d > 125*time.Second {
			t.Fatalf("next attempt in %s, want the provider's 2m", d)
		}
		if c, _ := q.ClaimByID(ctx, job.ID, "w"); c != nil {
			t.Fatal("a job must not run before its Retry-After")
		}
		// A "Sync now" while it waits doesn't jump the provider's limit.
		again, _ := e.TriggerSync(ctx, org.String(), conn)
		if again.ID != job.ID || again.NextAttemptAt.Sub(before) < 115*time.Second {
			t.Fatalf("manual trigger coalesced into %+v", again)
		}
		mustExec(t, context.Background(), pool, `UPDATE sync_jobs SET next_attempt_at = now() WHERE id = $1`, job.ID)
		if out, j := runOnce(t, q, e, job.ID); out != connApp.OutcomeFinished || j.State != connDomain.SyncJobCompleted {
			t.Fatalf("after waiting: %s %+v", out, j)
		}
	})

	t.Run("transient 502 retried with backoff then succeeds", func(t *testing.T) {
		e502 := httpErr(502, 0)
		src := &errSource{name: "flaky", docsErr: []error{e502, e502, e502, e502, nil}}
		e, _ := queueEngine(t, pool, q, src)
		conn := queueConn(t, pool, org, "flaky", "ManualOnly")
		job, _ := e.TriggerSync(ctx, org.String(), conn)
		before := time.Now()
		out, j := runOnce(t, q, e, job.ID)
		if out != connApp.OutcomeRetry || src.docsCalls != 3 || j.RetryCount != 2 || j.State != connDomain.SyncJobQueued {
			t.Fatalf("first batch: %s %+v calls %d", out, j, src.docsCalls)
		}
		if d := j.NextAttemptAt.Sub(before); d < 25*time.Second || d > 40*time.Second {
			t.Fatalf("durable backoff %s, want ~30s", d)
		}
		mustExec(t, context.Background(), pool, `UPDATE sync_jobs SET next_attempt_at = now() WHERE id = $1`, job.ID)
		out, j = runOnce(t, q, e, job.ID)
		if out != connApp.OutcomeFinished || j.State != connDomain.SyncJobCompleted || src.docsCalls != 5 || j.Attempts != 2 {
			t.Fatalf("second batch: %s %+v calls %d", out, j, src.docsCalls)
		}
	})

	t.Run("transient until attempts run out fails", func(t *testing.T) {
		e503 := httpErr(503, 0)
		src := &errSource{name: "down", docsErr: []error{e503, e503, e503, e503, e503, e503, e503, e503, e503}}
		e, _ := queueEngine(t, pool, q, src)
		conn := queueConn(t, pool, org, "down", "EveryMinute")
		job, _ := e.TriggerSync(ctx, org.String(), conn)
		var j *connDomain.SyncJob
		for i := 0; i < 3; i++ {
			mustExec(t, context.Background(), pool, `UPDATE sync_jobs SET next_attempt_at = now() WHERE id = $1`, job.ID)
			_, j = runOnce(t, q, e, job.ID)
		}
		if j.State != connDomain.SyncJobFailed || j.Attempts != 3 || src.docsCalls != 9 {
			t.Fatalf("exhausted: %+v calls %d", j, src.docsCalls)
		}
		var failures int
		_ = pool.QueryRow(ctx, `SELECT sync_failures FROM connectors WHERE id = $1`, conn).Scan(&failures)
		if failures != 1 {
			t.Fatalf("consecutive failures %d", failures)
		}
	})

	t.Run("revoked grant needs reauth", func(t *testing.T) {
		src := &errSource{name: "revoked", docsErr: []error{connDomain.ErrCredentialExpired}}
		e, _ := queueEngine(t, pool, q, src)
		conn := queueConn(t, pool, org, "revoked", "EveryMinute")
		job, _ := e.TriggerSync(ctx, org.String(), conn)
		out, j := runOnce(t, q, e, job.ID)
		var state string
		_ = pool.QueryRow(ctx, `SELECT state::text FROM connectors WHERE id = $1`, conn).Scan(&state)
		if out != connApp.OutcomeFinished || j.State != connDomain.SyncJobFailed || state != "Expired" || j.Attempts != 1 {
			t.Fatalf("out %s job %+v connector %s", out, j, state)
		}
		due, _ := q.DueForSync(ctx, time.Now().Add(time.Hour))
		if containsConnector(due, conn) {
			t.Fatal("a connection needing sign-in is not scheduled")
		}
	})
}

// Some kinds succeed, one fails for good: PartiallyFailed, with the failing
// kind's error in errors_by_kind — in the job API and the activity view.
func TestSyncQueue_PartiallyFailedRecorded(t *testing.T) {
	pool := testPool(t)
	isolateQueue(t, pool)
	ctx := context.Background()
	q := connInfra.NewPGQueue(pool, connInfra.QueueConfig{})
	src := &errSource{name: "partial", issuesErr: httpErr(403, 0)}
	e, sink := queueEngine(t, pool, q, src)
	org := queueOrg(t, pool, "Partial Org")
	conn := queueConn(t, pool, org, "partial", "ManualOnly")
	job, _ := e.TriggerSync(ctx, org.String(), conn)
	out, j := runOnce(t, q, e, job.ID)
	if out != connApp.OutcomeFinished || j.State != connDomain.SyncJobPartiallyFailed || j.ItemsProcessed != 1 ||
		!strings.Contains(j.ErrorsByKind["issues"], "403") || j.ErrorsByKind["documents"] != "" || len(sink.ids) != 1 {
		t.Fatalf("job %+v", j)
	}
	jobs, err := connInfra.NewPostgresConnectorRepository(pool).ListSyncJobs(ctx, conn, 20)
	if err != nil || len(jobs) != 1 {
		t.Fatal(err)
	}
	body, _ := json.Marshal(jobs[0])
	for _, want := range []string{`"state":"PartiallyFailed"`, `"errors_by_kind":{"issues":`, `"kinds":{`} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("job JSON lacks %s: %s", want, body)
		}
	}
	var state string
	_ = pool.QueryRow(ctx, `SELECT state::text FROM connectors WHERE id = $1`, conn).Scan(&state)
	if state != "Healthy" {
		t.Fatalf("a partially failed sync still brought content in; connector %s", state)
	}
}

// The schedule: due by policy, stretched exponentially after consecutive
// failures (but not for a freshly reconnected source), enqueued once no
// matter how many replicas tick at the same moment.
func TestSyncQueue_ScheduleBackoffAndIdempotentEnqueue(t *testing.T) {
	pool := testPool(t)
	isolateQueue(t, pool)
	ctx := context.Background()
	q := connInfra.NewPGQueue(pool, connInfra.QueueConfig{})
	org := queueOrg(t, pool, "Schedule Org")
	healthy := queueConn(t, pool, org, "schedsrc", "EveryMinute")
	failing := queueConn(t, pool, org, "schedsrc", "EveryMinute")
	reconnected := queueConn(t, pool, org, "schedsrc", "EveryMinute")
	mustExec(t, context.Background(), pool, `UPDATE connectors SET last_sync_at = now() - interval '5 minutes', state = 'Healthy' WHERE id = $1`, healthy)
	mustExec(t, context.Background(), pool, `UPDATE connectors SET last_sync_at = now() - interval '5 minutes', sync_failures = 3, state = 'Error' WHERE id = $1`, failing)
	mustExec(t, context.Background(), pool, `UPDATE connectors SET last_sync_at = now() - interval '5 minutes', sync_failures = 3, state = 'Connected' WHERE id = $1`, reconnected)

	due, _ := q.DueForSync(ctx, time.Now())
	if !containsConnector(due, healthy) || containsConnector(due, failing) || !containsConnector(due, reconnected) {
		t.Fatalf("due now: %v", due)
	}
	// 3 failures: 1m·2³ = 8 minutes after the last sync.
	if due, _ = q.DueForSync(ctx, time.Now().Add(4*time.Minute)); !containsConnector(due, failing) {
		t.Fatal("the failing connection is due again after its backoff")
	}

	var wg sync.WaitGroup
	total := 0
	var mu sync.Mutex
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			n, err := q.EnqueueDue(ctx, time.Now().Add(10*time.Minute), 500)
			if err != nil {
				t.Error(err)
			}
			mu.Lock()
			total += n
			mu.Unlock()
		}()
	}
	wg.Wait()
	var queued int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM sync_jobs WHERE org_id = $1 AND state = 'Queued'`, org).Scan(&queued)
	if queued != 3 {
		t.Fatalf("six concurrent ticks queued %d jobs for 3 connections", queued)
	}
	if n, _ := q.EnqueueDue(ctx, time.Now().Add(10*time.Minute), 500); n != 0 {
		t.Fatalf("a repeat tick enqueued %d", n)
	}
}

// Retention: old log lines and finished jobs go; each connection's latest
// job and recent lines stay.
func TestSyncQueue_RetentionSweep(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	q := connInfra.NewPGQueue(pool, connInfra.QueueConfig{})
	org := queueOrg(t, pool, "Retention Org")
	conn := queueConn(t, pool, org, "retsrc", "ManualOnly")
	old1, old2, recent := uuid.New(), uuid.New(), uuid.New()
	for _, j := range []struct {
		id  uuid.UUID
		age string
	}{{old1, "100 days"}, {old2, "95 days"}, {recent, "1 day"}} {
		mustExec(t, context.Background(), pool, `INSERT INTO sync_jobs (id, connector_id, org_id, state, created_at, finished_at)
			VALUES ($1, $2, $3, 'Completed', now() - $4::interval, now() - $4::interval)`, j.id, conn, org, j.age)
	}
	mustExec(t, context.Background(), pool, `INSERT INTO sync_logs (connector_id, job_id, log_level, message, created_at) VALUES
		($1, $2, 'info', 'old', now() - interval '40 days'), ($1, $3, 'info', 'new', now() - interval '1 day')`, conn, old1, recent)

	logs, jobs, err := q.Sweep(ctx, 30*24*time.Hour, 90*24*time.Hour)
	if err != nil || logs < 1 || jobs < 2 {
		t.Fatalf("swept logs %d jobs %d: %v", logs, jobs, err)
	}
	var left []string
	rows, _ := pool.Query(ctx, `SELECT id::text FROM sync_jobs WHERE connector_id = $1`, conn)
	for rows.Next() {
		var id string
		_ = rows.Scan(&id)
		left = append(left, id)
	}
	rows.Close()
	var msgs int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM sync_logs WHERE connector_id = $1`, conn).Scan(&msgs)
	if len(left) != 1 || left[0] != recent.String() || msgs != 1 {
		t.Fatalf("left jobs %v, logs %d", left, msgs)
	}

	// The latest job of a connection survives even when old.
	conn2 := queueConn(t, pool, org, "retsrc", "ManualOnly")
	only := uuid.New()
	mustExec(t, context.Background(), pool, `INSERT INTO sync_jobs (id, connector_id, org_id, state, created_at, finished_at)
		VALUES ($1, $2, $3, 'Failed', now() - interval '200 days', now() - interval '200 days')`, only, conn2, org)
	_, _, _ = q.Sweep(ctx, 30*24*time.Hour, 90*24*time.Hour)
	var n int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM sync_jobs WHERE id = $1`, only).Scan(&n)
	if n != 1 {
		t.Fatal("a connection's only (latest) job must be kept")
	}
}

// routedSlack is a Slack-like fake provider that learns its workspace (team)
// id while syncing, like the real one does from auth.test.
type routedSlack struct {
	pagedSource
	team string
}

func (p *routedSlack) WebhookProvider() string    { return "slack" }
func (p *routedSlack) WebhookRouteKeys() []string { return []string{"team:" + p.team} }

// Webhooks → sync: a sync records the routes its provider learned; a
// verified Slack event for that team (and a GitHub push for a configured
// repository) queue a debounced webhook sync of exactly that connection,
// which the worker pool runs within seconds. Duplicates and unknown
// workspaces queue nothing.
func TestSyncQueue_WebhookMapsToConnectionAndSyncs(t *testing.T) {
	pool := testPool(t)
	isolateQueue(t, pool)
	t.Setenv("SLACK_SIGNING_SECRET", "s3cret")
	t.Setenv("GITHUB_WEBHOOK_SECRET", "gh-secret")
	ctx := context.Background()
	q := connInfra.NewPGQueue(pool, connInfra.QueueConfig{})
	team := "T" + strings.ToUpper(uuid.NewString()[:8])
	slackSrc := &routedSlack{pagedSource: pagedSource{name: "slack", pages: 1, per: 2}, team: team}
	ghSrc := &pagedSource{name: "github", pages: 1, per: 1}
	engine, _ := queueEngine(t, pool, q, slackSrc, ghSrc)
	engine.SetRouteRecorder(q)
	org := queueOrg(t, pool, "Webhook Org")
	slackConn := queueConn(t, pool, org, "slack", "WebhookOnly")
	ghConn := queueConn(t, pool, org, "github", "WebhookOnly")
	repo := "acme/" + strings.ToLower(uuid.NewString()[:8])
	mustExec(t, context.Background(), pool, `INSERT INTO connector_configurations (connector_id, config) VALUES ($1, $2)`, ghConn, `{"repository":"`+repo+`"}`)

	// The first (manual) Slack sync records the team route.
	first, _ := engine.TriggerSync(ctx, org.String(), slackConn)
	drainJob(t, q, engine, first.ID)

	repoRepo := connInfra.NewPostgresConnectorRepository(pool)
	ctl := connWebhooks.NewWebhookController(connApp.NewConnectorRegistry(), repoRepo, connApp.NewEventBus(), quietLog())
	ctl.SetSyncRouting(q, engine, 300*time.Millisecond, nil)

	slackEvent := func(teamID, eventID string) (*connDomain.WebhookResult, error) {
		body := []byte(fmt.Sprintf(`{"type":"event_callback","team_id":%q,"event_id":%q,"event":{"type":"message"}}`, teamID, eventID))
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte("s3cret"))
		mac.Write([]byte("v0:" + ts + ":"))
		mac.Write(body)
		return ctl.HandleWebhookRequest(ctx, "slack", map[string]string{
			"X-Slack-Request-Timestamp": ts, "X-Slack-Signature": "v0=" + hex.EncodeToString(mac.Sum(nil))}, body)
	}
	ev := "Ev" + uuid.NewString()[:8]
	res, err := slackEvent(team, ev)
	if err != nil || res.Connections != 1 || res.SyncsQueued != 1 {
		t.Fatalf("slack event: %+v %v", res, err)
	}
	// A burst coalesces into the one waiting job; a redelivery is a duplicate.
	if res, err := slackEvent(team, ev+"b"); err != nil || res.SyncsQueued != 1 {
		t.Fatalf("second event: %+v %v", res, err)
	}
	if res, _ := slackEvent(team, ev); res.EventType != "duplicate" || res.SyncsQueued != 0 {
		t.Fatalf("redelivery: %+v", res)
	}
	if res, _ := slackEvent("TUNKNOWN", "Ev-x-"+ev); res.Connections != 0 || res.SyncsQueued != 0 {
		t.Fatalf("unknown workspace: %+v", res)
	}
	var queued int
	var trigger string
	_ = pool.QueryRow(ctx, `SELECT count(*), max(triggered_by) FROM sync_jobs WHERE connector_id = $1 AND state = 'Queued'`, slackConn).Scan(&queued, &trigger)
	if queued != 1 || trigger != "webhook" {
		t.Fatalf("queued %d (%s)", queued, trigger)
	}

	// GitHub push for the configured repository.
	ghBody := []byte(`{"repository":{"full_name":"` + strings.ToUpper(repo) + `"}}`)
	mac := hmac.New(sha256.New, []byte("gh-secret"))
	mac.Write(ghBody)
	ghRes, err := ctl.HandleWebhookRequest(ctx, "github", map[string]string{
		"X-Hub-Signature-256": "sha256=" + hex.EncodeToString(mac.Sum(nil)), "X-Github-Event": "push", "X-Github-Delivery": uuid.NewString()}, ghBody)
	if err != nil || ghRes.Connections != 1 || ghRes.SyncsQueued != 1 {
		t.Fatalf("github push: %+v %v", ghRes, err)
	}

	// The worker pool runs both within seconds of the debounce.
	start := time.Now()
	workers := connApp.NewWorkerPool(engine, q, connApp.WorkerPoolConfig{Workers: 2, PollInterval: 100 * time.Millisecond}, quietLog())
	workers.Start(ctx)
	defer workers.Stop()
	for _, conn := range []string{slackConn, ghConn} {
		for {
			var state string
			_ = pool.QueryRow(ctx, `SELECT state FROM sync_jobs WHERE connector_id = $1 AND triggered_by = 'webhook' ORDER BY created_at DESC LIMIT 1`, conn).Scan(&state)
			if state == "Completed" {
				break
			}
			if time.Since(start) > 10*time.Second {
				t.Fatalf("webhook sync of %s still %q after 10s", conn, state)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	t.Logf("webhook → completed sync in %s", time.Since(start))
}

// Legacy relink: pre-provenance connector items are linked to their
// connection only when certain; everything else is left untouched; a second
// run changes nothing.
func TestLegacyRelink_OnlyCertainItems(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	org := queueOrg(t, pool, "Relink Org")
	other := queueOrg(t, pool, "Relink Org 2")
	drive := queueConn(t, pool, org, "google_drive", "ManualOnly")
	jiraA := queueConn(t, pool, org, "jira", "ManualOnly")
	_ = queueConn(t, pool, org, "jira", "ManualOnly") // two Jira connections: ambiguous
	// Connections exist before the items were synced.
	mustExec(t, context.Background(), pool, `UPDATE connectors SET created_at = now() - interval '30 days' WHERE org_id = $1`, org)
	lateDrive := queueConn(t, pool, other, "google_drive", "ManualOnly") // created after its items

	doc := func(o uuid.UUID, filename, sourceType string, age string) string {
		id := uuid.New()
		mustExec(t, orgScope(o), pool, `INSERT INTO documents (id, org_id, title, content_hash, status, original_filename, source_type, created_at)
			VALUES ($1, $2, $3, $4, 'completed', $5, NULLIF($6, ''), now() - $7::interval)`,
			id, o, filename, uuid.NewString(), filename, sourceType, age)
		return id.String()
	}
	linked := doc(org, "gdrive-1AbC_d-9.md", "connector", "10 days")
	dupA := doc(org, "gdrive-DUP.md", "connector", "10 days")
	dupB := doc(org, "gdrive-DUP.md", "connector", "5 days")
	ambiguous := doc(org, "jira-ENG-7.md", "connector", "10 days")
	unsafe := doc(org, "github-issue-acme-core-7.md", "connector", "10 days")
	upload := doc(org, "gdrive-UPLOADED.md", "upload", "10 days")
	tooEarly := doc(other, "gdrive-EARLY.md", "connector", "10 days")
	_ = jiraA

	st, err := connInfra.RelinkLegacyItemsForOrg(ctx, pool, org.String(), map[string]string{"google-drive": "google_drive"})
	if err != nil {
		t.Fatal(err)
	}
	if st.Linked != 1 || st.DuplicateCopies != 2 || st.AmbiguousConnection != 1 || st.UnknownFormat != 1 {
		t.Fatalf("stats %+v", st)
	}
	st2, _ := connInfra.RelinkLegacyItemsForOrg(ctx, pool, other.String(), nil)
	if st2.Linked != 0 || st2.AmbiguousConnection != 1 {
		t.Fatalf("an item older than its workspace's only connection is not linked: %+v", st2)
	}
	link := func(o uuid.UUID, id string) (conn, ext, prov, obj string) {
		_ = pool.QueryRow(orgScope(o), `SELECT COALESCE(connection_id::text,''), COALESCE(external_id,''), COALESCE(source_provider,''), COALESCE(source_object_type,'')
			FROM documents WHERE id = $1`, id).Scan(&conn, &ext, &prov, &obj)
		return
	}
	if c, e, p, o := link(org, linked); c != drive || e != "gdrive-1AbC_d-9" || p != "google_drive" || o != "documents" {
		t.Fatalf("linked item: %s %s %s %s", c, e, p, o)
	}
	owner := map[string]uuid.UUID{dupA: org, dupB: org, ambiguous: org, unsafe: org, upload: org, tooEarly: other}
	for _, id := range []string{dupA, dupB, ambiguous, unsafe, upload, tooEarly} {
		if c, _, _, _ := link(owner[id], id); c != "" {
			t.Fatalf("item %s must stay unlinked, got %s", id, c)
		}
	}
	_ = lateDrive
	again, _ := connInfra.RelinkLegacyItemsForOrg(ctx, pool, org.String(), nil)
	if again.Linked != 0 {
		t.Fatalf("re-run linked %d", again.Linked)
	}
}

// mustClaim claims a specific queued job, retrying briefly: a claim can
// legitimately come back empty for a moment (the job is not yet due, or the
// queue is momentarily busy when packages share the test database).
func mustClaim(t *testing.T, q *connInfra.PGQueue, jobID, worker string) *connDomain.SyncJob {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		job, err := q.ClaimByID(context.Background(), jobID, worker)
		if err != nil {
			t.Fatalf("claim %s: %v", jobID, err)
		}
		if job != nil {
			return job
		}
		if time.Now().After(deadline) {
			t.Fatalf("job %s could not be claimed within 3s", jobID)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
