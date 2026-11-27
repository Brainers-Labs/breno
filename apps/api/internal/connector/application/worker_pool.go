package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/observability/metrics"
	"company-brain/api/internal/observability/tracing"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// JobSource is the queue as the worker pool uses it.
type JobSource interface {
	// Claim takes the next runnable job under a lease, or (nil, nil).
	Claim(ctx context.Context, workerID string) (*domain.SyncJob, error)
	// RenewLease extends the lease; ErrLeaseLost when the job isn't ours.
	RenewLease(ctx context.Context, job *domain.SyncJob) error
	// Release gives a job back without counting the attempt (shutdown).
	Release(ctx context.Context, job *domain.SyncJob) error
}

// WorkerPoolConfig bounds the pool.
type WorkerPoolConfig struct {
	// Workers is how many jobs this replica runs at once (SYNC_WORKERS,
	// default 8).
	Workers int
	// JobTimeout bounds one claimed batch (SYNC_JOB_TIMEOUT, default 30m).
	JobTimeout time.Duration
	// PollInterval is how often an idle worker looks for work (default 2s);
	// Wake() nudges it sooner.
	PollInterval time.Duration
	// LeaseRenew is how often a running job's lease is renewed (default
	// 30s; must be well under the queue's lease).
	LeaseRenew time.Duration
	// ShutdownGrace is how long Stop waits for running jobs to wind down
	// and hand their leases back (default 10s).
	ShutdownGrace time.Duration
}

func (c WorkerPoolConfig) withDefaults() WorkerPoolConfig {
	if c.Workers <= 0 {
		c.Workers = 8
	}
	if c.JobTimeout <= 0 {
		c.JobTimeout = 30 * time.Minute
	}
	if c.PollInterval <= 0 {
		c.PollInterval = 2 * time.Second
	}
	if c.LeaseRenew <= 0 {
		c.LeaseRenew = 30 * time.Second
	}
	if c.ShutdownGrace <= 0 {
		c.ShutdownGrace = 10 * time.Second
	}
	return c
}

// WorkerPool runs queued sync jobs with a bounded number of workers. Every
// API replica runs one: claims are atomic in the database, so replicas
// share the queue without a leader. Each claimed batch runs under a timeout
// with its lease renewed; on shutdown, running jobs are cancelled and their
// leases handed back so another replica resumes them at once.
type WorkerPool struct {
	engine *SyncEngine
	src    JobSource
	cfg    WorkerPoolConfig
	log    *slog.Logger
	id     string

	wake   chan struct{}
	cancel context.CancelFunc
	wg     sync.WaitGroup
	mu     sync.Mutex
	runCtx context.Context
}

// NewWorkerPool creates a pool; Start runs it.
func NewWorkerPool(engine *SyncEngine, src JobSource, cfg WorkerPoolConfig, log *slog.Logger) *WorkerPool {
	host, _ := os.Hostname()
	return &WorkerPool{
		engine: engine, src: src, cfg: cfg.withDefaults(), log: log,
		id:   fmt.Sprintf("%s-%d-%s", host, os.Getpid(), uuid.NewString()[:8]),
		wake: make(chan struct{}, 1),
	}
}

// Config returns the effective configuration.
func (p *WorkerPool) Config() WorkerPoolConfig { return p.cfg }

// Start launches the workers. Stop (or cancelling ctx) ends them.
func (p *WorkerPool) Start(ctx context.Context) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cancel != nil {
		return
	}
	p.runCtx, p.cancel = context.WithCancel(ctx) // #nosec G118 -- cancel is stored and called by Stop
	for i := 0; i < p.cfg.Workers; i++ {
		p.wg.Add(1)
		go p.loop(fmt.Sprintf("%s-w%d", p.id, i))
	}
	p.log.Info("connector sync workers started", "workers", p.cfg.Workers, "job_timeout", p.cfg.JobTimeout)
}

// Stop cancels running jobs, hands their leases back and waits up to the
// grace period. Jobs not handed back in time are recovered by the reaper
// when their lease lapses.
func (p *WorkerPool) Stop() {
	p.mu.Lock()
	cancel := p.cancel
	p.mu.Unlock()
	if cancel == nil {
		return
	}
	cancel()
	done := make(chan struct{})
	go func() { p.wg.Wait(); close(done) }()
	select {
	case <-done:
		p.log.Info("connector sync workers stopped")
	case <-time.After(p.cfg.ShutdownGrace):
		p.log.Warn("connector sync workers did not stop in time; their leases will lapse and be reaped")
	}
}

// Wake nudges an idle worker to look for work now (after an enqueue).
func (p *WorkerPool) Wake() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *WorkerPool) loop(workerID string) {
	defer p.wg.Done()
	for {
		if p.runCtx.Err() != nil {
			return
		}
		job, err := p.src.Claim(p.runCtx, workerID)
		if err != nil && p.runCtx.Err() == nil {
			p.log.Warn("sync claim failed", "error", err)
		}
		if job == nil {
			select {
			case <-p.runCtx.Done():
				return
			case <-p.wake:
			case <-time.After(p.cfg.PollInterval):
			}
			continue
		}
		p.RunClaimed(p.runCtx, job)
		// More work may be waiting: look again at once.
	}
}

// RunClaimed runs one claimed job batch: lease renewal, timeout, and the
// handling of an interrupted batch (shutdown → release, timeout → retry or
// fail, lost lease → let go).
func (p *WorkerPool) RunClaimed(parent context.Context, job *domain.SyncJob) BatchOutcome {
	if job.NextAttemptAt != nil {
		metrics.ObserveSyncScheduleLag(string(job.Trigger), time.Since(*job.NextAttemptAt).Seconds())
	}
	metrics.AddSyncActiveWorkers(1)
	defer metrics.AddSyncActiveWorkers(-1)
	start := time.Now()

	ctx, cancel := context.WithTimeout(parent, p.cfg.JobTimeout)
	defer cancel()
	// Root span for this background sync batch: no HTTP request parents it, so
	// it starts its own trace; the org id is an attribute so a trace can be
	// filtered per workspace.
	ctx, span := tracing.Start(ctx, "connector.sync")
	span.SetAttributes(
		attribute.String("brainers.org_id", job.OrgID),
		attribute.String("brainers.connector_id", job.ConnectorID),
		attribute.String("brainers.provider", job.Provider),
	)
	defer span.End()
	var lost bool
	var lostMu sync.Mutex
	renewDone := make(chan struct{})
	go func() {
		defer close(renewDone)
		t := time.NewTicker(p.cfg.LeaseRenew)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				rctx, rcancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
				err := p.src.RenewLease(rctx, job)
				rcancel()
				if errors.Is(err, ErrLeaseLost) {
					lostMu.Lock()
					lost = true
					lostMu.Unlock()
					p.log.WarnContext(ctx, "sync lease lost; stopping the job here", "job_id", job.ID)
					cancel()
					return
				}
				if err != nil {
					p.log.WarnContext(ctx, "sync lease renewal failed", "job_id", job.ID, "error", err)
				}
			}
		}
	}()

	outcome := p.engine.Execute(ctx, job)
	timedOut := errors.Is(ctx.Err(), context.DeadlineExceeded)
	cancel()
	<-renewDone
	lostMu.Lock()
	leaseLost := lost
	lostMu.Unlock()

	if outcome == OutcomeInterrupted {
		bg, bgCancel := context.WithTimeout(context.WithoutCancel(parent), 10*time.Second)
		defer bgCancel()
		switch {
		case leaseLost:
			// Another worker owns it now (or the reaper re-queued it).
		case timedOut:
			outcome = p.engine.Interrupted(bg, job, fmt.Errorf("the sync batch timed out after %s", p.cfg.JobTimeout))
		default:
			if err := p.src.Release(bg, job); err != nil {
				p.log.WarnContext(ctx, "sync job not released; the reaper will recover it", "job_id", job.ID, "error", err)
			}
		}
	}
	label := string(outcome)
	if outcome == OutcomeFinished {
		label = map[domain.SyncJobState]string{
			domain.SyncJobCompleted: "completed", domain.SyncJobPartiallyFailed: "partially_failed",
		}[job.State]
		if label == "" {
			label = "failed"
		}
	}
	provider := job.Provider
	if provider == "" {
		provider = "unknown"
	}
	span.SetAttributes(
		attribute.String("brainers.sync_state", string(job.State)),
		attribute.String("brainers.sync_outcome", label),
	)
	if job.State == domain.SyncJobFailed {
		span.SetStatus(codes.Error, "sync job failed")
	}
	metrics.ObserveSyncBatch(provider, label, time.Since(start).Seconds())
	return outcome
}

// Interrupted handles a batch cut short by its timeout: retry later while
// attempts remain, otherwise fail the job.
func (e *SyncEngine) Interrupted(ctx context.Context, job *domain.SyncJob, cause error) BatchOutcome {
	metrics.CountSyncFailure(job.Provider, "timeout", string(domain.ErrTransient))
	if !e.attemptsExhausted(job) {
		return e.retryLater(ctx, job, e.now().Add(retryDelay(job.Attempts)), false, cause)
	}
	e.failJob(ctx, job, job.ConnectorID, job.OrgID, cause, false)
	return OutcomeFinished
}
