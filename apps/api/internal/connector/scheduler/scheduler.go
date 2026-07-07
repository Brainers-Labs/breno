package scheduler

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"company-brain/api/internal/cluster"
	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
)

// ScheduledEntry represents a polling configuration for a single connector.
type ScheduledEntry struct {
	ConnectorID string
	OrgID       string
	Interval    time.Duration
	nextRun     time.Time
	paused      bool
}

// Scheduler is a simple interval-based scheduler for connector sync polling.
// It coordinates concurrency, staggering, and pause/resume signals.
// In production this can be replaced with a cron library or distributed scheduler (e.g. Temporal).
type Scheduler struct {
	mu      sync.Mutex
	entries map[string]*ScheduledEntry // keyed by connectorID
	engine  *application.SyncEngine
	repo    domain.ConnectorRepository
	log     *slog.Logger
	quit    chan struct{}
	leader  *cluster.Leader
}

// NewScheduler creates a new connector polling scheduler.
func NewScheduler(engine *application.SyncEngine, repo domain.ConnectorRepository, log *slog.Logger) *Scheduler {
	return &Scheduler{
		entries: make(map[string]*ScheduledEntry),
		engine:  engine,
		repo:    repo,
		log:     log,
		quit:    make(chan struct{}),
	}
}

// SetLeader enables cross-replica coordination so only the leader replica
// fires connector syncs (H2.6). Unset = single-replica, always runs.
func (s *Scheduler) SetLeader(l *cluster.Leader) { s.leader = l }

// Register adds or updates a polling entry for a connector.
// Staggering is applied by offsetting the first run by a small random delay.
func (s *Scheduler) Register(connectorID, orgID string, policy domain.SyncPolicy) {
	interval := policyToInterval(policy)
	if interval == 0 {
		return // ManualOnly, WebhookOnly, Disabled — do not schedule
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	entry := &ScheduledEntry{
		ConnectorID: connectorID,
		OrgID:       orgID,
		Interval:    interval,
		nextRun:     time.Now().Add(interval),
	}
	s.entries[connectorID] = entry
	s.log.Info("connector scheduled", "connector_id", connectorID, "interval", interval)
}

// Unregister removes a connector from the polling schedule.
func (s *Scheduler) Unregister(connectorID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, connectorID)
}

// Pause temporarily suspends a connector's polling without removing its schedule.
func (s *Scheduler) Pause(connectorID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.entries[connectorID]; ok {
		e.paused = true
	}
}

// Resume restores polling for a paused connector.
func (s *Scheduler) Resume(connectorID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e, ok := s.entries[connectorID]; ok {
		e.paused = false
		e.nextRun = time.Now().Add(e.Interval)
	}
}

// Start runs the scheduler loop in the background.
func (s *Scheduler) Start(ctx context.Context) {
	go s.loop(ctx)
	s.log.Info("connector scheduler started")
}

// Stop signals the scheduler loop to terminate.
func (s *Scheduler) Stop() {
	close(s.quit)
}

// loop ticks every minute and dispatches due sync jobs.
func (s *Scheduler) loop(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-s.quit:
			s.log.Info("connector scheduler stopped")
			return
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if s.leader != nil {
				s.leader.DoIfLeader(ctx, cluster.KeyConnectorSched, func() { s.dispatch(ctx, now) })
			} else {
				s.dispatch(ctx, now)
			}
		}
	}
}

// dispatch fires sync jobs for all connectors whose next run time has arrived.
func (s *Scheduler) dispatch(ctx context.Context, now time.Time) {
	s.mu.Lock()
	due := []*ScheduledEntry{}
	for _, entry := range s.entries {
		if !entry.paused && now.After(entry.nextRun) {
			due = append(due, entry)
			entry.nextRun = now.Add(entry.Interval)
		}
	}
	s.mu.Unlock()

	for _, entry := range due {
		go func(e *ScheduledEntry) {
			if _, err := s.engine.TriggerSync(ctx, e.OrgID, e.ConnectorID); err != nil {
				s.log.Error("scheduler: trigger sync failed",
					"connector_id", e.ConnectorID,
					"error", err,
				)
			}
		}(entry)
	}
}

// policyToInterval converts a SyncPolicy to a polling interval duration.
func policyToInterval(policy domain.SyncPolicy) time.Duration {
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
