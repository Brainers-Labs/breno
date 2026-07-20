package services

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"company-brain/api/internal/ai/prompts"
	"company-brain/api/internal/metering"
)

func strptr(s string) *string { return &s }

func TestDepthFromCaptureMetadata(t *testing.T) {
	tests := []struct {
		name string
		raw  *string
		want prompts.Depth
	}{
		{"concise", strptr(`{"depth":"concise","source_url":"https://x.test"}`), prompts.DepthConcise},
		{"full-notes", strptr(`{"depth":"full-notes"}`), prompts.DepthFullNotes},
		{"detailed", strptr(`{"depth":"detailed"}`), prompts.DepthDetailed},
		{"unknown depth falls back", strptr(`{"depth":"wat"}`), prompts.DepthDetailed},
		{"no depth key", strptr(`{"source_url":"https://x.test"}`), prompts.DepthDetailed},
		{"malformed json", strptr(`{not json`), prompts.DepthDetailed},
		{"empty string", strptr(""), prompts.DepthDetailed},
		{"nil — a plain upload", nil, prompts.DepthDetailed},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := depthFromCaptureMetadata(tc.raw); got != tc.want {
				t.Errorf("depthFromCaptureMetadata() = %q, want %q", got, tc.want)
			}
		})
	}
}

// The depth chosen at the API must survive into capture_metadata, which is the
// seam the pipeline reads it back from.
func TestQueueCapturePersistsDepthForThePipeline(t *testing.T) {
	docRepo := &mockDocRepo{}
	svc := NewCaptureService(docRepo, &mockEvRepo{}, &mockJobRepo{}, metering.NewService(nil), &mockTranscriber{},
		slog.New(slog.NewTextHandler(os.Stdout, nil)))

	doc, _, err := svc.QueueCapture(context.Background(), "test-org", "https://example.com/a", "full-notes", nil)
	if err != nil {
		t.Fatalf("queue failed: %v", err)
	}
	if got := depthFromCaptureMetadata(doc.CaptureMetadata); got != prompts.DepthFullNotes {
		t.Errorf("depth round-tripped as %q, want full-notes", got)
	}
}
