// Client error tracking (R2). Env-gated: without NEXT_PUBLIC_SENTRY_DSN the
// SDK never initializes. The DSN is inlined at build time (NEXT_PUBLIC_*),
// so production images opt in via a build arg, not a runtime secret.
//
// `@sentry/nextjs` was previously a static top-level import — its client SDK
// is ~127KB gzipped, one of the single largest chunks shipped to every page,
// and NEXT_PUBLIC_SENTRY_DSN has never actually been wired as a Docker build
// arg in infra/docker/frontend/Dockerfile.prod, so it was 100% dead weight:
// downloaded and parsed on every page load for zero functional benefit
// (Sentry.init never ran without a dsn). A dynamic import means the SDK is
// never even requested when disabled, matching what the old comment here
// claimed ("zero telemetry footprint") but the bundle didn't actually do.
const dsn = process.env.NEXT_PUBLIC_SENTRY_DSN;

// Next's client router calls this export directly on every transition, so it
// must exist synchronously — routed through a mutable handler that's a no-op
// until (and unless) the dynamic import below actually resolves.
let transitionHandler: ((href: string, navigationType: string) => void) | undefined;
export function onRouterTransitionStart(href: string, navigationType: string) {
  transitionHandler?.(href, navigationType);
}

if (dsn) {
  import('@sentry/nextjs').then((Sentry) => {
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
    transitionHandler = Sentry.captureRouterTransitionStart;
  });
}
