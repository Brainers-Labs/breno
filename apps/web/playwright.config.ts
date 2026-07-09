import { defineConfig, devices } from '@playwright/test';

// Smoke E2E. Runs the built app via `next start` and drives real browser flows
// with the backend mocked at the network layer (route interception), so it is
// fast and non-flaky and needs no live API/DB.
export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  reporter: 'line',
  use: {
    baseURL: 'http://localhost:3100',
    trace: 'on-first-retry',
  },
  projects: [
    { name: 'chromium', use: { ...devices['Desktop Chrome'] } },
  ],
  webServer: {
    // Build + serve under a dedicated distDir (.next-e2e) so this never
    // clobbers the `.next` a local `next dev` server (e.g. the docker dev
    // stack) is using — a shared dir leaves the dev server serving HTML whose
    // hashed CSS chunks 404 (unstyled page). Dedicated port too, so the smoke
    // never latches onto an app already bound to Next's default 3000.
    command: 'NEXT_DIST_DIR=.next-e2e npm run build && NEXT_DIST_DIR=.next-e2e PORT=3100 npm run start',
    url: 'http://localhost:3100/login',
    reuseExistingServer: false,
    timeout: 180_000,
  },
});
