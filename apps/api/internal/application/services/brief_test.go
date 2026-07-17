package services

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"testing"

	"company-brain/api/internal/ai/prompts"
	"company-brain/api/internal/ai/providers"
)

// briefProvider returns a canned brief and records what it was asked.
type briefProvider struct {
	reply  string
	err    error
	lastPr providers.GenerateRequest
	calls  int
}

func (p *briefProvider) Generate(ctx context.Context, req providers.GenerateRequest) (providers.GenerateResponse, error) {
	p.calls++
	p.lastPr = req
	if p.err != nil {
		return providers.GenerateResponse{}, p.err
	}
	return providers.GenerateResponse{Content: p.reply}, nil
}
func (p *briefProvider) Name() string                     { return "test" }
func (p *briefProvider) Health(ctx context.Context) error { return nil }

func newBriefPipeline(p providers.ModelProvider) *AIPipelineService {
	return &AIPipelineService{
		provider: p,
		log:      slog.New(slog.NewTextHandler(os.Stdout, nil)),
	}
}

var sectionSummaries = []string{
	"This chunk describes the syntax of the Go programming language.",
	"This document chunk outlines the type system of Go.",
	"This chunk describes Go's concurrency primitives, goroutines and channels.",
}

func TestBriefReducesSectionsIntoOneDocumentBrief(t *testing.T) {
	p := &briefProvider{reply: "Go's design in brief\n\n- Simple syntax\n- Static types\n- Goroutines"}
	svc := newBriefPipeline(p)

	got := svc.briefFromSummaries(context.Background(), "Go", sectionSummaries, prompts.DepthDetailed)

	if p.calls != 1 {
		t.Errorf("provider called %d times, want 1", p.calls)
	}
	if !strings.HasPrefix(got, "Go's design in brief") {
		t.Errorf("brief = %q, want the model's titled brief", got)
	}
	// The stutter the reduce exists to remove must be gone.
	if strings.Contains(got, "chunk") {
		t.Errorf("the brief still says 'chunk': %q", got)
	}
}

// Extraction that already succeeded must not be thrown away because a
// presentation call failed — a rate limit is the common case.
func TestBriefFallsBackWhenTheModelFails(t *testing.T) {
	p := &briefProvider{err: fmt.Errorf("rate limit exceeded")}
	svc := newBriefPipeline(p)

	got := svc.briefFromSummaries(context.Background(), "Go", sectionSummaries, prompts.DepthDetailed)

	if got == "" {
		t.Fatal("a failed reduce must fall back, not return nothing")
	}
	if !strings.Contains(got, "concurrency primitives") {
		t.Errorf("fallback lost the section summaries: %q", got)
	}
}

func TestBriefFallsBackOnEmptyReply(t *testing.T) {
	p := &briefProvider{reply: "   "}
	svc := newBriefPipeline(p)

	if got := svc.briefFromSummaries(context.Background(), "Go", sectionSummaries, prompts.DepthDetailed); !strings.Contains(got, "syntax") {
		t.Errorf("an empty reply must fall back to the sections, got %q", got)
	}
}

// One section is already about the document: reducing it would spend a call to
// rewrite a single sentence.
func TestBriefSkipsTheCallForASingleSection(t *testing.T) {
	p := &briefProvider{reply: "should not be used"}
	svc := newBriefPipeline(p)

	got := svc.briefFromSummaries(context.Background(), "Go", sectionSummaries[:1], prompts.DepthDetailed)

	if p.calls != 0 {
		t.Errorf("provider called %d times for a single section, want 0", p.calls)
	}
	if got != sectionSummaries[0] {
		t.Errorf("got %q", got)
	}
}

func TestBriefOnNoSections(t *testing.T) {
	p := &briefProvider{reply: "x"}
	svc := newBriefPipeline(p)

	if got := svc.briefFromSummaries(context.Background(), "Go", nil, prompts.DepthDetailed); got != "" {
		t.Errorf("got %q, want empty", got)
	}
	if p.calls != 0 {
		t.Error("no sections must not call the model")
	}
}

// Depth must reach the reduce, or the selector stops at the chunk stage.
func TestBriefPromptVariesWithDepth(t *testing.T) {
	seen := map[string]bool{}
	for _, d := range []prompts.Depth{prompts.DepthConcise, prompts.DepthDetailed, prompts.DepthFullNotes} {
		p := &briefProvider{reply: "t\n\nb"}
		svc := newBriefPipeline(p)
		svc.briefFromSummaries(context.Background(), "Go", sectionSummaries, d)
		seen[p.lastPr.UserPrompt] = true
	}
	if len(seen) != 3 {
		t.Errorf("got %d distinct reduce prompts across depths, want 3", len(seen))
	}
}
