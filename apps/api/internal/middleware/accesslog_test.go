package middleware

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace/noop"

	"company-brain/api/internal/logger"
)

// withCapturedAccessLog points the middlewares' logger at a buffer wrapped in
// the same trace handler production installs (logger.InitLogger), and returns
// the buffer plus a restore func.
func withCapturedAccessLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := requestLogger
	requestLogger = func() *slog.Logger {
		return slog.New(logger.NewTraceHandler(slog.NewJSONHandler(&buf, nil)))
	}
	t.Cleanup(func() { requestLogger = prev })
	return &buf
}

// TestAccessLogCarriesTraceID is the regression test for a correlation gap
// that no unit test could see: logger.NewTraceHandler takes the span out of the
// *record's* context, and the handlers call log.Info / log.Error, which pass
// context.Background() — so the trace handler was correct, installed, and
// never once fired for the access log. Every other line in the system could
// carry a trace id while the one line an operator actually greps by hand
// could not.
//
// The server span is still live when RequestLogger writes: middleware.Tracing
// ends it after the inner chain returns, so passing r.Context() is enough.
func TestAccessLogCarriesTraceID(t *testing.T) {
	rec := withRecorder(t) // tracing_test.go
	buf := withCapturedAccessLog(t)

	prevProp := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(prevProp) })

	const upstream = "4bf92f3577b34da6a3ce929d0e0e4736"
	r := chi.NewRouter()
	// The production order (bootstrap.go): RequestID, then Tracing, then the
	// logger — so the access log has both ids and the trace is the caller's.
	r.Use(RequestID)
	r.Use(Tracing)
	r.Use(RequestLogger)
	r.Get("/api/v1/things/{id}", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/things/42", nil)
	req.Header.Set("traceparent", "00-"+upstream+"-00f067aa0ba902b7-01")
	r.ServeHTTP(httptest.NewRecorder(), req)

	// The trace must be the caller's, not a fresh root: that is what makes the
	// log line joinable to a trace started in the BFF or the browser.
	if spans := rec.Ended(); len(spans) != 1 || spans[0].SpanContext().TraceID().String() != upstream {
		t.Fatalf("server span did not continue the upstream trace: %v", rec.Ended())
	}

	line := buf.String()
	if line == "" {
		t.Fatal("RequestLogger wrote nothing; the capture is not wired to the middleware")
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(line), &got); err != nil {
		t.Fatalf("access log is not valid JSON: %v (%q)", err, line)
	}
	if got["msg"] != "Request completed" {
		t.Fatalf("captured the wrong record: %v", got)
	}
	if got["trace_id"] != upstream {
		t.Errorf("access log trace_id = %v, want %s (full line: %s)", got["trace_id"], upstream, line)
	}
	if got["request_id"] == nil || got["request_id"] == "" {
		t.Errorf("access log lost its request_id: %s", line)
	}
}

// TestAccessLogWithoutTracingIsUnchanged pins the other half: with no span in
// the context — what every request looks like when OTEL_EXPORTER_OTLP_ENDPOINT
// is unset — the line is exactly what it always was, with no empty trace_id
// key invented for it.
func TestAccessLogWithoutTracingIsUnchanged(t *testing.T) {
	prevProvider := otel.GetTracerProvider()
	otel.SetTracerProvider(noop.NewTracerProvider())
	t.Cleanup(func() { otel.SetTracerProvider(prevProvider) })

	buf := withCapturedAccessLog(t)

	r := chi.NewRouter()
	r.Use(Tracing)
	r.Use(RequestLogger)
	r.Get("/api/v1/things", func(w http.ResponseWriter, req *http.Request) {})

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/things", nil))

	var got map[string]any
	if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
		t.Fatalf("access log is not valid JSON: %v (%q)", err, buf.String())
	}
	if _, present := got["trace_id"]; present {
		t.Errorf("unconfigured tracing must add no trace_id, got %v", got)
	}
	if got["msg"] != "Request completed" {
		t.Errorf("record was altered: %v", got)
	}
}
