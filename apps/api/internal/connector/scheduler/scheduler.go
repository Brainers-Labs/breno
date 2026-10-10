package scheduler

import (
	"context"
	"log/slog"
	"time"

	"company-brain/api/internal/connector/domain"
	"company-brain/api/internal/observability/metrics"
)

// DueConnector is a connector whose sync policy says it should sync now.
type DueConnector struct {
	ID, OrgID string
}

// Queue is the durable sync queue as the scheduler drives it
// (infrastructure.PGQueue).
type Queue interface {
	// EnqueueDue enqueues due connections (idempotent, safe on every
	// replica at once) and returns how many it enqueued.
	EnqueueDue(ctx context.Context, now time.Time, limit int) (int, error)
	// Reap re-queues (or fails) running jobs whose lease lapsed.
	Reap(ctx context.Context, limit int) (int, error)
	// Depth counts due, deferred and running jobs.
	Depth(ctx context.Context) (due, deferred, running int, err error)
	// Sweep deletes old sync logs and finished jobs.
	Sweep(ctx context.Context, logAge, jobAge time.Duration) (logs, jobs int64, err error)
}

// Config tunes the scheduler.
type Config struct {
	// Every is the tick interval (default 15s).
	Every time.Duration
	// BatchLimit caps connections enqueued per tick (default 500).
	BatchLimit int
	// LogRetention / JobRetention: sync logs and finished jobs older than
	// this are deleted (defaults 30 and 90 days; 0 keeps them).
	LogRetention, JobRetention time.Duration
	// SweepEvery is how often retention runs (default 1h).
	SweepEvery time.Duration
}

func (c Config) withDefaults() Config {
	if c.Every <= 0 {
		c.Every = 15 * time.Second
	}
	if c.BatchLimit <= 0 {
		c.BatchLimit = 500
	}
	if c.SweepEvery <= 0 {
		c.SweepEvery = time.Hour
	}
	return c
}

// Scheduler keeps the sync queue moving. Every tick, on every replica (no
// leader needed — the database serializes and dedupes), it enqueues the
// connections that are due, re-queues jobs whose worker died (lapsed
// leases), and reports the queue depth; hourly it applies log/job retention.
// The workers (application.WorkerPool) run what it enqueues.
type Scheduler struct {
	queue     Queue
	cfg       Config
	log       *slog.Logger
	quit      chan struct{}
	wake      func()
	lastSweep time.Time
}

// NewScheduler creates the connector sync scheduler.
func NewScheduler(queue Queue, cfg Config, log *slog.Logger) *Scheduler {
	return &Scheduler{queue: queue, cfg: cfg.withDefaults(), log: log, quit: make(chan struct{})}
}

// OnEnqueued is called after a tick enqueued work (wakes the local workers).
func (s *Scheduler) OnEnqueued(fn func()) { s.wake = fn }

// Start runs the scheduler loop in the background.
func (s *Scheduler) Start(ctx context.Context) {
	go s.loop(ctx)
	s.log.Info("connector scheduler started", "every", s.cfg.Every)
}

// Stop signals the scheduler loop to terminate.
func (s *Scheduler) Stop() {
	select {
	case <-s.quit:
	default:
		close(s.quit)
	}
}

func (s *Scheduler) loop(ctx context.Context) {
	ticker := time.NewTicker(s.cfg.Every)
	defer ticker.Stop()
	s.Tick(ctx, time.Now())
	for {
		select {
		case <-s.quit:
			s.log.Info("connector scheduler stopped")
			return
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.Tick(ctx, now)
		}
	}
}

// Tick runs one scheduler pass and returns how many jobs it enqueued.
func (s *Scheduler) Tick(ctx context.Context, now time.Time) int {
	if n, err := s.queue.Reap(ctx, 200); err != nil {
		s.log.Error("scheduler: reaping lapsed sync leases failed", "error", err)
	} else if n > 0 {
		metrics.CountSyncLeasesReaped(n)
		s.log.Warn("scheduler: re-queued sync jobs whose worker stopped", "jobs", n)
	}
	enqueued, err := s.queue.EnqueueDue(ctx, now, s.cfg.BatchLimit)
	if err != nil {
		s.log.Error("scheduler: enqueue due connections failed", "error", err)
	} else if enqueued > 0 {
		metrics.CountSyncEnqueued(string(domain.TriggerSchedule), enqueued)
		if s.wake != nil {
			s.wake()
		}
	}
	if due, deferred, running, err := s.queue.Depth(ctx); err == nil {
		metrics.SetSyncQueueDepth("due", due)
		metrics.SetSyncQueueDepth("deferred", deferred)
		metrics.SetSyncQueueDepth("running", running)
	}
	if (s.cfg.LogRetention > 0 || s.cfg.JobRetention > 0) && now.Sub(s.lastSweep) >= s.cfg.SweepEvery {
		s.lastSweep = now
		logs, jobs, err := s.queue.Sweep(ctx, s.cfg.LogRetention, s.cfg.JobRetention)
		if err != nil {
			s.log.Warn("scheduler: sync retention sweep failed", "error", err)
		} else if logs+jobs > 0 {
			s.log.Info("scheduler: sync retention sweep", "logs_deleted", logs, "jobs_deleted", jobs)
		}
	}
	return enqueued
}

// PolicyInterval converts a SyncPolicy to a polling interval (0 = not
// scheduled: manual, webhook-only or disabled).
func PolicyInterval(policy domain.SyncPolicy) time.Duration {
	switch policy {
	case domain.SyncPolicyRealtime, domain.SyncPolicyEveryMin:
		return 1 * time.Minute
	case domain.SyncPolicyEveryHour:
		return 1 * time.Hour
	case domain.SyncPolicyEveryDay:
		return 24 * time.Hour
	default:
		return 0
	}
}
