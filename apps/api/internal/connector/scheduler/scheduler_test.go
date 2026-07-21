package scheduler

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"company-brain/api/internal/connector/application"
	"company-brain/api/internal/connector/domain"
)

// minimalErrRepo answers every read with a clean error — enough to let a
// dispatched TriggerSync fail quickly and safely (logged, not propagated)
// instead of panicking on a nil dependency inside the scheduler's fired
// goroutine.
type minimalErrRepo struct{ domain.ConnectorRepository }

func (minimalErrRepo) GetConnector(context.Context, string, string) (*domain.Connector, error) {
	return nil, errSchedTest
}

var errSchedTest = &schedTestErr{}

type schedTestErr struct{}

func (*schedTestErr) Error() string { return "not found" }

func newTestScheduler() *Scheduler {
	engine := application.NewSyncEngine(application.NewConnectorRegistry(), minimalErrRepo{}, nil, slog.Default())
	return NewScheduler(engine, minimalErrRepo{}, slog.Default())
}

func TestPolicyToInterval(t *testing.T) {
	cases := []struct {
		policy domain.SyncPolicy
		want   time.Duration
	}{
		{domain.SyncPolicyRealtime, time.Minute},
		{domain.SyncPolicyEveryMin, time.Minute},
		{domain.SyncPolicyEveryHour, time.Hour},
		{domain.SyncPolicyEveryDay, 24 * time.Hour},
		{domain.SyncPolicy("manual_only"), 0},
		{domain.SyncPolicy("webhook_only"), 0},
		{domain.SyncPolicy("disabled"), 0},
		{domain.SyncPolicy("unknown-garbage"), 0},
	}
	for _, c := range cases {
		if got := policyToInterval(c.policy); got != c.want {
			t.Errorf("policyToInterval(%q) = %v, want %v", c.policy, got, c.want)
		}
	}
}

func TestScheduler_Register_SkipsNonPollingPolicies(t *testing.T) {
	s := newTestScheduler()
	s.Register("conn-1", "org-1", domain.SyncPolicy("manual_only"))

	if _, ok := s.entries["conn-1"]; ok {
		t.Error("a manual-only policy should never be scheduled")
	}
}

func TestScheduler_Register_SchedulesPollingPolicies(t *testing.T) {
	s := newTestScheduler()
	s.Register("conn-1", "org-1", domain.SyncPolicyEveryHour)

	e, ok := s.entries["conn-1"]
	if !ok {
		t.Fatal("expected the connector to be scheduled")
	}
	if e.Interval != time.Hour {
		t.Errorf("Interval = %v, want 1h", e.Interval)
	}
	if e.OrgID != "org-1" {
		t.Errorf("OrgID = %q, want org-1", e.OrgID)
	}
}

func TestScheduler_Unregister_RemovesEntry(t *testing.T) {
	s := newTestScheduler()
	s.Register("conn-1", "org-1", domain.SyncPolicyEveryHour)
	s.Unregister("conn-1")

	if _, ok := s.entries["conn-1"]; ok {
		t.Error("expected the entry to be removed")
	}
}

func TestScheduler_PauseAndResume(t *testing.T) {
	s := newTestScheduler()
	s.Register("conn-1", "org-1", domain.SyncPolicyEveryHour)

	s.Pause("conn-1")
	if !s.entries["conn-1"].paused {
		t.Error("expected the entry to be paused")
	}

	s.Resume("conn-1")
	if s.entries["conn-1"].paused {
		t.Error("expected the entry to be resumed (not paused)")
	}
	if !s.entries["conn-1"].nextRun.After(time.Now()) {
		t.Error("expected Resume to push nextRun back out into the future")
	}
}

func TestScheduler_PauseUnregisteredConnectorIsNoop(t *testing.T) {
	s := newTestScheduler()
	// Must not panic on an id that was never registered.
	s.Pause("ghost")
	s.Resume("ghost")
}

func TestScheduler_Dispatch_SkipsPausedAndNotYetDueEntries(t *testing.T) {
	s := newTestScheduler()
	s.Register("due", "org-1", domain.SyncPolicyEveryHour)
	s.Register("not-due", "org-1", domain.SyncPolicyEveryHour)
	s.Register("paused-but-due", "org-1", domain.SyncPolicyEveryHour)

	now := time.Now()
	s.entries["due"].nextRun = now.Add(-time.Minute)  // already due
	s.entries["not-due"].nextRun = now.Add(time.Hour) // far in the future
	s.entries["paused-but-due"].nextRun = now.Add(-time.Minute)
	s.entries["paused-but-due"].paused = true

	s.dispatch(context.Background(), now)

	if !s.entries["due"].nextRun.After(now) {
		t.Error("a due, unpaused entry should have its nextRun advanced")
	}
	if s.entries["not-due"].nextRun.Before(now.Add(30 * time.Minute)) {
		t.Error("a not-yet-due entry's nextRun should be untouched")
	}
	if s.entries["paused-but-due"].nextRun.After(now) {
		t.Error("a paused entry must not fire even if its time has passed")
	}

	// Give the fire-and-forget goroutine for "due" a moment to run against
	// the error-returning fake repo — it must fail quietly (logged), not
	// panic the test process.
	time.Sleep(20 * time.Millisecond)
}
