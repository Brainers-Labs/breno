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

// TestInit_WithEndpointSetSucceeds is the regression test for a bug that made
// the whole API refuse to boot: whenever OTEL_EXPORTER_OTLP_ENDPOINT was set —
// that is, in every environment that actually wanted traces — Init returned
// "build resource: conflicting Schema URL" and the process exited. Nothing
// exercised Init, so nothing noticed.
//
// The endpoint points at a port nothing is listening on: otlptracehttp.New
// dials lazily, so Init must still succeed. Tracing is allowed to be the thing
// that fails to reach a collector; it is not allowed to be the thing that
// stops the API from serving.
func TestInit_WithEndpointSetSucceeds(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "http://127.0.0.1:4318")
	// Both of these are set in docker-compose.e2e.yml and in the k8s
	// manifests. OTEL_SERVICE_NAME is not decoration: it makes
	// resource.Environment() contribute a schema-URL-bearing resource, which
	// is the other half of the conflict. Without it the bug does not
	// reproduce, which is how it survived a green suite the first time.
	t.Setenv("OTEL_SERVICE_NAME", "breno-api")

	shutdown, err := Init(context.Background(), "breno-api", "test", "test")
	if err != nil {
		t.Fatalf("Init with OTEL_EXPORTER_OTLP_ENDPOINT set: %v", err)
	}
	if shutdown == nil {
		t.Fatal("Init returned a nil shutdown func")
	}

	// The provider it installed must be the real one, not the no-op default.
	// Probed before shutdown: after Shutdown the SDK stops handing out spans.
	_, sp := Start(context.Background(), "probe")
	valid := sp.SpanContext().TraceID().IsValid()
	sp.End()
	if !valid {
		t.Error("Start produced no trace id after Init configured a provider")
	}

	if err := shutdown(context.Background()); err != nil {
		t.Errorf("shutdown: %v", err)
	}
}

// TestInit_NoEndpointIsNoop pins the documented "local development needs no
// collector" behaviour.
func TestInit_NoEndpointIsNoop(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")

	shutdown, err := Init(context.Background(), "breno-api", "test", "test")
	if err != nil {
		t.Fatalf("Init without an endpoint: %v", err)
	}
	if shutdown == nil {
		t.Fatal("Init returned a nil shutdown func")
	}
	if err := shutdown(context.Background()); err != nil {
		t.Errorf("shutdown: %v", err)
	}
}
