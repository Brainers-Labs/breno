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
    // Dedicated port so the smoke never latches onto an unrelated app already
    // bound to Next's default 3000.
    command: 'PORT=3100 npm run start',
    url: 'http://localhost:3100/login',
    reuseExistingServer: false,
    timeout: 120_000,
  },
});
