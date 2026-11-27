// Command loadtest drives the connector sync queue (M9) at scale against a
// throwaway Postgres: it seeds N connections across M workspaces, serves a
// fake provider API over HTTP, runs R simulated replicas (each a scheduler
// and a bounded worker pool, exactly as the API runs them) and reports
// schedule lag, job duration, goroutines, memory and queue health.
//
// See README.md for how to run 1,000 connections.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"log/slog"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	connApp "company-brain/api/internal/connector/application"
	connDomain "company-brain/api/internal/connector/domain"
	connInfra "company-brain/api/internal/connector/infrastructure"
	connSched "company-brain/api/internal/connector/scheduler"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type config struct {
	dsn                 string
	connections, orgs   int
	bigShare            float64
	policy              string
	duration            time.Duration
	replicas, workers   int
	tenantCap, provCap  int
	tick                time.Duration
	latency             time.Duration
	pages, perPage      int
	errorRate           float64
	restartEvery        time.Duration
	jobTimeout          time.Duration
	keep                bool
	quietLogs           bool
	jsonOut             string
	backfillOnFirstSync bool
	baseOverride        string
	gate                bool
	maxLag              time.Duration
	minCompletedJobs    int
}

func main() {
	var c config
	flag.StringVar(&c.dsn, "dsn", os.Getenv("LOADTEST_PG_DSN"), "Postgres DSN of a THROWAWAY database with migrations applied")
	flag.IntVar(&c.connections, "connections", 100, "connections to seed")
	flag.IntVar(&c.orgs, "orgs", 10, "workspaces to spread them over")
	flag.Float64Var(&c.bigShare, "big-share", 0.5, "share of connections in workspace 0 (the 'one with 500' of M9); 0 = even")
	flag.StringVar(&c.policy, "policy", "EveryMinute", "sync policy: EveryMinute (compressed) or EveryHour (the M9 target)")
	flag.DurationVar(&c.duration, "duration", 3*time.Minute, "how long to run")
	flag.IntVar(&c.replicas, "replicas", 2, "simulated API replicas (scheduler + worker pool each)")
	flag.IntVar(&c.workers, "workers", 8, "SYNC_WORKERS per replica")
	flag.IntVar(&c.tenantCap, "tenant-cap", 4, "SYNC_TENANT_CAP")
	flag.IntVar(&c.provCap, "provider-cap", 64, "SYNC_PROVIDER_CAP")
	flag.DurationVar(&c.tick, "tick", 5*time.Second, "scheduler tick (SYNC_SCHEDULER_INTERVAL)")
	flag.DurationVar(&c.latency, "latency", 50*time.Millisecond, "fake provider latency per request")
	flag.IntVar(&c.pages, "pages", 3, "pages a first (backfill) sync drains, one batch each")
	flag.IntVar(&c.perPage, "per-page", 20, "items per page")
	flag.Float64Var(&c.errorRate, "error-rate", 0.02, "share of fake API calls answering 429 (Retry-After: 2) or 502")
	flag.DurationVar(&c.restartEvery, "restart-every", 0, "rolling restart: stop and replace one replica this often (0 = never)")
	flag.DurationVar(&c.jobTimeout, "job-timeout", 2*time.Minute, "SYNC_JOB_TIMEOUT")
	flag.BoolVar(&c.keep, "keep", false, "keep the seeded workspaces afterwards")
	flag.BoolVar(&c.quietLogs, "quiet", true, "suppress engine logs")
	flag.StringVar(&c.jsonOut, "json", "", "also write the report as JSON to this file")
	flag.StringVar(&c.baseOverride, "base", "", "override the base URL the fake provider is called at — set it to a Nango proxy prefix (https://<nango>/proxy/<integration>) to exercise the proxy path; empty calls the in-process fake directly")
	flag.BoolVar(&c.gate, "gate", false, "evaluate the M9/9C pass criteria the harness can observe and exit non-zero if any fail")
	flag.DurationVar(&c.maxLag, "max-lag", 5*time.Minute, "gate: p95 schedule lag must stay under this (the M9 target)")
	flag.IntVar(&c.minCompletedJobs, "min-completed-jobs", 1, "gate: every connection must finish at least this many jobs (2 needs at least two hourly cycles)")
	flag.Parse()
	c.backfillOnFirstSync = true
	if c.dsn == "" {
		log.Fatal("-dsn (or LOADTEST_PG_DSN) is required — use a throwaway database")
	}
	if err := run(c); err != nil {
		log.Fatal(err)
	}
}

// ─── fake provider API ───────────────────────────────────────────────────────

type fakeAPI struct {
	latency   time.Duration
	errorRate float64
	perPage   int
	calls     atomic.Int64
	errors    atomic.Int64
}

func (f *fakeAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.calls.Add(1)
	time.Sleep(f.latency)
	if rand.Float64() < f.errorRate { // #nosec G404 -- non-cryptographic jitter/mock randomness; not a security decision
		f.errors.Add(1)
		if rand.Intn(2) == 0 { // #nosec G404 -- non-cryptographic jitter/mock randomness; not a security decision
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(http.StatusTooManyRequests)
		} else {
			w.WriteHeader(http.StatusBadGateway)
		}
		return
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	conn := r.URL.Query().Get("conn")
	items := make([]map[string]string, 0, f.perPage)
	for i := 0; i < f.perPage; i++ {
		id := fmt.Sprintf("%s-%d-%d", conn, page, i)
		items = append(items, map[string]string{"id": id, "title": "Item " + id, "body": "Body of " + id})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
}

// loadProvider syncs one connection from the fake API: a first sync drains
// `pages` pages (one batch each, HasMore between), later syncs read one
// incremental page.
type loadProvider struct {
	connDomain.ConnectorProvider
	base   string
	client *http.Client
	pages  int
	connID string
}

func (p *loadProvider) Manifest() connDomain.ConnectorManifest {
	return connDomain.ConnectorManifest{ProviderName: "loadfake", Implemented: true}
}
func (p *loadProvider) Capabilities() connDomain.ConnectorCapabilities {
	return connDomain.ConnectorCapabilities{IngestKinds: []string{"documents"}}
}
func (p *loadProvider) Initialize(_ context.Context, cfg *connDomain.ConnectorConfiguration) error {
	p.connID = cfg.ConnectorID
	return nil
}
func (p *loadProvider) Authenticate(context.Context, *connDomain.ConnectorCredential) error {
	return nil
}
func (p *loadProvider) SyncDocuments(ctx context.Context, cp *connDomain.SyncCheckpoint) (*connDomain.SyncResult, error) {
	done, _ := strconv.Atoi(cp.CheckpointValue)
	page := done + 1
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s/items?conn=%s&page=%d", p.base, cp.ConnectorID, page), nil)
	resp, err := p.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		return nil, connDomain.NewHTTPError("loadfake /items", resp, body)
	}
	var out struct {
		Items []struct{ ID, Title, Body string } `json:"items"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	res := &connDomain.SyncResult{ObjectType: "documents", NewCheckpoint: strconv.Itoa(page), HasMore: page < p.pages}
	for _, it := range out.Items {
		res.Documents = append(res.Documents, &connDomain.CanonicalDocument{ExternalID: it.ID, Title: it.Title, Content: it.Body})
	}
	res.ItemsTotal = len(res.Documents)
	return res, nil
}

type nullSink struct{ items atomic.Int64 }

func (s *nullSink) IngestItem(context.Context, string, connDomain.SourceItem) (connDomain.ItemOutcome, error) {
	s.items.Add(1)
	return connDomain.ItemCreated, nil
}
func (s *nullSink) ReconcileListing(context.Context, string, string, string, []string) (int, error) {
	return 0, nil
}

// ─── claim recorder (schedule lag per claim) ─────────────────────────────────

type claimRecorder struct {
	*connInfra.PGQueue
	orgOf map[string]int // connector id → org index
	mu    sync.Mutex
	lags  map[bool][]float64 // big org? → lag seconds
	n     atomic.Int64
}

func (r *claimRecorder) Claim(ctx context.Context, worker string) (*connDomain.SyncJob, error) {
	j, err := r.PGQueue.Claim(ctx, worker)
	if j != nil && j.NextAttemptAt != nil {
		lag := time.Since(*j.NextAttemptAt).Seconds()
		r.mu.Lock()
		r.lags[r.orgOf[j.ConnectorID] == 0] = append(r.lags[r.orgOf[j.ConnectorID] == 0], lag)
		r.mu.Unlock()
		r.n.Add(1)
	}
	return j, err
}

// ─── run ─────────────────────────────────────────────────────────────────────

type replica struct {
	pool  *connApp.WorkerPool
	sched *connSched.Scheduler
}

func run(c config) error {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, c.dsn)
	if err != nil {
		return err
	}
	defer pool.Close()

	api := &fakeAPI{latency: c.latency, errorRate: c.errorRate, perPage: c.perPage}
	srv := httptest.NewServer(api)
	defer srv.Close()

	// The fake provider is called at srv.URL by default (every recorded
	// baseline was measured that way). -base points the harness at a Nango
	// proxy in front of it instead: the value is the proxy prefix
	// (https://<nango>/proxy/<integration>), and the provider's own path
	// (/items) is what the proxy forwards on to the fake. No other behaviour
	// changes when the flag is absent.
	base := srv.URL
	if c.baseOverride != "" {
		base = strings.TrimRight(c.baseOverride, "/")
	}

	orgs, conns, orgOf, err := seed(ctx, pool, c)
	if err != nil {
		return err
	}
	if !c.keep {
		defer func() {
			for _, o := range orgs {
				_, _ = pool.Exec(context.Background(), `DELETE FROM connectors WHERE org_id = $1`, o)
				_, _ = pool.Exec(context.Background(), `DELETE FROM organizations WHERE id = $1`, o)
			}
		}()
	}
	fmt.Printf("seeded %d connections across %d workspaces (workspace 0: %d)\n", len(conns), len(orgs), countOrg(orgOf, 0))

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
	if c.quietLogs {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	httpClient := &http.Client{Timeout: 30 * time.Second}
	reg := connApp.NewConnectorRegistry()
	reg.RegisterFactory(func() connDomain.ConnectorProvider {
		return &loadProvider{base: base, client: httpClient, pages: c.pages}
	})
	q := connInfra.NewPGQueue(pool, connInfra.QueueConfig{TenantCap: c.tenantCap, ProviderCap: c.provCap})
	rec := &claimRecorder{PGQueue: q, orgOf: orgOf, lags: map[bool][]float64{}}
	sink := &nullSink{}
	engine := connApp.NewSyncEngine(reg, connInfra.NewPostgresConnectorRepository(pool), nil, logger)
	engine.SetQueue(q)
	engine.SetContentSink(sink)

	runtime.GC()
	baseGoroutines := runtime.NumGoroutine()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	baseHeap := ms.HeapAlloc

	start := func() *replica {
		p := connApp.NewWorkerPool(engine, rec, connApp.WorkerPoolConfig{Workers: c.workers, JobTimeout: c.jobTimeout, PollInterval: time.Second}, logger)
		s := connSched.NewScheduler(q, connSched.Config{Every: c.tick}, logger)
		s.OnEnqueued(p.Wake)
		p.Start(ctx)
		s.Start(ctx)
		return &replica{pool: p, sched: s}
	}
	replicas := make([]*replica, 0, c.replicas)
	for i := 0; i < c.replicas; i++ {
		replicas = append(replicas, start())
	}

	var maxGoroutines, steadyGoroutines int
	var maxHeap, steadyHeap uint64
	var depthSamples []int
	// The baseline above is sampled before any replica exists, so it can only
	// show the harness's own footprint, not growth. Sample a steady state once
	// the replicas have warmed up (first scheduler tick, workers polling); the
	// report carries baseline/steady/max so a human can see whether anything
	// ran away. A threshold on the peak would be noise here — it is the
	// one-off scheduling burst, not a steady loaded state.
	warmup := c.tick
	if warmup < 15*time.Second {
		warmup = 15 * time.Second
	}
	if warmup > c.duration/2 {
		warmup = c.duration / 2
	}
	startedAt := time.Now()
	steadyTaken := false
	deadline := time.Now().Add(c.duration)
	lastRestart := time.Now()
	restarts := 0
	ticker := time.NewTicker(time.Second)
	for now := range ticker.C {
		g := runtime.NumGoroutine()
		if g > maxGoroutines {
			maxGoroutines = g
		}
		runtime.ReadMemStats(&ms)
		if ms.HeapAlloc > maxHeap {
			maxHeap = ms.HeapAlloc
		}
		if !steadyTaken && now.Sub(startedAt) >= warmup {
			steadyGoroutines = g
			steadyHeap = ms.HeapAlloc
			steadyTaken = true
		}
		if due, _, _, err := q.Depth(ctx); err == nil {
			depthSamples = append(depthSamples, due)
		}
		if c.restartEvery > 0 && now.Sub(lastRestart) >= c.restartEvery {
			i := restarts % len(replicas)
			replicas[i].sched.Stop()
			replicas[i].pool.Stop() // graceful: running jobs hand their leases back
			replicas[i] = start()
			restarts++
			lastRestart = now
		}
		if now.After(deadline) {
			break
		}
	}
	ticker.Stop()
	for _, r := range replicas {
		r.sched.Stop()
		r.pool.Stop()
	}

	rep, gm := report(ctx, pool, c, rec, orgs, api, sink, baseGoroutines, maxGoroutines, baseHeap, maxHeap, steadyGoroutines, steadyHeap, steadyTaken, depthSamples, restarts)
	gate := map[string]any{"enabled": false}
	var violations []string
	if c.gate {
		violations = evaluateGate(c, gm)
		gate = map[string]any{"enabled": true, "passed": len(violations) == 0, "violations": violations}
	}
	rep["gate"] = gate
	b, _ := json.MarshalIndent(rep, "", "  ")
	fmt.Println(string(b))
	if c.jsonOut != "" {
		_ = os.WriteFile(c.jsonOut, b, 0o600)
	}
	if len(violations) > 0 {
		return fmt.Errorf("gate failed: %s", strings.Join(violations, "; "))
	}
	return nil
}

func countOrg(orgOf map[string]int, o int) int {
	n := 0
	for _, v := range orgOf {
		if v == o {
			n++
		}
	}
	return n
}

func seed(ctx context.Context, pool *pgxpool.Pool, c config) ([]uuid.UUID, []string, map[string]int, error) {
	orgs := make([]uuid.UUID, c.orgs)
	for i := range orgs {
		orgs[i] = uuid.New()
		if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, $2)`, orgs[i], fmt.Sprintf("loadtest-%d", i)); err != nil {
			return nil, nil, nil, err
		}
	}
	big := 0
	if c.bigShare > 0 && c.orgs > 1 {
		big = int(float64(c.connections) * c.bigShare)
	}
	orgOf := map[string]int{}
	var conns []string
	for i := 0; i < c.connections; i++ {
		o := 0
		if i >= big {
			if c.orgs > 1 && big > 0 {
				o = 1 + (i-big)%(c.orgs-1)
			} else {
				o = i % c.orgs
			}
		}
		id := uuid.New()
		if _, err := pool.Exec(ctx, `INSERT INTO connectors (id, org_id, name, provider_name, state, sync_policy, enabled)
			VALUES ($1, $2, $3, 'loadfake', 'Connected', $4, TRUE)`, id, orgs[o], "load-"+id.String()[:8], c.policy); err != nil {
			return nil, nil, nil, err
		}
		if _, err := pool.Exec(ctx, `INSERT INTO connector_credentials (connector_id, org_id, auth_type, encrypted_payload)
			VALUES ($1, $2, 'token', '{}')`, id, orgs[o]); err != nil {
			return nil, nil, nil, err
		}
		orgOf[id.String()] = o
		conns = append(conns, id.String())
	}
	return orgs, conns, orgOf, nil
}

func pct(v []float64, p float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	i := int(p * float64(len(s)-1))
	return round(s[i])
}

func round(f float64) float64 { return float64(int(f*1000)) / 1000 }

func report(ctx context.Context, pool *pgxpool.Pool, c config, rec *claimRecorder, orgs []uuid.UUID, api *fakeAPI, sink *nullSink,
	baseG, maxG int, baseHeap, maxHeap uint64, steadyG int, steadyHeap uint64, steadyTaken bool, depth []int, restarts int) (map[string]any, gateMetrics) {
	ids := make([]string, len(orgs))
	for i, o := range orgs {
		ids[i] = o.String()
	}
	states := map[string]int{}
	rows, _ := pool.Query(ctx, `SELECT state, count(*) FROM sync_jobs WHERE org_id = ANY($1::uuid[]) GROUP BY state`, ids)
	for rows.Next() {
		var s string
		var n int
		_ = rows.Scan(&s, &n)
		states[s] = n
	}
	rows.Close()
	var durations []float64
	rows, _ = pool.Query(ctx, `SELECT EXTRACT(EPOCH FROM finished_at - started_at) FROM sync_jobs
		WHERE org_id = ANY($1::uuid[]) AND finished_at IS NOT NULL AND started_at IS NOT NULL`, ids)
	for rows.Next() {
		var d float64
		_ = rows.Scan(&d)
		durations = append(durations, d)
	}
	rows.Close()
	var stuck, overTimeout, synced, perConnMin int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM sync_jobs WHERE org_id = ANY($1::uuid[]) AND state = 'Running'
		AND lease_expires_at < now()`, ids).Scan(&stuck)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM sync_jobs WHERE org_id = ANY($1::uuid[]) AND finished_at - started_at > $2::interval`,
		ids, c.jobTimeout.String()).Scan(&overTimeout)
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM connectors WHERE org_id = ANY($1::uuid[]) AND last_sync_at IS NOT NULL`, ids).Scan(&synced)
	_ = pool.QueryRow(ctx, `SELECT COALESCE(min(n), 0) FROM (SELECT c.id, count(j.id) AS n FROM connectors c
		LEFT JOIN sync_jobs j ON j.connector_id = c.id AND j.state IN ('Completed', 'PartiallyFailed')
		WHERE c.org_id = ANY($1::uuid[]) GROUP BY c.id) x`, ids).Scan(&perConnMin)

	all := append(append([]float64(nil), rec.lags[true]...), rec.lags[false]...)
	p95, smallP95, bigP95 := pct(all, 0.95), pct(rec.lags[false], 0.95), pct(rec.lags[true], 0.95)
	maxDepth := 0
	for _, d := range depth {
		if d > maxDepth {
			maxDepth = d
		}
	}
	gm := gateMetrics{
		lagP95: p95, smallP95: smallP95, bigP95: bigP95,
		overTimeout: overTimeout, stuck: stuck, perConnMin: perConnMin,
	}
	goroutines := map[string]any{"baseline": baseG, "max": maxG}
	heapMB := map[string]float64{"baseline": round(float64(baseHeap) / 1e6), "max": round(float64(maxHeap) / 1e6)}
	if steadyTaken {
		goroutines["steady"] = steadyG
		heapMB["steady"] = round(float64(steadyHeap) / 1e6)
	}
	return map[string]any{
		"config": map[string]any{
			"connections": c.connections, "orgs": c.orgs, "big_share": c.bigShare, "policy": c.policy,
			"duration": c.duration.String(), "replicas": c.replicas, "workers_per_replica": c.workers,
			"tenant_cap": c.tenantCap, "provider_cap": c.provCap, "latency": c.latency.String(),
			"pages_first_sync": c.pages, "per_page": c.perPage, "error_rate": c.errorRate, "restart_every": c.restartEvery.String(),
		},
		"claims": rec.n.Load(),
		"schedule_lag_seconds": map[string]any{
			"p50": pct(all, 0.5), "p95": p95, "p99": pct(all, 0.99), "max": pct(all, 1),
			"big_workspace_p95": bigP95, "small_workspaces_p95": smallP95,
			"small_workspaces_max": pct(rec.lags[false], 1),
		},
		"job_duration_seconds":              map[string]any{"p50": pct(durations, 0.5), "p95": pct(durations, 0.95), "max": pct(durations, 1)},
		"jobs_by_state":                     states,
		"connections_synced":                synced,
		"min_completed_jobs_per_connection": perConnMin,
		"stuck_running_with_lapsed_lease":   stuck,
		"jobs_over_timeout":                 overTimeout,
		"rolling_restarts":                  restarts,
		"max_due_queue_depth":               maxDepth,
		"fake_api_calls":                    api.calls.Load(),
		"fake_api_errors_injected":          api.errors.Load(),
		"items_ingested":                    sink.items.Load(),
		"goroutines":                        goroutines,
		"heap_mb":                           heapMB,
	}, gm
}

// gateMetrics are the pass-criteria inputs the harness can observe directly.
// Postgres CPU and true process RSS are deliberately absent: they need a real
// cluster and are measured by the operator, not this process.
type gateMetrics struct {
	lagP95, smallP95, bigP95 float64
	overTimeout, stuck       int
	perConnMin               int
}

// evaluateGate returns the pass criteria this run violates, empty when it
// passes. The thresholds are the M9/9C ones. Three are deliberately not
// checked: Postgres CPU < 60% and true RSS < 2x baseline need a real cluster
// and are measured by the operator, and goroutines < 2x baseline is not
// meaningful here because the process hosts the replicas *and* the fake
// provider's HTTP server, so its peak is the one-off scheduling burst, not a
// steady loaded state (the report carries the numbers for a human to judge).
func evaluateGate(c config, m gateMetrics) []string {
	var v []string
	if m.lagP95 > c.maxLag.Seconds() {
		v = append(v, fmt.Sprintf("p95 schedule lag %.3fs exceeds %s", m.lagP95, c.maxLag))
	}
	if m.overTimeout > 0 {
		v = append(v, fmt.Sprintf("%d job(s) ran past -job-timeout %s", m.overTimeout, c.jobTimeout))
	}
	if m.stuck > 0 {
		v = append(v, fmt.Sprintf("%d job(s) left Running on a lapsed lease — lost", m.stuck))
	}
	if m.perConnMin < c.minCompletedJobs {
		v = append(v, fmt.Sprintf("a connection completed %d job(s), want >= %d — starved or lost", m.perConnMin, c.minCompletedJobs))
	}
	if m.smallP95 > m.bigP95 {
		v = append(v, fmt.Sprintf("small-workspace p95 lag %.3fs exceeds the large workspace's %.3fs — the big tenant starves the small ones", m.smallP95, m.bigP95))
	}
	return v
}
