package integration

import (
	"context"
	"errors"
	"sync"
	"testing"

	"company-brain/api/internal/ai/providers"
	"company-brain/api/internal/infrastructure/database/postgres"

	"github.com/google/uuid"
)

// failingLLM is a provider that is reachable and answers every method, but
// cannot generate — an expired key, a rate limit, an upstream 503. It is the
// case where the temptation to fabricate is strongest: retrieval succeeded, the
// question is a real one, and there is a context full of evidence sitting right
// there to be summarized into something that reads like an answer.
//
// The pipeline must say so instead. This is the integration-level half of the
// project's "no fake functionality" rule: not "the UI has no placeholder", but
// "the answer path cannot invent one". The HTTP mapping is one line away from
// here — search_handler.go:296 turns a pipeline error into 500 INTERNAL_ERROR
// with no answer payload, and never reaches buildAnswerData.
type failingLLM struct {
	mu    sync.Mutex
	calls int
	err   error
}

func (l *failingLLM) Generate(context.Context, providers.GenerateRequest) (providers.GenerateResponse, error) {
	l.mu.Lock()
	l.calls++
	l.mu.Unlock()
	return providers.GenerateResponse{}, l.err
}

func (l *failingLLM) Health(context.Context) error { return nil }
func (l *failingLLM) Name() string                 { return "failing-stub" }

func (l *failingLLM) callCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.calls
}

// TestAsk_ProviderFailureIsReportedNotFabricated pins what the ask pipeline
// does when generation fails: it returns the error, hands back nothing that
// could be mistaken for an answer, and records no history row — so a question
// that was never answered cannot later read as one that was.
//
// Every part of that is worth an assertion. Returning an empty entry instead of
// an error would make the UI render a blank answer; returning an entry with
// content would be the fabrication this test exists to prevent; and writing a
// search_history row would put a failed question into the answer history the
// workspace browses, where nothing distinguishes it from a real one.
func TestAsk_ProviderFailureIsReportedNotFabricated(t *testing.T) {
	f := seedReadAccess(t)
	llm := &failingLLM{err: errors.New("provider unavailable: 503 from https://api.example/v1/chat/completions")}
	s := buildReadAccessStackWith(f, llm)

	// The admin sees every seeded document, so retrieval succeeds and the
	// pipeline reaches generation — which is the stage under test. A user who
	// could see nothing would take a different path out.
	u := f.admin
	before := countSearchHistory(t, f, f.org)

	entry, cites, err := s.answer.Ask(f.httpCtx(u), f.org.String(), "Zebra", "", "", "", nil, u.String(), "")

	if err == nil {
		t.Fatalf("ask returned no error against a provider that cannot generate")
	}
	if llm.callCount() == 0 {
		t.Fatalf("the provider was never called, so the failure came from somewhere other than generation: %v", err)
	}
	if entry != nil {
		t.Errorf("ask returned an answer entry despite failing: answer=%q confidence=%v", entry.Answer, entry.Confidence)
	}
	if len(cites) != 0 {
		t.Errorf("ask returned %d citation(s) alongside a failure", len(cites))
	}
	if after := countSearchHistory(t, f, f.org); after != before {
		t.Errorf("a failed ask wrote %d search_history row(s); an unanswered question must not be recorded as an answered one", after-before)
	}
}

// TestAsk_ProviderFailureLeavesNoConversationalFallback is the same failure on
// a question that is classified conversational, and so is answered without
// retrieval (answer_service.go:364). That branch has its own generation call
// and its own habit of recording an entry with InsufficientEvidence set
// (answer_service.go:896) — which is exactly the shape a fabricated "answer"
// would take, since the entry is written whether or not anything was generated.
func TestAsk_ProviderFailureLeavesNoConversationalFallback(t *testing.T) {
	f := seedReadAccess(t)
	llm := &failingLLM{err: errors.New("provider unavailable: connection reset by peer")}
	s := buildReadAccessStackWith(f, llm)

	u := f.admin
	before := countSearchHistory(t, f, f.org)

	entry, _, err := s.answer.Ask(f.httpCtx(u), f.org.String(), "hello there", "", "", "", nil, u.String(), "")

	if err == nil {
		t.Fatalf("ask returned no error against a provider that cannot generate")
	}
	// Without this the test could pass for the wrong reason: a question that
	// fell out of the pipeline before conversationalReply would return an error
	// too, and an entry that was never generated would look like a correct
	// refusal. The failure has to come from the generation call, not from the
	// question being rejected earlier.
	if llm.callCount() == 0 {
		t.Fatalf("the provider was never called, so this is not the conversational generation path: %v", err)
	}
	if entry != nil {
		t.Errorf("a failed conversational ask still produced an entry: answer=%q insufficient_evidence=%v", entry.Answer, entry.InsufficientEvidence)
	}
	if after := countSearchHistory(t, f, f.org); after != before {
		t.Errorf("a failed conversational ask wrote %d search_history row(s)", after-before)
	}
}

func countSearchHistory(t *testing.T, f *readAccessFixture, org uuid.UUID) int {
	t.Helper()
	// The org has to be on the context: search_history carries a forced RLS
	// policy, so under DB_RLS_ENFORCE a count without one returns zero rather
	// than everything, and every assertion below would pass for the wrong
	// reason.
	ctx := postgres.WithOrgID(context.Background(), org)
	var n int
	if err := f.client.Pool.QueryRow(ctx, `SELECT count(*) FROM search_history WHERE org_id = $1`, org).Scan(&n); err != nil {
		t.Fatalf("count search_history: %v", err)
	}
	return n
}
