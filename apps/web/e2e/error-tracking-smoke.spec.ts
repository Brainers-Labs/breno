import { test, expect } from '@playwright/test';

// Error-tracking smoke (R2). The build under test has no DSN, so the SDK
// must be completely inert: the app works normally and not a single request
// leaves toward a telemetry ingest host.
test('sentry SDK is inert without a DSN', async ({ page }) => {
  const telemetryRequests: string[] = [];
  page.on('request', (req) => {
    const url = req.url();
    if (/sentry|ingest\./i.test(url)) telemetryRequests.push(url);
  });

  await page.context().addCookies([
    { name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' },
  ]);
  // The AuthProvider's silent refresh hits /api/auth/refresh; with only the
  // fake e2e cookie it would 401 and (since the expiry-redirect fix) send the
  // page to /login mid-test. Mock a benign success so the session persists.
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );
  await page.route('**/api/trust/**', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
  );

  await page.goto('/trust');
  await expect(page.getByText('Evidence & Trust Console').first()).toBeVisible();
  await page.waitForTimeout(500);

  expect(telemetryRequests).toEqual([]);
});
