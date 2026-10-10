package ratelimit

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

// fakeClock is the "fake clock" the design calls for: every limit here is a rate
// over time, so the tests advance time rather than waiting for it.
type fakeClock struct{ t time.Time }

func newFakeClock() *fakeClock {
	return &fakeClock{t: time.Date(2026, 10, 9, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) now() time.Time          { return c.t }
func (c *fakeClock) advance(d time.Duration) { c.t = c.t.Add(d) }

// recordingStore is the memory store plus a note of which buckets each call was
// charged against, which is how the bucket layout is asserted.
type recordingStore struct {
	*memoryStore
	seen [][]string
}

func newRecordingStore() *recordingStore {
	return &recordingStore{memoryStore: newMemoryStore()}
}

func (r *recordingStore) Take(ctx context.Context, buckets []Bucket, cost float64, at time.Time) (Result, error) {
	keys := make([]string, 0, len(buckets))
	for _, b := range buckets {
		keys = append(keys, b.Key)
	}
	r.seen = append(r.seen, keys)
	return r.memoryStore.Take(ctx, buckets, cost, at)
}

// failingStore stands in for a Redis that is down.
type failingStore struct{ err error }

func (f failingStore) Take(context.Context, []Bucket, float64, time.Time) (Result, error) {
	return Result{}, f.err
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestLimiter(store Store, clock *fakeClock, perMinute, burst, fanout float64) *Limiter {
	return New(store, Config{
		Limits:       func(string) Limits { return Limits{PerMinute: perMinute, Burst: burst} },
		GlobalFanout: fanout,
		Log:          quietLogger(),
		Now:          clock.now,
	})
}

func TestLimiter_BurstsThenWaitsThenRefills(t *testing.T) {
	clock := newFakeClock()
	store := newRecordingStore()
	// 60/min = 1/s with a burst of 3.
	l := newTestLimiter(store, clock, 60, 3, 0)
	ctx := context.Background()

	for i := 1; i <= 3; i++ {
		if wait := l.Reserve(ctx, "github", "org-1"); wait != 0 {
			t.Fatalf("call %d waited %v; the burst of 3 should cover it", i, wait)
		}
	}
	if wait := l.Reserve(ctx, "github", "org-1"); wait != time.Second {
		t.Errorf("the 4th call waited %v, want 1s", wait)
	}

	clock.advance(time.Second)
	if wait := l.Reserve(ctx, "github", "org-1"); wait != 0 {
		t.Errorf("after a second the call waited %v, want 0", wait)
	}
}

// The refusal names the bucket that is actually short. With one workspace and no
// global ceiling that is always the workspace's own allowance.
func TestLimiter_NamesTheWorkspaceBucket(t *testing.T) {
	clock := newFakeClock()
	store := newRecordingStore()
	l := newTestLimiter(store, clock, 60, 1, 0)
	ctx := context.Background()

	if wait := l.Reserve(ctx, "github", "org-1"); wait != 0 {
		t.Fatalf("first call waited %v", wait)
	}
	if wait := l.Reserve(ctx, "github", "org-1"); wait == 0 {
		t.Fatal("second call was granted out of an empty bucket")
	}
	if got := store.seen[0]; len(got) != 1 || got[0] != OrgBucketKey("github", "org-1") {
		t.Errorf("buckets = %v, want only the workspace bucket", got)
	}
}

// This is the property the whole shape exists for: one workspace's allowance is
// its own. A global bucket charged at the per-workspace rate would have made
// every workspace slower as soon as a second one was connected.
func TestLimiter_OneWorkspaceCannotSpendAnothersAllowance(t *testing.T) {
	clock := newFakeClock()
	store := newRecordingStore()
	l := newTestLimiter(store, clock, 60, 2, 0)
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		if wait := l.Reserve(ctx, "github", "org-busy"); wait != 0 {
			t.Fatalf("busy workspace call %d waited %v", i, wait)
		}
	}
	if wait := l.Reserve(ctx, "github", "org-busy"); wait == 0 {
		t.Fatal("the busy workspace was granted a third call")
	}
	// A different workspace, at the same instant, must not be affected at all.
	if wait := l.Reserve(ctx, "github", "org-quiet"); wait != 0 {
		t.Errorf("the quiet workspace waited %v; its allowance is not the busy one's", wait)
	}
}

// The global bucket is a ceiling ABOVE one workspace's allowance — the fan-out
// multiplies it — so it only binds when the deployment collectively outruns that
// allowance, and it is what the refusal names when it does.
func TestLimiter_GlobalCeilingBindsAcrossWorkspaces(t *testing.T) {
	clock := newFakeClock()
	store := newRecordingStore()
	// 60/min = 1/s, burst 2, fan-out 2 => the global bucket is 2/s with burst 4.
	l := newTestLimiter(store, clock, 60, 2, 2)
	ctx := context.Background()

	for _, org := range []string{"org-a", "org-b"} {
		for i := 0; i < 2; i++ {
			if wait := l.Reserve(ctx, "github", org); wait != 0 {
				t.Fatalf("%s call %d waited %v; the global ceiling holds 4", org, i, wait)
			}
		}
	}

	// A third workspace has its own two tokens, but the deployment has spent the
	// global four. The refusal must name the global bucket: that is the limit an
	// operator has to raise, and the workspace one is not short.
	wait := l.Reserve(ctx, "github", "org-c")
	if wait != 500*time.Millisecond {
		t.Errorf("waited %v, want 500ms (the 2/s global bucket)", wait)
	}
}

func TestLimiter_ZeroFanoutOmitsTheGlobalBucket(t *testing.T) {
	clock := newFakeClock()
	store := newRecordingStore()
	l := newTestLimiter(store, clock, 60, 1, 0)

	if wait := l.Reserve(context.Background(), "github", "org-1"); wait != 0 {
		t.Fatalf("first call waited %v", wait)
	}
	if got := store.seen[0]; len(got) != 1 {
		t.Errorf("buckets = %v, want only the workspace bucket when the fan-out is 0", got)
	}
}

func TestLimiter_UnbudgetedProviderIsNotCharged(t *testing.T) {
	clock := newFakeClock()
	store := newRecordingStore()
	l := newTestLimiter(store, clock, 0, 0, 8) // no declared limit
	ctx := context.Background()

	for i := 0; i < 100; i++ {
		if wait := l.Reserve(ctx, "unregistered", "org-1"); wait != 0 {
			t.Fatalf("call %d waited %v on an unbudgeted provider", i, wait)
		}
	}
	if len(store.seen) != 0 {
		t.Errorf("the store was consulted %d times for an unbudgeted provider", len(store.seen))
	}
}

// A budget protects the provider from us; it is not a correctness gate on our
// own sync. If the store is unreachable the call goes through and the operator
// hears about it in the metric and the log, rather than every connector in every
// workspace stalling on a cache outage.
func TestLimiter_StoreErrorFailsOpen(t *testing.T) {
	clock := newFakeClock()
	l := New(failingStore{err: errors.New("redis is down")}, Config{
		Limits:       func(string) Limits { return Limits{PerMinute: 60, Burst: 1} },
		GlobalFanout: 8,
		Log:          quietLogger(),
		Now:          clock.now,
	})

	if wait := l.Reserve(context.Background(), "github", "org-1"); wait != 0 {
		t.Errorf("waited %v while the store was down; the call must be allowed", wait)
	}
}
