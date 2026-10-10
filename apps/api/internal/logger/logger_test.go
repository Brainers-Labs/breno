package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

// newSpanContext installs a real (recording) tracer provider for the duration
// of the test and returns a context holding a started span plus the trace id
// every record logged with that context must carry.
func newSpanContext(t *testing.T) (context.Context, string) {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })

	ctx, span := otel.Tracer("logger-test").Start(context.Background(), "op")
	t.Cleanup(func() { span.End() })
	return ctx, span.SpanContext().TraceID().String()
}

// TestTraceHandler_AddsTraceIDToTextHandler proves a call made through a
// context carrying a span writes trace_id into the human-readable format.
func TestTraceHandler_AddsTraceIDToTextHandler(t *testing.T) {
	ctx, want := newSpanContext(t)

	var buf bytes.Buffer
	log := slog.New(NewTraceHandler(slog.NewTextHandler(&buf, nil)))
	log.InfoContext(ctx, "job done", "job_id", "j-1")

	out := buf.String()
	if !strings.Contains(out, "trace_id="+want) {
		t.Fatalf("text output missing trace_id=%s: %q", want, out)
	}
	if !strings.Contains(out, "job_id=j-1") {
		t.Fatalf("text output lost its own attributes: %q", out)
	}
}

// TestTraceHandler_AddsTraceIDToJSONHandler proves the same for the
// production JSON format.
func TestTraceHandler_AddsTraceIDToJSONHandler(t *testing.T) {
	ctx, want := newSpanContext(t)

	var buf bytes.Buffer
	log := slog.New(NewTraceHandler(slog.NewJSONHandler(&buf, nil)))
	log.WarnContext(ctx, "sync slow", "connector_id", "c-1")

	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v (%q)", err, buf.String())
	}
	if got["trace_id"] != want {
		t.Fatalf("json trace_id = %v, want %s", got["trace_id"], want)
	}
	if got["connector_id"] != "c-1" {
		t.Fatalf("json lost its own attributes: %v", got)
	}
}

// TestTraceHandler_AddsNothingWithoutSpan proves a call with no span in the
// context is unchanged — no trace_id key appears at all.
func TestTraceHandler_AddsNothingWithoutSpan(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler func(*bytes.Buffer) slog.Handler
	}{
		{"text", func(b *bytes.Buffer) slog.Handler { return slog.NewTextHandler(b, nil) }},
		{"json", func(b *bytes.Buffer) slog.Handler { return slog.NewJSONHandler(b, nil) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			log := slog.New(NewTraceHandler(tc.handler(&buf)))
			log.InfoContext(context.Background(), "no trace here", "k", "v")

			if strings.Contains(buf.String(), "trace_id") {
				t.Fatalf("expected no trace_id, got %q", buf.String())
			}
			if !strings.Contains(buf.String(), "no trace here") {
				t.Fatalf("message was dropped: %q", buf.String())
			}
		})
	}
}

// TestTraceHandler_AddsNothingForInvalidSpan proves the zero span context — the
// shape the global no-op provider produces when tracing is unconfigured — adds
// nothing.
func TestTraceHandler_AddsNothingForInvalidSpan(t *testing.T) {
	ctx := trace.ContextWithSpanContext(context.Background(), trace.SpanContext{})

	var buf bytes.Buffer
	log := slog.New(NewTraceHandler(slog.NewJSONHandler(&buf, nil)))
	log.ErrorContext(ctx, "boom")

	if strings.Contains(buf.String(), "trace_id") {
		t.Fatalf("invalid span context must add nothing, got %q", buf.String())
	}
}

// TestTraceHandler_ForwardsAttrsAndGroups proves WithAttrs/WithGroup survive
// the wrapper: accumulated attributes and groups still reach the inner
// handler, alongside the injected trace_id.
func TestTraceHandler_ForwardsAttrsAndGroups(t *testing.T) {
	ctx, want := newSpanContext(t)

	var buf bytes.Buffer
	log := slog.New(NewTraceHandler(slog.NewJSONHandler(&buf, nil))).
		With("request_id", "r-1").
		WithGroup("job")
	log.InfoContext(ctx, "started", "job_id", "j-1")

	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("output is not valid JSON: %v (%q)", err, buf.String())
	}
	if got["request_id"] != "r-1" {
		t.Fatalf("With attribute lost: %v", got)
	}
	group, ok := got["job"].(map[string]any)
	if !ok {
		t.Fatalf("WithGroup lost: %v", got)
	}
	// The handler is inside the "job" group when it adds the trace id, so the
	// record attribute (like job_id) lands under that group.
	if group["trace_id"] != want {
		t.Fatalf("grouped trace_id = %v, want %s (full: %v)", group["trace_id"], want, got)
	}
	if group["job_id"] != "j-1" {
		t.Fatalf("grouped attribute lost: %v", group)
	}
}
