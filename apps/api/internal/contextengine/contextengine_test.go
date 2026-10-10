package contextengine

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"company-brain/api/internal/intelligence/memory/domain"

	"github.com/google/uuid"
)

var now = time.Date(2026, 9, 25, 12, 0, 0, 0, time.UTC)

func d(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, time.UTC) }

func TestParse(t *testing.T) {
	cases := []struct {
		q     string
		kind  IntentKind
		at    *time.Time // AsOf or Since, checked by date
		terms []string
	}{
		{"What is our refund policy?", IntentCurrent, nil, []string{"refund", "policy"}},
		{"What was our refund policy in March 2026?", IntentAsOf, ptr(d(2026, 3, 31)), []string{"refund", "policy"}},
		{"What was the refund policy on June 3, 2026?", IntentAsOf, ptr(d(2026, 6, 3)), []string{"refund", "policy"}},
		{"what was the pricing policy as of 2026-02-10", IntentAsOf, ptr(d(2026, 2, 10)), []string{"pricing", "policy"}},
		{"What changed since August 1?", IntentChanges, ptr(d(2026, 8, 1)), nil},
		{"What's new with the API deadline since last week?", IntentChanges, ptr(d(2026, 9, 18)), []string{"api", "deadline"}},
		{"What changed?", IntentChanges, ptr(d(2026, 9, 18)), nil},
		{"Why did we decide to use Postgres?", IntentWhy, nil, []string{"use", "postgres"}},
		{"What was the rationale behind dropping Redis?", IntentWhy, nil, []string{"dropping", "redis"}},
		{"What is due on December 1, 2026?", IntentCurrent, nil, []string{"due"}}, // future date isn't history
	}
	for _, c := range cases {
		in := Parse(c.q, now)
		if in.Kind != c.kind {
			t.Errorf("%q: kind %s, want %s", c.q, in.Kind, c.kind)
			continue
		}
		var got *time.Time
		if in.AsOf != nil {
			got = in.AsOf
		} else if in.Since != nil {
			got = in.Since
		}
		if (got == nil) != (c.at == nil) || (got != nil && got.Format("2006-01-02") != c.at.Format("2006-01-02")) {
			t.Errorf("%q: date %v, want %v", c.q, got, c.at)
		}
		if strings.Join(in.Terms, ",") != strings.Join(c.terms, ",") {
			t.Errorf("%q: terms %v, want %v", c.q, in.Terms, c.terms)
		}
	}
}

func ptr(t time.Time) *time.Time { return &t }

// fakeSources applies the same validity rules the repository does.
type fakeSources struct {
	recs      []*domain.MemoryRecord
	decisions []*domain.DecisionMemory
}

func (f *fakeSources) Recall(_ context.Context, _ uuid.UUID, q string) []*domain.MemoryRecord {
	var out []*domain.MemoryRecord
	for _, r := range f.recs {
		if matches(r, terms(strings.ToLower(q))) {
			out = append(out, r)
		}
	}
	return out
}
func (f *fakeSources) ListValidAt(_ context.Context, _ uuid.UUID, at time.Time, _ int) ([]*domain.MemoryRecord, error) {
	var out []*domain.MemoryRecord
	for _, r := range f.recs {
		if r.ValidAt(at) {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeSources) ListChangedSince(_ context.Context, _ uuid.UUID, since time.Time, _ int) ([]*domain.MemoryRecord, error) {
	var out []*domain.MemoryRecord
	for _, r := range f.recs {
		if !r.ValidFrom.Before(since) || (r.ValidUntil != nil && !r.ValidUntil.Before(since)) {
			out = append(out, r)
		}
	}
	return out, nil
}
func (f *fakeSources) ListDecisions(context.Context, uuid.UUID) ([]*domain.DecisionMemory, error) {
	return f.decisions, nil
}

// The spec's example (06 §7): Pricing Policy A valid Jan–June, B July–now.
func pricingHistory() *fakeSources {
	a, b := uuid.New(), uuid.New()
	july := d(2026, 7, 1)
	return &fakeSources{
		recs: []*domain.MemoryRecord{
			{ID: a, Key: "policy:pricing@" + a.String(), Value: json.RawMessage(`{"text":"Pricing Policy A: 10% discount for annual plans"}`),
				Status: domain.StatusSuperseded, ValidFrom: d(2026, 1, 1), ValidUntil: &july, SupersededBy: &b, Layer: domain.LayerLongTerm},
			{ID: b, Key: "policy:pricing", Value: json.RawMessage(`{"text":"Pricing Policy B: 20% discount for annual plans"}`),
				Status: domain.StatusObserved, ValidFrom: july, Supersedes: &a, Layer: domain.LayerLongTerm},
			{ID: uuid.New(), Key: "note:deadline", Value: json.RawMessage(`{"text":"Ahmed agreed the API deadline is October 12"}`),
				Status: domain.StatusObserved, ValidFrom: d(2026, 9, 20), Layer: domain.LayerLongTerm},
		},
		decisions: []*domain.DecisionMemory{
			{ID: uuid.New(), DecisionName: "Move annual discount to 20%", Rationale: "Churn on annual plans was 3x monthly; a bigger discount pays back in retention.",
				RejectedAlternatives: []domain.DecisionAlternative{{Name: "Keep 10% and add onboarding calls"}},
				DecidedAt:            d(2026, 6, 20), Status: "active", SourceType: "meeting", SourceID: "m1"},
		},
	}
}

func builder(src Sources) *Builder {
	b := NewBuilder(src)
	b.SetClock(func() time.Time { return now })
	return b
}

func TestHistoricalQuestionNeverUsesTheCurrentPolicy(t *testing.T) {
	p := builder(pricingHistory()).Build(context.Background(), uuid.New(), "What was our pricing policy in March 2026?")
	if p.Intent.Kind != IntentAsOf || len(p.Facts) != 1 || !strings.Contains(p.Facts[0].Text, "Policy A") {
		t.Fatalf("facts as of March = %+v", p.Facts)
	}
	if len(p.LaterVersions) != 1 || !strings.Contains(p.LaterVersions[0].Text, "Policy B") {
		t.Fatalf("later versions = %+v", p.LaterVersions)
	}
	out := Render(p, 0)
	i, j := strings.Index(out, "Policy A"), strings.Index(out, "Policy B")
	if i < 0 || j < i || !strings.Contains(out, "NOT true at the time asked about") {
		t.Fatalf("render must put A as the answer and B as later:\n%s", out)
	}
	if len(p.Decisions) != 0 {
		t.Fatal("a decision made in June isn't context for March")
	}
}

func TestCurrentQuestionOnlySeesTheCurrentVersion(t *testing.T) {
	p := builder(pricingHistory()).Build(context.Background(), uuid.New(), "What is our pricing policy?")
	if len(p.Facts) != 1 || !strings.Contains(p.Facts[0].Text, "Policy B") {
		t.Fatalf("current facts = %+v", p.Facts)
	}
}

func TestChangesSince(t *testing.T) {
	p := builder(pricingHistory()).Build(context.Background(), uuid.New(), "What changed since June 15, 2026?")
	kinds := map[string]string{}
	for _, c := range p.Changes {
		kinds[c.Kind] = c.Fact.Text
		if c.Kind == "replaced" && (c.Previous == nil || !strings.Contains(c.Previous.Text, "Policy A")) {
			t.Fatalf("replacement must show what it replaced: %+v", c)
		}
	}
	if !strings.Contains(kinds["replaced"], "Policy B") || !strings.Contains(kinds["added"], "October 12") {
		t.Fatalf("changes = %+v", p.Changes)
	}
	if len(p.Decisions) != 1 {
		t.Fatalf("a decision made in the period is a change too: %+v", p.Decisions)
	}
	if out := Render(p, 0); !strings.Contains(out, "replaced") {
		t.Fatalf("render:\n%s", out)
	}
}

func TestWhyDecisionCarriesRationaleAndAlternatives(t *testing.T) {
	p := builder(pricingHistory()).Build(context.Background(), uuid.New(), "Why did we decide to change the annual discount?")
	if p.Intent.Kind != IntentWhy || len(p.Decisions) != 1 {
		t.Fatalf("packet = %+v", p)
	}
	out := Render(p, 0)
	for _, want := range []string{"Churn on annual plans", "Rejected: Keep 10% and add onboarding calls", "in a meeting"} {
		if !strings.Contains(out, want) {
			t.Fatalf("render missing %q:\n%s", want, out)
		}
	}
}

func TestWhyWithoutARecordSaysSo(t *testing.T) {
	p := builder(pricingHistory()).Build(context.Background(), uuid.New(), "Why did we pick Kubernetes?")
	if out := Render(p, 0); out != "" && !strings.Contains(out, "No recorded decision matches") {
		t.Fatalf("render:\n%s", out)
	}
}

func TestDisputedFactsAreShownNotMerged(t *testing.T) {
	src := &fakeSources{recs: []*domain.MemoryRecord{
		{ID: uuid.New(), Key: "fact:launch", Value: json.RawMessage(`{"text":"Launch is May 1"}`), Status: domain.StatusContested,
			Verification: domain.VerificationDisputed, ValidFrom: d(2026, 1, 1)},
	}}
	p := builder(src).Build(context.Background(), uuid.New(), "When is the launch?")
	if len(p.Conflicts) != 1 || !strings.Contains(Render(p, 0), "sources disagree") {
		t.Fatalf("conflicts = %+v", p.Conflicts)
	}
}

func TestRenderIsBounded(t *testing.T) {
	src := &fakeSources{}
	for i := 0; i < 50; i++ {
		src.recs = append(src.recs, &domain.MemoryRecord{ID: uuid.New(), Key: "note:x", Value: json.RawMessage(`{"text":"launch detail ` + strings.Repeat("x", 200) + `"}`), ValidFrom: d(2026, 1, 1)})
	}
	p := builder(src).Build(context.Background(), uuid.New(), "launch")
	if len(p.Facts) > maxFacts {
		t.Fatalf("%d facts", len(p.Facts))
	}
	if out := Render(p, 1500); len(out) > 1500 {
		t.Fatalf("render %d chars", len(out))
	}
}
