package application

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"company-brain/api/internal/connector/domain"
)

// flakyDocs fails SyncDocuments with the given errors in turn.
type flakyDocs struct {
	issuesOnlyProvider
	errs  []error
	calls int
}

func (p *flakyDocs) SyncDocuments(context.Context, *domain.SyncCheckpoint) (*domain.SyncResult, error) {
	i := p.calls
	p.calls++
	if i < len(p.errs) && p.errs[i] != nil {
		return nil, p.errs[i]
	}
	return &domain.SyncResult{ObjectType: "documents"}, nil
}

func quietEngine() *SyncEngine {
	return NewSyncEngine(NewConnectorRegistry(), &fakeEngineRepo{}, NewEventBus(), slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func TestInlineRetries(t *testing.T) {
	ctx := context.Background()
	e := quietEngine()
	var slept []time.Duration
	e.SetInlineSleep(func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil })

	// Permanent: one call.
	p := &flakyDocs{errs: []error{&domain.HTTPError{Op: "x", Status: 404}}}
	if _, err := e.syncObjectWithRetry(ctx, &domain.SyncJob{}, p, "documents", &domain.SyncCheckpoint{}); err == nil || p.calls != 1 || len(slept) != 0 {
		t.Fatalf("404: calls %d slept %v", p.calls, slept)
	}
	// A short Retry-After is waited out inline (exactly), then succeeds.
	p = &flakyDocs{errs: []error{&domain.HTTPError{Op: "x", Status: 429, RetryAfter: 2 * time.Second}}}
	if _, err := e.syncObjectWithRetry(ctx, &domain.SyncJob{}, p, "documents", &domain.SyncCheckpoint{}); err != nil || p.calls != 2 || slept[0] != 2*time.Second {
		t.Fatalf("short 429: %v calls %d slept %v", err, p.calls, slept)
	}
	// A long Retry-After returns at once (the job is deferred, no worker sleeps).
	slept = nil
	p = &flakyDocs{errs: []error{&domain.HTTPError{Op: "x", Status: 429, RetryAfter: time.Hour}}}
	if _, err := e.syncObjectWithRetry(ctx, &domain.SyncJob{}, p, "documents", &domain.SyncCheckpoint{}); err == nil || p.calls != 1 || len(slept) != 0 {
		t.Fatalf("long 429: calls %d slept %v", p.calls, slept)
	}
	// Transient: retried with growing backoff, at most maxInlineAttempts calls.
	p = &flakyDocs{errs: []error{&domain.HTTPError{Status: 502}, &domain.HTTPError{Status: 502}, &domain.HTTPError{Status: 502}, nil}}
	job := &domain.SyncJob{}
	if _, err := e.syncObjectWithRetry(ctx, job, p, "documents", &domain.SyncCheckpoint{}); err == nil || p.calls != maxInlineAttempts || job.RetryCount != 2 {
		t.Fatalf("502: calls %d retries %d", p.calls, job.RetryCount)
	}
	if len(slept) != 2 || slept[1] <= slept[0] {
		t.Fatalf("backoff %v", slept)
	}
}

// Waits between retries end with the context (shutdown/timeout), not
// after the full backoff.
func TestInlineRetrySleepIsContextAware(t *testing.T) {
	e := quietEngine()
	ctx, cancel := context.WithCancel(context.Background())
	p := &flakyDocs{errs: []error{&domain.HTTPError{Status: 502}, &domain.HTTPError{Status: 502}}}
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	start := time.Now()
	_, err := e.syncObjectWithRetry(ctx, &domain.SyncJob{}, p, "documents", &domain.SyncCheckpoint{})
	if err == nil || time.Since(start) > 900*time.Millisecond {
		t.Fatalf("err %v after %s (backoff would be ≥1s)", err, time.Since(start))
	}
}

// Without a queue a run never defers: what can't succeed now is final.
func TestRetryDelayGrowsAndCaps(t *testing.T) {
	if d := RetryDelay(1); d < baseRetryDelay || d > baseRetryDelay*6/5+time.Second {
		t.Fatalf("attempt 1: %s", d)
	}
	if d := RetryDelay(3); d < 4*baseRetryDelay {
		t.Fatalf("attempt 3: %s", d)
	}
	if d := RetryDelay(40); d > maxRetryDelay*6/5+time.Second {
		t.Fatalf("cap: %s", d)
	}
}
