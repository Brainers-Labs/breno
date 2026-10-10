import { context, propagation } from '@opentelemetry/api';

// outboundTraceHeaders returns the W3C trace context that carries the current
// server span to the Go API — `traceparent`, plus `baggage` when there is any.
//
// This is what joins the BFF hop to the API hop in Tempo: without it the API's
// server span (apps/api/internal/middleware/tracing.go) starts a new trace
// root, and a single user action shows up as two unrelated traces.
//
// It is deliberately silent when tracing is unconfigured: the global
// propagator is a no-op until instrumentation.node.ts registers one, so the
// call returns nothing and no header rides along. Nothing here needs a guard
// on the environment — the SDK's own state is the guard.
export function outboundTraceHeaders(): Record<string, string> {
  const carrier: Record<string, string> = {};
  // inject() writes nothing when the active context holds no valid span, which
  // is the case for every request when tracing is off.
  propagation.inject(context.active(), carrier);
  return carrier;
}
