package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"net/http"
	"sort"
	"strings"
	"time"

	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/observability/metrics"
	"github.com/google/uuid"
)

const (
	// In-process retries of one object kind within a batch: only short,
	// transient blips. Anything longer goes back to the durable queue so a
	// worker never sleeps on a slot.
	maxInlineAttempts = 3
	baseBackoffMS     = 500
	maxInlineBackoff  = 10 * time.Second
	// A Retry-After up to this long is waited out inline; longer defers the
	// job (next_attempt_at).
	maxInlineRetryAfter = 5 * time.Second
	// A rate limit without Retry-After defers the job this long.
	defaultRateLimitDelay = time.Minute
	// Durable retry backoff (attempt n waits base·2^(n-1), capped).
	baseRetryDelay = 30 * time.Second
	maxRetryDelay  = 30 * time.Minute
	// A job runs at most this many backfill batches before it stops and lets
	// the next scheduled sync continue (a guard against a provider that keeps
	// reporting more).
	defaultMaxBatches = 1000
)

// Meter records per-org usage for billing (H5.4). Narrow interface so this
// package takes no dependency on the metering package.
type Meter interface {
	Record(ctx context.Context, orgID, metric string, quantity int64)
}

// ContentSink hands canonical content pulled by providers to the document
// ingestion pipeline (validate → dedup → store → extract → queue). Narrow
// interface so this package takes no dependency on application/services.
// Without a sink, synced items are counted and then dropped — the connector
// framework syncs into a void.
//
// Each synced item arrives as a domain.SourceItem keyed by (connection,
// external id) with its provenance, so an edit at the source updates the
// same knowledge item and a deletion there trashes it (M5).
type ContentSink interface {
	// IngestItem creates, updates, touches or (for a tombstone) trashes the
	// item.
	IngestItem(ctx context.Context, orgID string, item domain.SourceItem) (domain.ItemOutcome, error)
	// ReconcileListing trashes the connection's items of objectType missing
	// from seen — called only with a COMPLETE listing from a successful run.
	ReconcileListing(ctx context.Context, orgID, connectionID, objectType string, seen []string) (int, error)
}

// ProxyBinding is a Nango-backed connection ready to sync (ADR-015): the
// connector (ProviderName is the native provider that knows the API), an
// HTTP client that sends that provider's calls through Nango's proxy, the
// connection details the provider needs, and configuration defaults.
type ProxyBinding struct {
	Connector *domain.Connector
	Client    *http.Client
	Options   map[string]string
	Defaults  map[string]interface{}
}

// ProxyBinder resolves Nango-backed connections. Bind returns (nil, nil)
// when the connector isn't one.
type ProxyBinder interface {
	Bind(ctx context.Context, orgID, connectorID string) (*ProxyBinding, error)
}

// proxied is a provider that can sync through a proxy client
// (providers.Proxied).
type proxied interface {
	UseProxy(client *http.Client, opts map[string]string) error
}

// EnqueueRequest asks the queue for a sync of one connection.
type EnqueueRequest struct {
	OrgID, ConnectorID string
	Trigger            domain.SyncTrigger
	// Delay defers the job (webhook debounce).
	Delay time.Duration
}

// SyncQueue is the durable job queue (connector/queue.PGQueue). Every write
// about a claimed job is guarded by its lease: once a lease is lost (the
// reaper re-queued the job), the old worker's writes are refused with
// ErrLeaseLost.
type SyncQueue interface {
	// Enqueue adds a job, or returns the connection's job already waiting
	// (idempotent: one queued job per connection).
	Enqueue(ctx context.Context, req EnqueueRequest) (*domain.SyncJob, error)
	// SaveProgress checkpoints a running job's counters and per-kind
	// progress.
	SaveProgress(ctx context.Context, job *domain.SyncJob) error
	// Requeue puts a running job back in the queue to run at `at`.
	// progressed resets its attempt count (a backfill batch that moved
	// forward is not a failed attempt).
	Requeue(ctx context.Context, job *domain.SyncJob, at time.Time, progressed bool) error
	// Finish records a final state and updates the connection's schedule
	// (last sync, consecutive failures).
	Finish(ctx context.Context, job *domain.SyncJob) error
}

// ErrLeaseLost: the job's lease lapsed and it was re-queued (or claimed by
// another worker); this worker must stop writing to it.
var ErrLeaseLost = errors.New("sync job lease lost")

// RouteRecorder stores webhook routing keys a provider learned while syncing
// (Slack team id, GitHub repository) for its connection.
type RouteRecorder interface {
	SaveRoutes(ctx context.Context, provider, orgID, connectorID string, keys []string) error
}

// WebhookRouted is a provider that can say which webhook events belong to
// its connection (after Initialize/Validate/sync): keys such as
// "team:T123" or "repo:acme/api".
type WebhookRouted interface {
	WebhookProvider() string
	WebhookRouteKeys() []string
}

// RequestBudget books provider API calls against a per-provider allowance
// (9A). The engine consults it before every provider call; a refusal defers the
// job rather than holding a worker while it waits.
//
// Reserve returns zero when the call may be made now, or how long until one may
// be — in which case the call was not booked. It never fails: a budget that
// cannot be consulted allows the call, because a cache outage must not stop
// every workspace from syncing.
type RequestBudget interface {
	Reserve(ctx context.Context, provider, orgID string) time.Duration
}

// BatchOutcome is what one claimed batch of a job ended with.
type BatchOutcome string

const (
	// OutcomeFinished: the job reached a final state (job.State).
	OutcomeFinished BatchOutcome = "finished"
	// OutcomeContinue: a backfill has more; the job was re-queued to run now.
	OutcomeContinue BatchOutcome = "continued"
	// OutcomeRetry: transient failure or rate limit; re-queued for later.
	OutcomeRetry BatchOutcome = "retry"
	// OutcomeInterrupted: the context ended (shutdown, timeout, lost lease)
	// before the batch finished; nothing final was written — the caller
	// decides (release, retry or fail).
	OutcomeInterrupted BatchOutcome = "interrupted"
)

// SyncEngine runs connector sync jobs. Jobs are enqueued (manual, schedule,
// webhook) into the durable queue and executed one batch per claim by the
// worker pool (connector/queue).
type SyncEngine struct {
	registry   *ConnectorRegistry
	repo       domain.ConnectorRepository
	bus        *EventBus
	meter      Meter
	sink       ContentSink
	binder     ProxyBinder
	queue      SyncQueue
	routes     RouteRecorder
	budget     RequestBudget
	log        *slog.Logger
	maxBatches int
	onEnqueue  func()
	now        func() time.Time
	sleep      func(ctx context.Context, d time.Duration) error
}

// SetProxyBinder lets Nango-backed connections sync through their native
// providers.
func (e *SyncEngine) SetProxyBinder(b ProxyBinder) { e.binder = b }

// SetMeter enables usage metering of connector sync runs.
func (e *SyncEngine) SetMeter(m Meter) { e.meter = m }

// SetContentSink wires synced content into the ingestion pipeline.
func (e *SyncEngine) SetContentSink(s ContentSink) { e.sink = s }

// SetQueue wires the durable job queue. Without one, TriggerSync refuses
// (there is no fire-and-forget path any more).
func (e *SyncEngine) SetQueue(q SyncQueue) { e.queue = q }

// SetRouteRecorder stores webhook routes providers learn while syncing.
func (e *SyncEngine) SetRouteRecorder(r RouteRecorder) { e.routes = r }

// SetRequestBudget gates provider calls on a per-provider request budget.
func (e *SyncEngine) SetRequestBudget(b RequestBudget) { e.budget = b }

// SetOnEnqueue is called after a job is queued to run now (wakes local
// workers so "Sync now" starts without waiting for a poll).
func (e *SyncEngine) SetOnEnqueue(fn func()) { e.onEnqueue = fn }

// SetInlineSleep replaces the context-aware wait between in-process retries
// (tests use a no-op to keep transient-retry cases fast).
func (e *SyncEngine) SetInlineSleep(fn func(ctx context.Context, d time.Duration) error) {
	if fn != nil {
		e.sleep = fn
	}
}

// SetMaxBatches caps backfill batches per job (default 1000).
func (e *SyncEngine) SetMaxBatches(n int) {
	if n > 0 {
		e.maxBatches = n
	}
}

// NewSyncEngine creates an initialised sync engine.
func NewSyncEngine(
	registry *ConnectorRegistry,
	repo domain.ConnectorRepository,
	bus *EventBus,
	log *slog.Logger,
) *SyncEngine {
	return &SyncEngine{
		registry:   registry,
		repo:       repo,
		bus:        bus,
		log:        log,
		maxBatches: defaultMaxBatches,
		now:        time.Now,
		sleep:      sleepCtx,
	}
}

// ErrNoQueue: the engine has no durable queue wired.
var ErrNoQueue = errors.New("engine: syncing isn't available on this server (no sync queue)")

// TriggerSync queues a sync of the connection now ("Sync now"). It returns
// the job — the connection's already-waiting one when there is one, pulled
// forward. A native connector whose provider isn't registered or
// implemented is refused here rather than failing later in the queue.
func (e *SyncEngine) TriggerSync(ctx context.Context, orgID, connectorID string) (*domain.SyncJob, error) {
	return e.Enqueue(ctx, EnqueueRequest{OrgID: orgID, ConnectorID: connectorID, Trigger: domain.TriggerManual})
}

// Enqueue adds a sync job for a connection to the queue.
func (e *SyncEngine) Enqueue(ctx context.Context, req EnqueueRequest) (*domain.SyncJob, error) {
	if e.queue == nil {
		return nil, ErrNoQueue
	}
	if e.repo != nil {
		if c, err := e.repo.GetConnector(ctx, req.OrgID, req.ConnectorID); err == nil {
			p, rerr := e.registry.Resolve(c.ProviderName)
			if rerr != nil {
				return nil, fmt.Errorf("engine: provider not registered: %w", rerr)
			}
			if !p.Manifest().Implemented {
				return nil, fmt.Errorf("engine: the %s connector is not yet implemented", c.ProviderName)
			}
		}
	}
	job, err := e.queue.Enqueue(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("engine: %w", err)
	}
	if req.Trigger == domain.TriggerManual {
		metrics.CountSyncEnqueued(string(req.Trigger), 1)
	}
	if req.Delay <= 0 && e.onEnqueue != nil {
		e.onEnqueue()
	}
	return job, nil
}

// Execute runs one batch of a claimed job: every object kind not yet done
// once, from its saved cursor. It persists the result through the queue
// (re-queue to continue or retry, or the final state) and returns what
// happened. On OutcomeInterrupted nothing final was written.
func (e *SyncEngine) Execute(ctx context.Context, job *domain.SyncJob) BatchOutcome {
	var proxy *ProxyBinding
	var cred *domain.ConnectorCredential
	connector, err := e.repo.GetConnector(ctx, job.OrgID, job.ConnectorID)
	if err != nil {
		nativeErr := err
		if e.binder != nil {
			if proxy, err = e.binder.Bind(ctx, job.OrgID, job.ConnectorID); err != nil {
				// Nango unreachable is worth a retry; an unusable connection is not.
				return e.setupFailed(ctx, job, nil, fmt.Errorf("load the connection: %w", err), classifySetup(err))
			}
		}
		if proxy == nil {
			return e.setupFailed(ctx, job, nil, fmt.Errorf("connector not found: %w", nativeErr), domain.ErrPermanent)
		}
		connector = proxy.Connector
	}
	if ctx.Err() != nil {
		return OutcomeInterrupted
	}

	provider, err := e.registry.Resolve(connector.ProviderName)
	if err != nil {
		return e.setupFailed(ctx, job, connector, fmt.Errorf("provider not registered: %w", err), domain.ErrPermanent)
	}
	if proxy == nil {
		if cred, err = e.repo.GetCredential(ctx, connector.ID); err != nil {
			if ctx.Err() != nil {
				return OutcomeInterrupted
			}
			return e.setupFailed(ctx, job, connector, fmt.Errorf("no usable credentials — reconnect the source: %w", err), domain.ErrAuth)
		}
	} else if _, ok := provider.(proxied); !ok {
		return e.setupFailed(ctx, job, connector, fmt.Errorf("%s can't sync through a Nango connection yet", connector.ProviderName), domain.ErrPermanent)
	}

	cfg, err := e.repo.GetConfiguration(ctx, connector.ID)
	if err != nil || cfg == nil {
		cfg = &domain.ConnectorConfiguration{ConnectorID: connector.ID, Config: map[string]interface{}{}}
	}
	if cfg.Config == nil {
		cfg.Config = map[string]interface{}{}
	}
	if proxy != nil {
		for k, v := range proxy.Defaults {
			if _, set := cfg.Config[k]; !set {
				cfg.Config[k] = v
			}
		}
	}
	if job.Batches == 0 && e.meter != nil {
		e.meter.Record(ctx, job.OrgID, "connector_sync", 1)
	}
	return e.runSync(ctx, job, connector, provider, cred, cfg, proxy)
}

// classifySetup sorts a failure to load/bind a connection.
func classifySetup(err error) domain.ErrorClass {
	class, _ := domain.Classify(err)
	if class == domain.ErrTransient && !isNetworkish(err) {
		// An unclassified setup error (bad configuration, unusable
		// connection) won't fix itself between attempts.
		var he *domain.HTTPError
		if !errors.As(err, &he) {
			return domain.ErrPermanent
		}
	}
	return class
}

// isNetworkish: a network/timeout error (worth a retry).
func isNetworkish(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne interface{ Timeout() bool }
	if errors.As(err, &ne) {
		return true
	}
	msg := strings.ToLower(err.Error())
	for _, s := range []string{"connection refused", "connection reset", "no such host", "eof", "timeout", "tls handshake", "broken pipe"} {
		if strings.Contains(msg, s) {
			return true
		}
	}
	return false
}

// setupFailed handles a failure before any object kind ran.
func (e *SyncEngine) setupFailed(ctx context.Context, job *domain.SyncJob, connector *domain.Connector, err error, class domain.ErrorClass) BatchOutcome {
	if ctx.Err() != nil {
		return OutcomeInterrupted
	}
	provider := job.Provider
	if connector != nil {
		provider = connector.ProviderName
	}
	metrics.CountSyncFailure(provider, "setup", string(class))
	if class == domain.ErrTransient && !e.attemptsExhausted(job) {
		return e.retryLater(ctx, job, e.now().Add(retryDelay(job.Attempts)), false, err)
	}
	connectorID, orgID := job.ConnectorID, job.OrgID
	e.failJob(ctx, job, connectorID, orgID, err, class == domain.ErrAuth)
	return OutcomeFinished
}

// runSync runs one batch of a job against a resolved provider.
func (e *SyncEngine) runSync(
	ctx context.Context,
	job *domain.SyncJob,
	connector *domain.Connector,
	provider domain.ConnectorProvider,
	cred *domain.ConnectorCredential,
	cfg *domain.ConnectorConfiguration,
	proxy *ProxyBinding,
) (outcome BatchOutcome) {
	// A provider bug must fail its job, not crash the process (this runs on
	// a worker goroutine, where a panic would take the whole API down).
	defer func() {
		if r := recover(); r != nil {
			e.log.ErrorContext(ctx, "sync panicked", "connector_id", connector.ID, "provider", connector.ProviderName, "panic", r)
			e.failJob(ctx, job, connector.ID, connector.OrgID, fmt.Errorf("the %s connector hit an internal error", connector.ProviderName), false)
			outcome = OutcomeFinished
		}
	}()
	started := e.now()
	job.State = domain.SyncJobRunning
	if job.StartedAt == nil {
		job.StartedAt = &started
	}
	if job.Provider == "" {
		job.Provider = connector.ProviderName
	}
	e.saveProgress(ctx, job)
	_ = e.repo.UpdateConnectorState(ctx, connector.ID, domain.StateSyncing)
	if job.Batches == 0 {
		e.publish(Event{Type: EventConnectorStarted, ConnectorID: connector.ID, OrgID: connector.OrgID,
			Payload: map[string]interface{}{"job_id": job.ID}})
	}

	if err := provider.Initialize(ctx, cfg); err != nil {
		return e.setupFailed(ctx, job, connector, err, classifySetup(err))
	}
	if proxy != nil {
		// Nango holds (and refreshes) the credentials; the provider calls
		// its API through the proxy client.
		if err := provider.(proxied).UseProxy(proxy.Client, proxy.Options); err != nil {
			return e.setupFailed(ctx, job, connector, err, domain.ErrPermanent)
		}
	} else if err := provider.Authenticate(ctx, cred); err != nil {
		class := classifySetup(err)
		if class == domain.ErrPermanent && errors.Is(err, domain.ErrCredentialExpired) {
			class = domain.ErrAuth
		}
		return e.setupFailed(ctx, job, connector, err, class)
	}

	caps := provider.Capabilities()

	// OAuth access tokens (Microsoft Graph, Salesforce) commonly expire
	// within the hour. A single refresh-and-retry per batch handles that
	// without burning retries on a request that cannot succeed until the
	// token is refreshed.
	refreshedThisRun := false

	var (
		more          bool      // some kind has more pages (backfill)
		progressed    bool      // some kind made progress this batch
		transientLeft bool      // some kind failed transiently and isn't done
		deferUntil    time.Time // rate limited: not before
		budgetUntil   time.Time // out of request budget: not before
		authFailed    bool
	)
	objectTypes := e.resolveObjectTypes(caps)
	job.Batches++
	for _, objType := range objectTypes {
		kp := job.Kind(objType)
		if kp.Done {
			continue // finished in an earlier batch of this job
		}
		if authFailed || !deferUntil.IsZero() || !budgetUntil.IsZero() {
			break // the credential is refused / the API asked us to wait
		}
		// Book the call before making it. Being refused here is cheaper than
		// being refused by the provider: the request that would have failed is
		// never sent, and the retry attempt it would have burned is not spent
		// (see the deferral below, which resets the attempt count).
		if e.budget != nil {
			if wait := e.budget.Reserve(ctx, connector.ProviderName, connector.OrgID); wait > 0 {
				if ctx.Err() != nil {
					return OutcomeInterrupted
				}
				if wait <= maxInlineRetryAfter {
					// A short hop: waiting it out here is cheaper than a queue
					// round trip.
					if err := e.sleep(ctx, wait); err != nil {
						return OutcomeInterrupted
					}
				} else {
					budgetUntil = e.now().Add(wait)
					e.appendLog(ctx, job.ID, connector.ID, "info",
						fmt.Sprintf("[%s] waiting for the %s request budget; resuming at %s",
							objType, connector.ProviderName, budgetUntil.UTC().Format(time.RFC3339)))
					break
				}
			}
		}
		// GetCheckpoint returns a NON-nil zero-value struct alongside its
		// error on first sync (no row yet) — checking only for nil left
		// ConnectorID empty, which made every SaveCheckpoint below fail on
		// the uuid column and silently disabled incremental sync.
		cp, cpErr := e.repo.GetCheckpoint(ctx, connector.ID, objType)
		if ctx.Err() != nil {
			// A cancelled context is the run being shut down, and the read
			// above fails exactly like "no row yet" does. Left to fall through,
			// that reconciliation hands the provider an *empty* checkpoint — a
			// full re-pull of the object — on a connection nothing can be
			// written back over. The budget check above guards against this;
			// the checkpoint read needs the same guard, or a graceful shutdown
			// mid-run costs a re-sync of page one.
			return OutcomeInterrupted
		}
		if cpErr != nil || cp == nil || cp.ConnectorID == "" {
			cp = &domain.SyncCheckpoint{ConnectorID: connector.ID, ObjectType: objType}
		}
		before := cp.CheckpointValue

		result, err := e.syncObjectWithRetry(ctx, job, provider, objType, cp)
		if err != nil && errors.Is(err, domain.ErrCredentialExpired) && !refreshedThisRun && proxy == nil {
			refreshedThisRun = true
			if refreshedCred, rerr := provider.RefreshCredentials(ctx, cred); rerr == nil && refreshedCred != nil {
				cred = refreshedCred
				if serr := e.repo.SaveCredential(ctx, cred); serr != nil {
					e.log.WarnContext(ctx, "refreshed credential could not be persisted — will need to re-refresh next run",
						"connector_id", connector.ID, "error", serr)
				}
				if aerr := provider.Authenticate(ctx, cred); aerr == nil {
					result, err = e.syncObjectWithRetry(ctx, job, provider, objType, cp)
				}
			} else {
				e.log.WarnContext(ctx, "credential refresh failed", "connector_id", connector.ID, "error", rerr)
			}
		}
		if err != nil {
			if ctx.Err() != nil {
				return OutcomeInterrupted
			}
			class, retryAfter := domain.Classify(err)
			metrics.CountSyncFailure(connector.ProviderName, objType, string(class))
			kp.Error, kp.ErrorClass = truncateErr(err), string(class)
			e.appendLog(ctx, job.ID, connector.ID, "error", fmt.Sprintf("[%s] sync failed (%s): %v", objType, class, err))
			switch class {
			case domain.ErrAuth:
				kp.Done = true
				authFailed = true
			case domain.ErrPermanent:
				kp.Done = true // not retried: nothing about the request changes
			case domain.ErrRateLimited:
				if retryAfter <= 0 {
					retryAfter = defaultRateLimitDelay
				}
				deferUntil = e.now().Add(retryAfter)
			default:
				transientLeft = true
			}
			e.saveProgress(ctx, job)
			continue
		}

		// ItemsTotal already excludes skipped items — subtracting ItemsSkipped
		// again drove the counter negative on providers that filter results.
		job.ItemsProcessed += result.ItemsTotal
		job.APICallsCount++
		kp.Items += result.ItemsTotal
		kp.Batches++
		kp.Error, kp.ErrorClass = "", ""

		// Feed synced content into the ingestion pipeline so it becomes
		// documents → evidence → extraction jobs → knowledge graph.
		if ingested, failed := e.ingestResult(ctx, connector, result); ingested+failed > 0 {
			job.ItemsFailed += failed
			kp.Failed += failed
			e.appendLog(ctx, job.ID, connector.ID, "info",
				fmt.Sprintf("[%s] ingested %d items into pipeline (%d failed)", objType, ingested, failed))
		}

		// A truncated listing means reconciliation was skipped: say so out
		// loud. Silence here is how a source larger than a provider's
		// enumeration cap (or one whose listing call failed) quietly stopped
		// propagating deletions.
		if result.ListingTruncated {
			e.log.WarnContext(ctx, "delete reconciliation skipped: the source listing was truncated",
				"connector_id", connector.ID, "provider", connector.ProviderName, "object_type", objType)
			e.appendLog(ctx, job.ID, connector.ID, "warn",
				fmt.Sprintf("[%s] the source listing was truncated; deletions beyond it are not reconciled for this run", objType))
		}

		// Persist the new checkpoint. A failed save must be loud: without a
		// checkpoint every future sync silently degrades to a full re-pull.
		if result.NewCheckpoint != "" {
			cp.CheckpointValue = result.NewCheckpoint
			cp.UpdatedAt = e.now()
			if err := e.repo.SaveCheckpoint(ctx, cp); err != nil {
				e.log.ErrorContext(ctx, "checkpoint save failed — incremental sync degraded to full re-pull",
					"connector_id", connector.ID, "object_type", objType, "error", err)
				e.appendLog(ctx, job.ID, connector.ID, "error",
					fmt.Sprintf("[%s] checkpoint save failed: %v", objType, err))
			}
			e.publish(Event{
				Type:        EventCheckpointUpdated,
				ConnectorID: connector.ID,
				OrgID:       connector.OrgID,
				Payload:     map[string]interface{}{"object_type": objType, "checkpoint": result.NewCheckpoint},
			})
		}
		progressed = true

		// Backfill: another batch only when the provider says there is more
		// AND its cursor moved (a cursor that doesn't move would loop).
		switch {
		case result.HasMore && result.NewCheckpoint != "" && result.NewCheckpoint != before:
			more = true
			e.appendLog(ctx, job.ID, connector.ID, "info",
				fmt.Sprintf("[%s] synced %d items; more to fetch (batch %d)", objType, result.ItemsTotal, kp.Batches))
		case result.HasMore:
			kp.Done = true
			e.log.WarnContext(ctx, "provider reported more items but its cursor did not move; stopping this kind",
				"connector_id", connector.ID, "provider", connector.ProviderName, "object_type", objType)
			e.appendLog(ctx, job.ID, connector.ID, "warn",
				fmt.Sprintf("[%s] synced %d items; the source reported more but its cursor did not advance", objType, result.ItemsTotal))
		default:
			kp.Done = true
			e.appendLog(ctx, job.ID, connector.ID, "info",
				fmt.Sprintf("[%s] synced %d items", objType, result.ItemsTotal))
		}
		e.saveProgress(ctx, job)
	}
	if ctx.Err() != nil {
		return OutcomeInterrupted
	}
	if !authFailed && progressed {
		e.recordRoutes(ctx, provider, connector)
	}

	switch {
	case authFailed:
		// Revoked or expired for good: the connection needs a person.
		e.failJob(ctx, job, connector.ID, connector.OrgID,
			fmt.Errorf("%s: sign-in expired or access revoked — reconnect the source", connector.ProviderName), true)
		return OutcomeFinished
	case !budgetUntil.IsZero():
		// Deferred with progressed=true: running out of our own request budget
		// is not a failure of the job, and must not consume one of its
		// attempts. Counting it as one would fail a connection outright for
		// being scheduled at a busy moment — a sync lost to our own throttling.
		return e.retryLater(ctx, job, budgetUntil, true, nil)
	case !deferUntil.IsZero() && !e.attemptsExhausted(job):
		return e.retryLater(ctx, job, deferUntil, progressed, nil)
	case transientLeft && !e.attemptsExhausted(job):
		return e.retryLater(ctx, job, e.now().Add(retryDelay(job.Attempts)), progressed, nil)
	case more && job.Batches < e.maxBatches && e.queue != nil:
		return e.retryLater(ctx, job, e.now(), true, nil)
	}
	if more {
		e.appendLog(ctx, job.ID, connector.ID, "warn",
			fmt.Sprintf("stopped after %d batches; the next sync continues from the saved cursor", job.Batches))
	}
	e.finish(ctx, job, connector, started)
	return OutcomeFinished
}

// recordRoutes stores the webhook routes a provider learned for its
// connection (best effort).
func (e *SyncEngine) recordRoutes(ctx context.Context, provider domain.ConnectorProvider, connector *domain.Connector) {
	wr, ok := provider.(WebhookRouted)
	if !ok || e.routes == nil {
		return
	}
	keys := wr.WebhookRouteKeys()
	if len(keys) == 0 {
		return
	}
	if err := e.routes.SaveRoutes(ctx, wr.WebhookProvider(), connector.OrgID, connector.ID, keys); err != nil {
		e.log.WarnContext(ctx, "webhook routes not saved", "connector_id", connector.ID, "error", err)
	}
}

// attemptsExhausted: the job used its last attempt (no queue → no durable
// retries).
func (e *SyncEngine) attemptsExhausted(job *domain.SyncJob) bool {
	if e.queue == nil || job.MaxAttempts <= 0 {
		return true
	}
	return job.Attempts >= job.MaxAttempts
}

// retryLater puts the job back in the queue to run at `at`.
func (e *SyncEngine) retryLater(ctx context.Context, job *domain.SyncJob, at time.Time, progressed bool, cause error) BatchOutcome {
	if cause != nil {
		msg := truncateErr(cause)
		job.ErrorMessage = &msg
	}
	job.FillErrorsByKind()
	job.State = domain.SyncJobQueued
	job.NextAttemptAt = &at
	// The batch's own context may be ending (timeout): the hand-back must
	// still land. The lease guard refuses it if the job isn't ours.
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
	defer cancel()
	if err := e.queue.Requeue(wctx, job, at, progressed); err != nil {
		e.log.WarnContext(ctx, "sync job could not be re-queued", "job_id", job.ID, "error", err)
	}
	if !at.After(e.now()) {
		return OutcomeContinue
	}
	return OutcomeRetry
}

// finish records a batch that ended the job: Completed, PartiallyFailed or
// Failed from the per-kind summary.
func (e *SyncEngine) finish(ctx context.Context, job *domain.SyncJob, connector *domain.Connector, started time.Time) {
	finished := e.now()
	job.FinishedAt = &finished
	job.NextAttemptAt = nil
	// A kind still not done here ran out of attempts.
	failedKinds, total := 0, 0
	var reasons []string
	kinds := make([]string, 0, len(job.Kinds))
	for k := range job.Kinds {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, k := range kinds {
		p := job.Kinds[k]
		total++
		if p.Error != "" {
			p.Done = true
			failedKinds++
			reasons = append(reasons, fmt.Sprintf("%s: %s", k, p.Error))
		}
	}
	job.FillErrorsByKind()
	switch {
	case failedKinds == 0 && job.ItemsFailed == 0:
		job.State = domain.SyncJobCompleted
		job.ErrorMessage = nil
	case failedKinds > 0 && failedKinds == total:
		job.State = domain.SyncJobFailed
		msg := strings.Join(reasons, "; ")
		job.ErrorMessage = &msg
	default:
		job.State = domain.SyncJobPartiallyFailed
		parts := reasons
		if job.ItemsFailed > 0 {
			parts = append(parts, fmt.Sprintf("%d item(s) could not be added", job.ItemsFailed))
		}
		msg := strings.Join(parts, "; ")
		job.ErrorMessage = &msg
	}
	e.persistFinal(ctx, job)
	metrics.CountSyncJobFinished(connector.ProviderName, string(job.State))

	if job.State == domain.SyncJobFailed {
		_ = e.repo.UpdateConnectorState(ctx, connector.ID, domain.StateError)
		_ = e.repo.SaveHealth(ctx, &domain.ConnectorHealth{ConnectorID: connector.ID, LastFailedSync: &finished, UpdatedAt: finished})
		e.publish(Event{Type: EventConnectorFailed, ConnectorID: connector.ID, OrgID: connector.OrgID,
			Payload: map[string]interface{}{"job_id": job.ID, "error": *job.ErrorMessage}})
		e.log.ErrorContext(ctx, "sync failed", "connector_id", connector.ID, "error", *job.ErrorMessage)
		return
	}
	_ = e.repo.UpdateConnectorState(ctx, connector.ID, domain.StateHealthy)
	from := started
	if job.StartedAt != nil {
		from = *job.StartedAt
	}
	_ = e.repo.SaveHealth(ctx, &domain.ConnectorHealth{
		ConnectorID:       connector.ID,
		LastSuccessSync:   &finished,
		AverageDurationMS: int(finished.Sub(from).Milliseconds()),
		UpdatedAt:         finished,
	})
	e.publish(Event{
		Type:        EventSyncCompleted,
		ConnectorID: connector.ID,
		OrgID:       connector.OrgID,
		Payload:     map[string]interface{}{"job_id": job.ID, "items_processed": job.ItemsProcessed, "state": string(job.State)},
	})
	e.log.InfoContext(ctx, "sync finished", "connector_id", connector.ID, "state", job.State, "items", job.ItemsProcessed,
		"failed", job.ItemsFailed, "batches", job.Batches)
}

// persistFinal writes a final job state (through the queue when there is one,
// so the connection's schedule updates with it).
func (e *SyncEngine) persistFinal(ctx context.Context, job *domain.SyncJob) {
	if e.queue != nil {
		wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		if err := e.queue.Finish(wctx, job); err != nil {
			e.log.WarnContext(ctx, "sync job final state not saved", "job_id", job.ID, "error", err)
		}
		return
	}
	_ = e.repo.UpdateSyncJob(ctx, job)
}

// saveProgress checkpoints a running job.
func (e *SyncEngine) saveProgress(ctx context.Context, job *domain.SyncJob) {
	job.FillErrorsByKind()
	if e.queue != nil {
		if err := e.queue.SaveProgress(ctx, job); err != nil && !errors.Is(err, context.Canceled) {
			e.log.WarnContext(ctx, "sync progress not saved", "job_id", job.ID, "error", err)
		}
		return
	}
	_ = e.repo.UpdateSyncJob(ctx, job)
}

func (e *SyncEngine) publish(ev Event) {
	if e.bus != nil {
		e.bus.Publish(ev)
	}
}

// truncateErr keeps stored error messages short.
func truncateErr(err error) string {
	s := err.Error()
	if len(s) > 500 {
		s = s[:500]
	}
	return s
}

// syncObjectWithRetry runs one object kind, retrying short transient blips
// in process (context-aware). Permanent, auth and long rate-limit failures
// return at once for the caller (and the durable queue) to handle.
func (e *SyncEngine) syncObjectWithRetry(
	ctx context.Context,
	job *domain.SyncJob,
	provider domain.ConnectorProvider,
	objectType string,
	checkpoint *domain.SyncCheckpoint,
) (*domain.SyncResult, error) {
	var lastErr error
	for attempt := 0; attempt < maxInlineAttempts; attempt++ {
		result, err := e.dispatchObjectSync(ctx, provider, objectType, checkpoint)
		if err == nil {
			return result, nil
		}
		if ctx.Err() != nil {
			return nil, err
		}
		if errors.Is(err, domain.ErrCredentialExpired) {
			// Not retryable by backoff — nothing changes about the request
			// until the credential is refreshed (runSync's refresh path).
			return nil, err
		}
		class, retryAfter := domain.Classify(err)
		lastErr = err
		var delay time.Duration
		switch class {
		case domain.ErrPermanent, domain.ErrAuth:
			return nil, err // M3 guard: never retry what can't change
		case domain.ErrRateLimited:
			if retryAfter <= 0 || retryAfter > maxInlineRetryAfter {
				return nil, err // defer the job instead of holding a worker
			}
			delay = retryAfter
		default:
			delay = backoffWithJitter(attempt + 1)
			if retryAfter > delay {
				delay = retryAfter
			}
		}
		if attempt == maxInlineAttempts-1 {
			break
		}
		e.log.WarnContext(ctx, "sync attempt failed, retrying", "object_type", objectType, "attempt", attempt+1, "class", class, "error", err)
		job.RetryCount++
		if serr := e.sleep(ctx, delay); serr != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("sync failed after %d attempts: %w", maxInlineAttempts, lastErr)
}

// failJob records a job that failed outright (before or instead of the
// per-kind summary): Failed, the connection in Error — or Expired when its
// sign-in must be renewed — and a failure event.
func (e *SyncEngine) failJob(ctx context.Context, job *domain.SyncJob, connectorID, orgID string, err error, needsReauth bool) {
	now := e.now()
	msg := truncateErr(err)
	job.State = domain.SyncJobFailed
	job.FinishedAt = &now
	job.NextAttemptAt = nil
	job.ErrorMessage = &msg
	job.FillErrorsByKind()
	e.persistFinal(ctx, job)
	metrics.CountSyncJobFinished(job.Provider, string(job.State))
	state := domain.StateError
	if needsReauth {
		state = domain.StateExpired
	}
	if e.repo != nil {
		_ = e.repo.UpdateConnectorState(ctx, connectorID, state)
		_ = e.repo.SaveHealth(ctx, &domain.ConnectorHealth{ConnectorID: connectorID, LastFailedSync: &now, UpdatedAt: now})
	}
	e.publish(Event{
		Type:        EventConnectorFailed,
		ConnectorID: connectorID,
		OrgID:       orgID,
		Payload:     map[string]interface{}{"job_id": job.ID, "error": msg, "needs_reauth": needsReauth},
	})
	e.log.ErrorContext(ctx, "sync failed", "connector_id", connectorID, "error", err, "needs_reauth", needsReauth)
}

// appendLog writes a timestamped log message into the sync log table.
func (e *SyncEngine) appendLog(ctx context.Context, jobID, connectorID, level, msg string) {
	if e.repo == nil {
		return
	}
	log := &domain.SyncLog{
		ID:          uuid.NewString(),
		JobID:       &jobID,
		ConnectorID: connectorID,
		LogLevel:    level,
		Message:     msg,
		CreatedAt:   e.now(),
	}
	_ = e.repo.AppendSyncLog(ctx, log)
}

// backoffWithJitter computes an exponential in-process delay with jitter.
func backoffWithJitter(attempt int) time.Duration {
	exp := math.Pow(2, float64(attempt))
	d := time.Duration(float64(baseBackoffMS)*exp) * time.Millisecond
	if d > maxInlineBackoff {
		d = maxInlineBackoff
	}
	return d + time.Duration(rand.Float64()*float64(d)*0.2) // #nosec G404 -- non-cryptographic jitter/mock randomness; not a security decision
}

// retryDelay is the durable backoff before re-running a job after its
// attempt-th failed attempt.
func retryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	d := baseRetryDelay << (attempt - 1)
	if d <= 0 || d > maxRetryDelay {
		d = maxRetryDelay
	}
	return d + time.Duration(rand.Float64()*float64(d)*0.2) // #nosec G404 -- non-cryptographic jitter/mock randomness; not a security decision
}

// RetryDelay exposes the durable backoff (worker pool, tests).
func RetryDelay(attempt int) time.Duration { return retryDelay(attempt) }

// sleepCtx waits d or until ctx ends.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
