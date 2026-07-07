package providers

import (
	"context"
	"errors"
	"testing"
)

type stubProvider struct {
	name    string
	err     error
	content string
	calls   *int
}

func (s stubProvider) Generate(ctx context.Context, req GenerateRequest) (GenerateResponse, error) {
	if s.calls != nil {
		*s.calls++
	}
	if s.err != nil {
		return GenerateResponse{}, s.err
	}
	return GenerateResponse{Content: s.content, ModelUsed: s.name}, nil
}
func (s stubProvider) Health(ctx context.Context) error { return s.err }
func (s stubProvider) Name() string                     { return s.name }

func TestRouting_FailoverToSecondary(t *testing.T) {
	primaryCalls, fallbackCalls := 0, 0
	primary := stubProvider{name: "primary", err: errors.New("down"), calls: &primaryCalls}
	fallback := stubProvider{name: "fallback", content: "from-fallback", calls: &fallbackCalls}

	r := NewRoutingProvider(nil, primary, fallback)
	resp, err := r.Generate(context.Background(), GenerateRequest{UserPrompt: "hi"})
	if err != nil {
		t.Fatalf("router should have succeeded via fallback, got: %v", err)
	}
	if resp.Content != "from-fallback" {
		t.Errorf("expected fallback content, got %q", resp.Content)
	}
	if primaryCalls != 1 || fallbackCalls != 1 {
		t.Errorf("expected primary then fallback each once, got %d/%d", primaryCalls, fallbackCalls)
	}
}

func TestRouting_PrimaryWinsNoFallback(t *testing.T) {
	fallbackCalls := 0
	primary := stubProvider{name: "primary", content: "from-primary"}
	fallback := stubProvider{name: "fallback", calls: &fallbackCalls}

	r := NewRoutingProvider(nil, primary, fallback)
	resp, _ := r.Generate(context.Background(), GenerateRequest{})
	if resp.Content != "from-primary" {
		t.Errorf("expected primary content, got %q", resp.Content)
	}
	if fallbackCalls != 0 {
		t.Error("fallback should not be called when primary succeeds")
	}
}

func TestRouting_AllFailReturnsError(t *testing.T) {
	r := NewRoutingProvider(nil,
		stubProvider{name: "a", err: errors.New("a down")},
		stubProvider{name: "b", err: errors.New("b down")})
	if _, err := r.Generate(context.Background(), GenerateRequest{}); err == nil {
		t.Fatal("expected error when all providers fail")
	}
}

func TestRouting_HealthAnyHealthy(t *testing.T) {
	r := NewRoutingProvider(nil,
		stubProvider{name: "a", err: errors.New("down")},
		stubProvider{name: "b"}) // healthy
	if err := r.Health(context.Background()); err != nil {
		t.Errorf("router should be healthy when any provider is, got: %v", err)
	}
}
