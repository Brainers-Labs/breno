package middleware

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

// Tracing opens one OpenTelemetry server span per inbound HTTP request, so the
// whole request — routing, auth, the handler, and the DB and model calls it
// makes — shares a single trace. Upstream trace context (traceparent /
// baggage) is extracted from the request headers, so a BFF that is itself
// instrumented joins the same trace as the API it calls.
//
// The span is renamed to "<METHOD> <route>" once chi has resolved the route
// pattern, so waterfalls show the route (e.g. "POST /api/v1/search/ask"), not
// the raw path with ids in it. Method, route, status code and trace id ride as
// attributes; a 5xx marks the span as an error.
//
// It is a no-op unless tracing is configured: otel's global provider records
// nothing without a collector, so local development and CI are unaffected.
func Tracing(next http.Handler) http.Handler {
	tracer := otel.Tracer("brainers/http")
	prop := otel.GetTextMapPropagator()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Continue an upstream trace when the caller forwarded one.
		ctx := prop.Extract(r.Context(), propagation.HeaderCarrier(r.Header))
		ctx, span := tracer.Start(ctx, r.Method+" "+r.URL.Path,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(
				semconv.HTTPRequestMethodKey.String(r.Method),
				semconv.URLPathKey.String(r.URL.Path),
			),
		)
		defer span.End()

		rw := NewResponseWriterWrapper(w)
		next.ServeHTTP(rw, r.WithContext(ctx))

		route := "unmatched"
		if rctx := chi.RouteContext(r.Context()); rctx != nil {
			if p := rctx.RoutePattern(); p != "" {
				route = p
			}
		}
		// Set the name after routing so it is the low-cardinality pattern.
		span.SetName(r.Method + " " + route)
		attrs := []attribute.KeyValue{
			semconv.HTTPRouteKey.String(route),
			semconv.HTTPResponseStatusCodeKey.Int(rw.StatusCode),
		}
		if sc := span.SpanContext(); sc.IsValid() {
			attrs = append(attrs, attribute.String("brainers.trace_id", sc.TraceID().String()))
		}
		span.SetAttributes(attrs...)
		if rw.StatusCode >= 500 {
			span.SetStatus(codes.Error, http.StatusText(rw.StatusCode))
		}
	})
}
