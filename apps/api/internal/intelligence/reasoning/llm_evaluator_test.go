package reasoning

import (
	"context"
	"errors"
	"testing"

	"company-brain/api/internal/agent/domain"
	"company-brain/api/internal/ai/providers"
)

type fakeProvider struct {
	resp providers.GenerateResponse
	err  error
}

func (f fakeProvider) Generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	return f.resp, f.err
}
func (f fakeProvider) Health(ctx context.Context) error { return nil }
func (f fakeProvider) Name() string                     { return "fake" }

func TestLLMEvaluator_ParsesModelAlternatives(t *testing.T) {
	p := fakeProvider{resp: providers.GenerateResponse{
		ModelUsed: "test-model",
		Content:   `[{"strategy":"Aggressive","score":0.8,"risk":0.4,"confidence":0.7,"alignment":0.9,"rationale":"move fast"}]`,
	}}
	e := NewLLMStrategyEvaluator(p)
	alts, err := e.Evaluate(context.Background(), "expand to new market", &domain.Goal{Title: "growth"})
	if err != nil {
		t.Fatalf("evaluate: %v", err)
	}
	if len(alts) != 1 || alts[0].Strategy != "Aggressive" {
		t.Fatalf("expected parsed model alternative, got %+v", alts)
	}
	// Rationale must be attributed to the model.
	if alts[0].Rationale == "" || alts[0].Rationale[0] != '[' {
		t.Errorf("expected model-attributed rationale, got %q", alts[0].Rationale)
	}
}

func TestLLMEvaluator_FallsBackOnProviderError(t *testing.T) {
	e := NewLLMStrategyEvaluator(fakeProvider{err: errors.New("model down")})
	alts, err := e.Evaluate(context.Background(), "problem", &domain.Goal{Title: "g"})
	if err != nil {
		t.Fatalf("fallback should not error: %v", err)
	}
	if len(alts) == 0 {
		t.Fatal("expected heuristic fallback alternatives when the model fails")
	}
}

func TestLLMEvaluator_FallsBackOnBadJSON(t *testing.T) {
	e := NewLLMStrategyEvaluator(fakeProvider{resp: providers.GenerateResponse{Content: "not json at all"}})
	alts, err := e.Evaluate(context.Background(), "problem", nil)
	if err != nil {
		t.Fatalf("fallback should not error: %v", err)
	}
	if len(alts) == 0 {
		t.Fatal("expected heuristic fallback on unparseable model output")
	}
}

func TestLLMEvaluator_NilProviderUsesHeuristic(t *testing.T) {
	e := NewLLMStrategyEvaluator(nil)
	alts, err := e.Evaluate(context.Background(), "problem", nil)
	if err != nil || len(alts) == 0 {
		t.Fatalf("nil provider must use heuristic, got err=%v alts=%d", err, len(alts))
	}
}
