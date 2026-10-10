import { test, expect } from '@playwright/test';

// Memory engine smoke (P2.6). Network-mocked: health tiles, recall round
// trip, patterns list, and the consolidate action.

test('memory page recalls records and consolidates', async ({ page }) => {
  await page.context().addCookies([
    { name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' },
  ]);
  // The AuthProvider's silent refresh hits /api/auth/refresh; with only the
  // fake e2e cookie it would 401 and (since the expiry-redirect fix) send the
  // page to /login mid-test. Mock a benign success so the session persists.
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );

  await page.route('**/api/memory/metrics', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: { total_records: 42, active_records: 39, avg_confidence: 0.81, avg_decay: 0.12, by_layer: { semantic: 30, episodic: 12 } },
      }),
    })
  );
  await page.route('**/api/memory/patterns', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: [
          { id: 'pat1', pattern_name: 'Approval bottleneck', description: 'Legal review delays contract workflows by ~2 days', pattern_type: 'bottleneck', created_at: new Date().toISOString() },
        ],
      }),
    })
  );
  let recalled: { layer?: string; query?: string } | null = null;
  await page.route('**/api/memory/recall', async (route) => {
    recalled = route.request().postDataJSON();
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: [
          { id: 'm1', layer: 'semantic', key: 'vacation-policy', value: '30 days annual leave', status: 'active', confidence: 0.92, usage_count: 7 },
        ],
      }),
    });
  });
  let consolidated = false;
  await page.route('**/api/memory/consolidate', async (route) => {
    consolidated = true;
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { merged: 3 } }) });
  });

  await page.goto('/memory');

  await page.getByRole('button', { name: /workspace memory/i }).first().click();
  await expect(page.getByText('42').first()).toBeVisible();
  await expect(page.getByText('Approval bottleneck').first()).toBeVisible();

  await page.getByPlaceholder(/what does this workspace remember/i).first().fill('vacation policy');
  await page.getByRole('button', { name: /^recall$/i }).first().click();
  await expect(page.getByText('vacation-policy').first()).toBeVisible();
  expect(recalled!.layer).toBe('long_term');

  await page.getByRole('button', { name: /consolidate/i }).first().click();
  await expect.poll(() => consolidated).toBe(true);
});
