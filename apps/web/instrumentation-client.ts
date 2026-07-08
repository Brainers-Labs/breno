import * as Sentry from '@sentry/nextjs';

// Client error tracking (R2). Env-gated: without NEXT_PUBLIC_SENTRY_DSN the
// SDK never initializes and the app has zero telemetry footprint. The DSN is
// inlined at build time (NEXT_PUBLIC_*), so production images opt in via a
// build arg, not a runtime secret.
const dsn = process.env.NEXT_PUBLIC_SENTRY_DSN;

if (dsn) {
  Sentry.init({
    dsn,
    environment: process.env.NODE_ENV,
    // Errors only — no session replay, no performance sampling by default.
    tracesSampleRate: 0,
    // Tenant data must not leave the platform: strip anything that could
    // carry document text, queries, or credentials before an event ships.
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

export const onRouterTransitionStart = Sentry.captureRouterTransitionStart;
