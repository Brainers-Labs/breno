// OpenTelemetry for the BFF (Phase 10E).
//
// The API has been traced end to end since 10E — server span, ask pipeline
// stages, DB, LLM calls — but the hop in front of it was not instrumented at
// all, so every trace began at the API and the browser's request was
// invisible. This closes that hop: a server span per BFF request, whose W3C
// traceparent is forwarded on to the Go API (lib/server/backend.ts), where
// apps/api/internal/middleware/tracing.go already extracts an upstream
// context. One trace then covers HTTP → BFF → API → ask stages → DB → LLM.
//
// Gated on OTEL_EXPORTER_OTLP_ENDPOINT, exactly as the API side is
// (apps/api/internal/observability/tracing): with no collector configured the
// SDK is never constructed, no span is recorded, and no header is forwarded —
// local development and CI pay nothing for it.

import { registerInstrumentations } from '@opentelemetry/instrumentation';
import { HttpInstrumentation } from '@opentelemetry/instrumentation-http';
import { OTLPTraceExporter } from '@opentelemetry/exporter-trace-otlp-http';
import { resourceFromAttributes } from '@opentelemetry/resources';
import { BatchSpanProcessor, NodeTracerProvider } from '@opentelemetry/sdk-trace-node';
import {
  ATTR_DEPLOYMENT_ENVIRONMENT_NAME,
  ATTR_SERVICE_NAME,
} from '@opentelemetry/semantic-conventions';

export function startTracing(): void {
  // No collector, no tracing: the check is first so that an unconfigured
  // deployment never even loads the exporter.
  if (!process.env.OTEL_EXPORTER_OTLP_ENDPOINT) return;

  const provider = new NodeTracerProvider({
    resource: resourceFromAttributes({
      [ATTR_SERVICE_NAME]: 'breno-web',
      [ATTR_DEPLOYMENT_ENVIRONMENT_NAME]: process.env.NODE_ENV ?? 'development',
    }),
    // The exporter reads OTEL_EXPORTER_OTLP_ENDPOINT itself and appends
    // /v1/traces, so the endpoint is configured once, the same way on both
    // sides of the BFF (otlptracehttp does the same).
    spanProcessors: [new BatchSpanProcessor(new OTLPTraceExporter())],
  });

  // register() installs the AsyncLocalStorage context manager and the W3C
  // propagator (traceparent + baggage) — the same pair the Go API reads with,
  // so a traceparent written here is one its extractor understands.
  provider.register();

  registerInstrumentations({
    instrumentations: [
      new HttpInstrumentation({
        // Static assets are served by the same listener. A span for each would
        // drown out the requests an operator is actually looking at.
        ignoreIncomingRequestHook: (req) => (req.url ?? '').startsWith('/_next/'),
      }),
    ],
  });
}
