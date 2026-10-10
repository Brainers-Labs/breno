// Package tracing initializes OpenTelemetry trace export. It is a no-op
// unless OTEL_EXPORTER_OTLP_ENDPOINT is set, so local development needs no
// collector running.
package tracing

import (
	"context"
	"fmt"
	"os"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

// Init configures the global tracer provider. The returned shutdown func
// flushes pending spans; call it on graceful shutdown.
func Init(ctx context.Context, serviceName, version, env string) (func(context.Context) error, error) {
	endpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	if endpoint == "" {
		return func(context.Context) error { return nil }, nil
	}

	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nil, fmt.Errorf("create OTLP exporter: %w", err)
	}

	// NewSchemaless, not NewWithAttributes(semconv.SchemaURL, ...): the SDK's
	// resource.Default() already carries a schema URL, and it is the one the
	// installed SDK version defines, which is not the version this package
	// imports. resource.Merge refuses two different non-empty schema URLs, so
	// naming ours here made Init fail — and with it the whole process — the
	// moment an endpoint was configured. The attributes are the same either
	// way; only the (empty) schema URL differs.
	res, err := resource.Merge(resource.Default(), resource.NewSchemaless(
		semconv.ServiceName(serviceName),
		semconv.ServiceVersion(version),
		semconv.DeploymentEnvironment(env),
	))
	if err != nil {
		return nil, fmt.Errorf("build resource: %w", err)
	}

	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter, sdktrace.WithBatchTimeout(5*time.Second)),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{}, propagation.Baggage{},
	))

	return provider.Shutdown, nil
}

const tracerName = "brainers"

// Start begins a span on the BrainersOS tracer. When tracing is unconfigured
// the global provider is a no-op, so this is safe to call unconditionally and
// costs nothing in that case. Callers must End() the returned span.
func Start(ctx context.Context, name string) (context.Context, trace.Span) {
	return otel.Tracer(tracerName).Start(ctx, name)
}
