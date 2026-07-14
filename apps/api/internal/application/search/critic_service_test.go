package search

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"company-brain/api/internal/ai/providers"
)

type stubProvider struct {
	content string
	err     error
}

func (s *stubProvider) Generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	if s.err != nil {
		return providers.GenerateResponse{}, s.err
	}
	return providers.GenerateResponse{Content: s.content}, nil
}
func (s *stubProvider) Health(ctx context.Context) error { return nil }
func (s *stubProvider) Name() string                     { return "stub" }

func TestCriticVerify_ParsesFailVerdict(t *testing.T) {
	c := NewCriticService(&stubProvider{content: `{"pass": false, "critique": "The draft invents a version number not present in the context."}`}, nil, testLogger())
	v := c.Verify(context.Background(), "q", "ctx", "draft")
	if v.Pass {
		t.Fatal("expected fail verdict")
	}
	if !strings.Contains(v.Critique, "invents a version") {
		t.Fatalf("critique lost: %q", v.Critique)
	}
}

func TestCriticVerify_ParsesFencedJSON(t *testing.T) {
	c := NewCriticService(&stubProvider{content: "```json\n{\"pass\": true, \"critique\": \"\"}\n```"}, nil, testLogger())
	if v := c.Verify(context.Background(), "q", "ctx", "draft"); !v.Pass {
		t.Fatal("expected pass verdict from fenced JSON")
	}
}

func TestCriticVerify_DegradesToPassOnProviderError(t *testing.T) {
	c := NewCriticService(&stubProvider{err: errors.New("provider down")}, nil, testLogger())
	if v := c.Verify(context.Background(), "q", "ctx", "draft"); !v.Pass {
		t.Fatal("critic must never break the answer path: provider errors pass by default")
	}
}

func TestCriticVerify_DegradesToPassOnGarbage(t *testing.T) {
	c := NewCriticService(&stubProvider{content: "I think the answer looks fine!"}, nil, testLogger())
	if v := c.Verify(context.Background(), "q", "ctx", "draft"); !v.Pass {
		t.Fatal("unparseable verdicts pass by default")
	}
}

func TestRegenerationPrompt_CarriesCritiqueAndContext(t *testing.T) {
	c := NewCriticService(&stubProvider{}, nil, testLogger())
	p := c.RegenerationPrompt("the question", "the context", "claim X is unsupported")
	for _, want := range []string{"the question", "the context", "claim X is unsupported", "MUST fix"} {
		if !strings.Contains(p, want) {
			t.Fatalf("regeneration prompt missing %q", want)
		}
	}
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
