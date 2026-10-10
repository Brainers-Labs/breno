import * as Sentry from '@sentry/nextjs';

// Server/edge error tracking (R2), same env gate as the client: no DSN, no
// initialization, no telemetry. SENTRY_DSN (server) falls back to the public
// one so a single build arg configures both sides.
export async function register() {
  // Traces first, so the tracer provider is the global one before anything —
  // Sentry included — looks for it. The import is behind the runtime check
  // because the OpenTelemetry node SDK must never reach the edge bundle.
  if (process.env.NEXT_RUNTIME === 'nodejs') {
    const { startTracing } = await import('./instrumentation.node');
    startTracing();
  }

  const dsn = process.env.SENTRY_DSN || process.env.NEXT_PUBLIC_SENTRY_DSN;
  if (!dsn) return;

  Sentry.init({
    dsn,
    environment: process.env.NODE_ENV,
    tracesSampleRate: 0,
    beforeSend(event) {
      if (event.request) {
        delete event.request.cookies;
        delete event.request.headers;
        delete event.request.data;
        delete event.request.query_string;
      }
      return event;
    },
  });
}

export const onRequestError = Sentry.captureRequestError;
