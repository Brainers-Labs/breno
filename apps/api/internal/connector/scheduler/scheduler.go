package scheduler

import (
	"context"
	"log/slog"
	"time"

	"company-brain/api/internal/cluster"
	"company-brain/api/internal/connector/domain"
)

// DueConnector is a connector whose sync policy says it should sync now.
type DueConnector struct {
	ID, OrgID string
}

// DueLister finds connectors due for a scheduled sync: enabled, with a
// polling policy, no sync in progress, and no sync started within the
// policy's interval. The database is the schedule, so every replica sees
// the same one and a restart loses nothing.
type DueLister interface {
	DueForSync(ctx context.Context, now time.Time) ([]DueConnector, error)
}

// Trigger starts a sync (the sync engine).
type Trigger interface {
	TriggerSync(ctx context.Context, orgID, connectorID string) (*domain.SyncJob, error)
}

// Scheduler fires scheduled connector syncs. It ticks every minute on the
// replica holding the connector-scheduler lock.
type Scheduler struct {
	engine Trigger
	due    DueLister
	log    *slog.Logger
	quit   chan struct{}
	leader *cluster.Leader
	every  time.Duration
}

// NewScheduler creates the connector sync scheduler.
func NewScheduler(engine Trigger, due DueLister, log *slog.Logger) *Scheduler {
	return &Scheduler{engine: engine, due: due, log: log, quit: make(chan struct{}), every: time.Minute}
}

// SetLeader enables cross-replica coordination so only the leader replica
// fires connector syncs (H2.6). Unset = single-replica, always runs.
func (s *Scheduler) SetLeader(l *cluster.Leader) { s.leader = l }

// Start runs the scheduler loop in the background.
func (s *Scheduler) Start(ctx context.Context) {
	go s.loop(ctx)
	s.log.Info("connector scheduler started")
}

// Stop signals the scheduler loop to terminate.
func (s *Scheduler) Stop() {
	close(s.quit)
}

func (s *Scheduler) loop(ctx context.Context) {
	ticker := time.NewTicker(s.every)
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
				s.leader.DoIfLeader(ctx, cluster.KeyConnectorSched, func() { s.Dispatch(ctx, now) })
			} else {
				s.Dispatch(ctx, now)
			}
		}
	}
}

// Dispatch starts a sync for every connector that is due. Each sync runs
// asynchronously in the engine; the sync job it records is what makes the
// connector not due again until its interval has passed.
func (s *Scheduler) Dispatch(ctx context.Context, now time.Time) int {
	due, err := s.due.DueForSync(ctx, now)
	if err != nil {
		s.log.Error("scheduler: list due connectors failed", "error", err)
		return 0
	}
	started := 0
	for _, c := range due {
		if _, err := s.engine.TriggerSync(ctx, c.OrgID, c.ID); err != nil {
			s.log.Error("scheduler: trigger sync failed", "connector_id", c.ID, "error", err)
			continue
		}
		started++
	}
	return started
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
