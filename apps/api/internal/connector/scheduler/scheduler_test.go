package scheduler

import (
	"context"
	"errors"
	"io"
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

type fakeQueue struct {
	enqueue, reaped int
	enqueueErr      error
	sweeps          int
	logAge, jobAge  time.Duration
}

func (f *fakeQueue) EnqueueDue(context.Context, time.Time, int) (int, error) {
	return f.enqueue, f.enqueueErr
}
func (f *fakeQueue) Reap(context.Context, int) (int, error)       { return f.reaped, nil }
func (f *fakeQueue) Depth(context.Context) (int, int, int, error) { return 1, 2, 3, nil }
func (f *fakeQueue) Sweep(_ context.Context, l, j time.Duration) (int64, int64, error) {
	f.sweeps++
	f.logAge, f.jobAge = l, j
	return 0, 0, nil
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// A tick reaps, enqueues due work and wakes the local workers only when it
// enqueued something; retention runs at most once per sweep interval.
func TestTickEnqueuesReapsAndSweeps(t *testing.T) {
	q := &fakeQueue{enqueue: 3, reaped: 1}
	s := NewScheduler(q, Config{LogRetention: 30 * 24 * time.Hour, JobRetention: 90 * 24 * time.Hour}, quiet())
	woken := 0
	s.OnEnqueued(func() { woken++ })
	now := time.Now()
	if n := s.Tick(context.Background(), now); n != 3 || woken != 1 {
		t.Fatalf("enqueued %d woken %d", n, woken)
	}
	s.Tick(context.Background(), now.Add(time.Minute))
	if q.sweeps != 1 || q.logAge != 30*24*time.Hour || q.jobAge != 90*24*time.Hour {
		t.Fatalf("sweeps %d (%v, %v)", q.sweeps, q.logAge, q.jobAge)
	}
	s.Tick(context.Background(), now.Add(61*time.Minute))
	if q.sweeps != 2 {
		t.Fatalf("hourly sweep: %d", q.sweeps)
	}

	q2 := &fakeQueue{enqueueErr: errors.New("db down")}
	s2 := NewScheduler(q2, Config{}, quiet())
	s2.OnEnqueued(func() { t.Fatal("nothing enqueued: no wake") })
	if n := s2.Tick(context.Background(), now); n != 0 || q2.sweeps != 0 {
		t.Fatalf("a failing enqueue enqueues nothing (%d); no retention configured, no sweep (%d)", n, q2.sweeps)
	}
}
