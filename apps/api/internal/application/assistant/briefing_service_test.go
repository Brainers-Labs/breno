package assistant

import (
	"context"
	"strings"
	"testing"
	"time"

	aiProviders "company-brain/api/internal/ai/providers"
)

type countingProvider struct {
	calls int
	out   string
}

func (p *countingProvider) Generate(context.Context, aiProviders.GenerateRequest) (aiProviders.GenerateResponse, error) {
	p.calls++
	return aiProviders.GenerateResponse{Content: p.out}, nil
}
func (p *countingProvider) Health(context.Context) error { return nil }
func (p *countingProvider) Name() string                 { return "counting" }

func TestEmptyDaySkipsTheModel(t *testing.T) {
	p := &countingProvider{out: `{"greeting":"Good morning! 🌞","executive_summary":"Trust your rhythm."}`}
	s := &BriefingService{provider: p}
	date := time.Date(2026, 9, 25, 8, 0, 0, 0, time.UTC)

	greeting, summary := s.synthesizeSummary(context.Background(), date, nil, nil, nil, nil)

	if p.calls != 0 {
		t.Fatalf("model called %d times for an empty day", p.calls)
	}
	if !strings.HasPrefix(greeting, "Good morning") || !strings.Contains(summary, "calendar is clear") {
		t.Fatalf("unexpected fallback: %q / %q", greeting, summary)
	}
}

func TestDayWithFactsUsesTheModel(t *testing.T) {
	p := &countingProvider{out: `{"greeting":"Good morning","executive_summary":"Send the proposal to Ahmed today."}`}
	s := &BriefingService{provider: p}

	_, summary := s.synthesizeSummary(context.Background(), time.Now(), nil,
		[]BriefingObligation{{ID: "c1", Text: "Send the proposal"}}, nil, nil)

	if p.calls != 1 || summary != "Send the proposal to Ahmed today." {
		t.Fatalf("calls=%d summary=%q", p.calls, summary)
	}
}
