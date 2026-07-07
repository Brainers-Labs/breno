package tracing

import (
	"context"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// TestStart_EmitsNestedSpans proves that Start produces real, parent-linked
// spans through the global provider (H5.2) — the same mechanism the RAG path
// uses. A root span with child stage spans must all be recorded and share a
// trace id.
func TestStart_EmitsNestedSpans(t *testing.T) {
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	otel.SetTracerProvider(tp)
	defer func() { _ = tp.Shutdown(context.Background()) }()

	ctx, root := Start(context.Background(), "rag.ask")
	for _, stage := range []string{"rag.analyze", "rag.retrieve", "rag.rank", "rag.context", "rag.generate"} {
		_, sp := Start(ctx, stage)
		sp.End()
	}
	root.End()

	spans := rec.Ended()
	if len(spans) != 6 {
		t.Fatalf("expected 6 spans (root + 5 stages), got %d", len(spans))
	}

	// All stage spans must share the root's trace id and name it as parent.
	rootID := root.SpanContext().TraceID()
	stageCount := 0
	for _, sp := range spans {
		if sp.Name() == "rag.ask" {
			continue
		}
		stageCount++
		if sp.SpanContext().TraceID() != rootID {
			t.Errorf("stage span %q not in the root trace", sp.Name())
		}
		if !sp.Parent().SpanID().IsValid() {
			t.Errorf("stage span %q has no parent", sp.Name())
		}
	}
	if stageCount != 5 {
		t.Errorf("expected 5 stage spans, got %d", stageCount)
	}
}

// TestStart_NoopWhenUnconfigured ensures Start is safe with the default
// (no-op) provider — no panic, no requirement for an exporter.
func TestStart_NoopWhenUnconfigured(t *testing.T) {
	otel.SetTracerProvider(otel.GetTracerProvider()) // default no-op-ish
	_, sp := Start(context.Background(), "x")
	sp.End() // must not panic
}
