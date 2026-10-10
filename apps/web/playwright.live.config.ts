import { defineConfig, devices } from '@playwright/test';

// Live E2E. The opposite of playwright.config.ts (the mocked smoke suite):
// these specs drive the real Next.js app against a real Go API on a real
// Postgres, Redis and MinIO — the stack in docker-compose.e2e.yml. There is NO
// route interception anywhere in this directory; every request goes out.
//
// It is a separate project (own testDir, own dist dir, own port) so a live run
// can never collide with the smoke suite or a local `next dev`:
//   - the app is built into .next-e2e-live, not .next or .next-e2e;
//   - the server listens on 3200, not 3000 or 3100;
//   - the BFF is pointed at the e2e API on 8090 via NEXT_PUBLIC_API_URL.
//
// Run it through scripts/e2e-live.sh, which brings the stack up first and
// waits for it to be healthy. Running `npx playwright test -c
// playwright.live.config.ts` by itself fails at the first request with a clear
// connection error if that stack is not already up.

const WEB_PORT = process.env.E2E_WEB_PORT || '3200';
const API_URL = process.env.E2E_API_URL || 'http://localhost:8090/api/v1';

export default defineConfig({
  testDir: './e2e-live',
  // The flow is a sequence against shared, freshly-created state (an account,
  // an uploaded item, an export). One worker keeps it deterministic and — on a
  // machine already running other work — gentle.
  fullyParallel: false,
  workers: 1,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  // Ingesting a document and generating a grounded answer are both slow (the
  // answer makes several model calls); the default 30s is not enough.
  timeout: 240_000,
  expect: { timeout: 30_000 },
  reporter: process.env.CI ? [['github'], ['list']] : [['list']],
  use: {
    baseURL: `http://localhost:${WEB_PORT}`,
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
    video: 'retain-on-failure',
    // The live specs read this to talk to the API directly (setup/teardown
    // steps the UI does not expose as one click, e.g. mint an MCP token).
    extraHTTPHeaders: {},
  },
  projects: [{ name: 'live-chromium', use: { ...devices['Desktop Chrome'] } }],
  metadata: { apiURL: API_URL },
  webServer: {
    // Same shape as the smoke suite: build once into a dedicated dist dir,
    // then serve it. NEXT_PUBLIC_API_URL is read by the BFF route handlers at
    // runtime (server-side), so every /api/* proxy call reaches the e2e API.
    //
    // The variables go through `env`, not as `VAR=x cmd` prefixes: Playwright
    // spawns the command through the platform shell, and the prefix form is a
    // syntax error under cmd.exe on Windows. `env` is inherited by both the
    // build and the server, so this works identically on Windows, macOS and CI.
    command: 'npm run build && npm run start',
    env: {
      NEXT_DIST_DIR: '.next-e2e-live',
      NEXT_PUBLIC_API_URL: API_URL.replace(/\/api\/v1$/, ''),
      PORT: WEB_PORT,
      // Tracing is off unless an endpoint is set (instrumentation.node.ts
      // guards on this variable). The API runs in a container and reaches the
      // host as http://host.docker.internal:4318; this Next server runs on the
      // host, where that name does not resolve — hence its own variable. Set
      // to the host view (normally http://127.0.0.1:4318) to trace the BFF hop
      // in the same run; left unset, the value is blanked so the server never
      // inherits the API's unreachable endpoint.
      OTEL_EXPORTER_OTLP_ENDPOINT: process.env.E2E_WEB_OTEL_ENDPOINT ?? '',
      ...(process.env.E2E_WEB_OTEL_ENDPOINT
        ? { OTEL_SERVICE_NAME: process.env.E2E_WEB_OTEL_SERVICE_NAME ?? 'breno-web' }
        : {}),
    },
    url: `http://localhost:${WEB_PORT}/login`,
    reuseExistingServer: false,
    // This budget covers `npm run build && npm run start` and then the first
    // answer on /login — all of it, inside Playwright, before a single spec
    // runs. The build writes a whole Next dist dir (.next-e2e-live, ~1.1 GB on
    // a checkout that lives under OneDrive) and takes minutes on its own; at
    // 420s the suite timed out here and never reached a test, reporting a
    // webServer timeout rather than any real failure. 15 minutes is generous
    // enough to be about the specs, not the build.
    timeout: 900_000,
    stdout: 'pipe',
    stderr: 'pipe',
  },
});
