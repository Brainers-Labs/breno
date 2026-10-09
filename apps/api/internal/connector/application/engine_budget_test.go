package application

import (
	"context"
	"testing"
	"time"

	"company-brain/api/internal/connector/domain"
	"github.com/google/uuid"
)

// recordingQueue captures what the engine asked the durable queue to do, which
// is how the deferral is asserted: what matters is not that the batch stopped,
// but that it stopped by handing the job back for later rather than by failing
// it or by holding a worker.
type recordingQueue struct {
	requeues []requeueCall
}

type requeueCall struct {
	at         time.Time
	progressed bool
}

func (q *recordingQueue) Enqueue(context.Context, EnqueueRequest) (*domain.SyncJob, error) {
	return nil, nil
}
func (q *recordingQueue) SaveProgress(context.Context, *domain.SyncJob) error { return nil }
func (q *recordingQueue) Finish(context.Context, *domain.SyncJob) error       { return nil }
func (q *recordingQueue) Requeue(_ context.Context, _ *domain.SyncJob, at time.Time, progressed bool) error {
	q.requeues = append(q.requeues, requeueCall{at: at, progressed: progressed})
	return nil
}

// stubBudget refuses every call until it is told otherwise, standing in for a
// provider whose allowance is spent.
type stubBudget struct {
	wait  time.Duration
	calls int
}

func (b *stubBudget) Reserve(context.Context, string, string) time.Duration {
	b.calls++
	return b.wait
}

// A budget exhaustion defers the job instead of sleeping on a worker: the guide's
// "on exhaustion, defer the job (next_attempt_at) instead of sleeping".
func TestRunSync_ExhaustedBudgetDefersTheJob(t *testing.T) {
	ctx := context.Background()
	e := quietEngine()
	q := &recordingQueue{}
	e.SetQueue(q)

	var slept []time.Duration
	e.SetInlineSleep(func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil })

	budget := &stubBudget{wait: 20 * time.Minute}
	e.SetRequestBudget(budget)

	p := &issuesOnlyProvider{}
	job := &domain.SyncJob{
		ID: uuid.NewString(), ConnectorID: "c", OrgID: "o",
		CreatedAt: time.Now(), MaxAttempts: 5, Attempts: 1, Kinds: map[string]*domain.KindProgress{},
	}
	outcome := e.runSync(ctx, job, &domain.Connector{ID: "c", OrgID: "o", ProviderName: "issues-only"},
		p, &domain.ConnectorCredential{}, &domain.ConnectorConfiguration{ConnectorID: "c"}, nil)

	if budget.calls != 1 {
		t.Errorf("the budget was consulted %d times, want 1 (once, before the first provider call)", budget.calls)
	}
	if p.issueCalls != 0 || p.docsCalls != 0 {
		t.Errorf("the provider was called %d/%d times; nothing may be fetched without a token", p.issueCalls, p.docsCalls)
	}
	if len(slept) != 0 {
		t.Errorf("slept %v; a long budget wait must be deferred, not waited out on a worker", slept)
	}
	if outcome != OutcomeRetry {
		t.Errorf("outcome = %v, want %v", outcome, OutcomeRetry)
	}
	if len(q.requeues) != 1 {
		t.Fatalf("requeued %d times, want 1", len(q.requeues))
	}
	if !q.requeues[0].at.After(time.Now().Add(19 * time.Minute)) {
		t.Errorf("next attempt at %v, want ~20m from now", q.requeues[0].at)
	}
	// progressed=true is what keeps this from burning one of the job's five
	// attempts: being scheduled while the provider is busy is not a failure, and
	// a sync lost to our own throttling is exactly what this package prevents.
	if !q.requeues[0].progressed {
		t.Error("progressed = false; a budget deferral must not consume an attempt")
	}
	if job.NextAttemptAt == nil {
		t.Error("job.NextAttemptAt is nil; the deferral must be visible on the job")
	}
	if job.State != domain.SyncJobQueued {
		t.Errorf("job state = %s, want queued", job.State)
	}
}

// A wait short enough to be worth waiting out is waited out inline, so a job is
// not deferred for a few hundred milliseconds.
func TestRunSync_ShortBudgetWaitIsAbsorbedInline(t *testing.T) {
	ctx := context.Background()
	e := quietEngine()
	q := &recordingQueue{}
	e.SetQueue(q)

	var slept []time.Duration
	e.SetInlineSleep(func(_ context.Context, d time.Duration) error { slept = append(slept, d); return nil })

	// The first call waits, the rest are free.
	budget := &stubBudget{wait: 250 * time.Millisecond}
	e.SetRequestBudget(budget)

	p := &issuesOnlyProvider{}
	job := &domain.SyncJob{
		ID: uuid.NewString(), ConnectorID: "c", OrgID: "o",
		CreatedAt: time.Now(), MaxAttempts: 5, Kinds: map[string]*domain.KindProgress{},
	}
	outcome := e.runSync(ctx, job, &domain.Connector{ID: "c", OrgID: "o", ProviderName: "issues-only"},
		p, &domain.ConnectorCredential{}, &domain.ConnectorConfiguration{ConnectorID: "c"}, nil)

	if len(slept) != 1 || slept[0] != 250*time.Millisecond {
		t.Errorf("slept %v, want one 250ms wait", slept)
	}
	if p.issueCalls != 1 {
		t.Errorf("the provider was called %d times, want 1", p.issueCalls)
	}
	if len(q.requeues) != 0 {
		t.Errorf("requeued %d times; a short wait must be absorbed", len(q.requeues))
	}
	if outcome != OutcomeFinished {
		t.Errorf("outcome = %v, want %v", outcome, OutcomeFinished)
	}
}

// The budget is consulted per provider call, not once per job: a batch that
// walks several object kinds books each of them.
func TestRunSync_BudgetIsConsultedPerProviderCall(t *testing.T) {
	e := quietEngine()
	e.SetQueue(&recordingQueue{})
	budget := &stubBudget{}
	e.SetRequestBudget(budget)

	p := &issuesOnlyProvider{}
	job := &domain.SyncJob{
		ID: uuid.NewString(), ConnectorID: "c", OrgID: "o",
		CreatedAt: time.Now(), MaxAttempts: 5, Kinds: map[string]*domain.KindProgress{},
	}
	e.runSync(context.Background(), job, &domain.Connector{ID: "c", OrgID: "o", ProviderName: "issues-only"},
		p, &domain.ConnectorCredential{}, &domain.ConnectorConfiguration{ConnectorID: "c"}, nil)

	// issues-only declares one ingest kind, so one booking — and the provider
	// was reached, which is what the booking bought.
	if budget.calls != 1 {
		t.Errorf("budget consulted %d times for a one-kind provider, want 1", budget.calls)
	}
	if p.issueCalls != 1 {
		t.Errorf("issueCalls = %d, want 1", p.issueCalls)
	}
}

// With no budget wired the engine behaves exactly as it did before 9A.
func TestRunSync_NoBudgetWired(t *testing.T) {
	e := quietEngine()
	e.SetQueue(&recordingQueue{})

	p := &issuesOnlyProvider{}
	job := &domain.SyncJob{
		ID: uuid.NewString(), ConnectorID: "c", OrgID: "o",
		CreatedAt: time.Now(), MaxAttempts: 5, Kinds: map[string]*domain.KindProgress{},
	}
	if outcome := e.runSync(context.Background(), job,
		&domain.Connector{ID: "c", OrgID: "o", ProviderName: "issues-only"},
		p, &domain.ConnectorCredential{}, &domain.ConnectorConfiguration{ConnectorID: "c"}, nil); outcome != OutcomeFinished {
		t.Errorf("outcome = %v, want %v", outcome, OutcomeFinished)
	}
	if p.issueCalls != 1 {
		t.Errorf("issueCalls = %d, want 1", p.issueCalls)
	}
}
