package scheduler

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"company-brain/api/internal/connector/domain"
)

func TestPolicyInterval(t *testing.T) {
	cases := []struct {
		policy domain.SyncPolicy
		want   time.Duration
	}{
		{domain.SyncPolicyRealtime, time.Minute},
		{domain.SyncPolicyEveryMin, time.Minute},
		{domain.SyncPolicyEveryHour, time.Hour},
		{domain.SyncPolicyEveryDay, 24 * time.Hour},
		{domain.SyncPolicyManualOnly, 0},
		{domain.SyncPolicyWebhook, 0},
		{domain.SyncPolicyDisabled, 0},
		{domain.SyncPolicy("unknown-garbage"), 0},
	}
	for _, c := range cases {
		if got := PolicyInterval(c.policy); got != c.want {
			t.Errorf("PolicyInterval(%q) = %v, want %v", c.policy, got, c.want)
		}
	}
}

type fakeDue struct {
	due []DueConnector
	err error
}

func (f fakeDue) DueForSync(context.Context, time.Time) ([]DueConnector, error) { return f.due, f.err }

type fakeEngine struct{ started []string }

func (f *fakeEngine) TriggerSync(_ context.Context, org, id string) (*domain.SyncJob, error) {
	if id == "broken" {
		return nil, errors.New("provider not registered")
	}
	f.started = append(f.started, org+"/"+id)
	return &domain.SyncJob{ID: "j-" + id}, nil
}

func TestDispatchStartsDueConnectors(t *testing.T) {
	e := &fakeEngine{}
	s := NewScheduler(e, fakeDue{due: []DueConnector{{"c1", "o1"}, {"broken", "o1"}, {"c2", "o2"}}}, slog.Default())
	if n := s.Dispatch(context.Background(), time.Now()); n != 2 {
		t.Fatalf("started %d", n)
	}
	if len(e.started) != 2 || e.started[0] != "o1/c1" || e.started[1] != "o2/c2" {
		t.Fatalf("started %v (one failure must not stop the others)", e.started)
	}
	if n := NewScheduler(e, fakeDue{err: errors.New("db down")}, slog.Default()).Dispatch(context.Background(), time.Now()); n != 0 {
		t.Fatal("a listing failure starts nothing")
	}
}
