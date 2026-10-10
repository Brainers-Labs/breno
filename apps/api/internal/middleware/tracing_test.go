package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

func withRecorder(t *testing.T) *tracetest.SpanRecorder {
	t.Helper()
	rec := tracetest.NewSpanRecorder()
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)))
	t.Cleanup(func() { otel.SetTracerProvider(prev) })
	return rec
}

func spanAttrs(sp sdktrace.ReadOnlySpan) map[string]any {
	attrs := map[string]any{}
	for _, kv := range sp.Attributes() {
		attrs[string(kv.Key)] = kv.Value.AsInterface()
	}
	return attrs
}

// TestTracingNamesSpanByRoutePattern is the core contract: one server span per
// request, renamed to "<METHOD> <route>" once chi resolves the pattern, so the
// waterfall shows the route and not the raw path with ids in it.
func TestTracingNamesSpanByRoutePattern(t *testing.T) {
	rec := withRecorder(t)

	r := chi.NewRouter()
	r.Use(Tracing)
	r.Get("/api/v1/things/{id}", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/things/42", nil))

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(spans))
	}
	sp := spans[0]
	if sp.Name() != "GET /api/v1/things/{id}" {
		t.Errorf("span name = %q, want GET /api/v1/things/{id}", sp.Name())
	}
	if sp.SpanKind() != trace.SpanKindServer {
		t.Errorf("span kind = %v, want server", sp.SpanKind())
	}
	attrs := spanAttrs(sp)
	if attrs["http.route"] != "/api/v1/things/{id}" {
		t.Errorf("http.route = %v", attrs["http.route"])
	}
	if attrs["http.response.status_code"] != int64(http.StatusOK) {
		t.Errorf("status code attr = %v", attrs["http.response.status_code"])
	}
	if attrs["http.request.method"] != http.MethodGet {
		t.Errorf("method attr = %v", attrs["http.request.method"])
	}
}

// TestTracingMarks5xxAsError checks the error signal SLO alerts are built on.
func TestTracingMarks5xxAsError(t *testing.T) {
	rec := withRecorder(t)

	r := chi.NewRouter()
	r.Use(Tracing)
	r.Get("/boom", func(w http.ResponseWriter, req *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	r.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/boom", nil))

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(spans))
	}
	if spans[0].Status().Code.String() != "Error" {
		t.Errorf("5xx span status = %v, want Error", spans[0].Status())
	}
}

// TestTracingContinuesUpstreamTrace proves a BFF-forwarded traceparent joins
// the same trace, which is what makes an end-to-end BFF -> API trace possible.
func TestTracingContinuesUpstreamTrace(t *testing.T) {
	rec := withRecorder(t)
	// tracing.Init installs this propagator in production; the test mirrors it.
	prevProp := otel.GetTextMapPropagator()
	otel.SetTextMapPropagator(propagation.TraceContext{})
	t.Cleanup(func() { otel.SetTextMapPropagator(prevProp) })

	const upstreamTrace = "4bf92f3577b34da6a3ce929d0e0e4736"
	r := chi.NewRouter()
	r.Use(Tracing)
	r.Get("/api/v1/x", func(w http.ResponseWriter, req *http.Request) { w.WriteHeader(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/api/v1/x", nil)
	req.Header.Set("traceparent", "00-"+upstreamTrace+"-00f067aa0ba902b7-01")
	r.ServeHTTP(httptest.NewRecorder(), req)

	spans := rec.Ended()
	if len(spans) != 1 {
		t.Fatalf("ended spans = %d, want 1", len(spans))
	}
	if got := spans[0].SpanContext().TraceID().String(); got != upstreamTrace {
		t.Errorf("trace id = %s, want upstream %s (propagation broken)", got, upstreamTrace)
	}
}

// TestTracingIsNoOpWithoutProvider pins the design constraint: with the default
// global provider (no collector), the middleware records nothing and must not
// panic or alter the request.
func TestTracingIsNoOpWithoutProvider(t *testing.T) {
	prev := otel.GetTracerProvider()
	otel.SetTracerProvider(noop.NewTracerProvider())
	t.Cleanup(func() { otel.SetTracerProvider(prev) })

	h := Tracing(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { w.WriteHeader(http.StatusOK) }))
	rw := httptest.NewRecorder()
	h.ServeHTTP(rw, httptest.NewRequest(http.MethodGet, "/anything", nil))
	if rw.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rw.Code)
	}
}
