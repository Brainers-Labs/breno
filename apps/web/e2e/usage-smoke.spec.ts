import { test, expect } from '@playwright/test';

// Usage dashboard smoke (P2.4). Network-mocked: tiles render per metric and
// the range selector re-queries with the chosen window.

test('usage dashboard renders rollups and re-queries on range change', async ({ page }) => {
  await page.context().addCookies([
    { name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' },
  ]);
  // The AuthProvider's silent refresh hits /api/auth/refresh; with only the
  // fake e2e cookie it would 401 and (since the expiry-redirect fix) send the
  // page to /login mid-test. Mock a benign success so the session persists.
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );

  const seenWindows: string[] = [];
  await page.route('**/api/usage**', (route) => {
    const url = new URL(route.request().url());
    seenWindows.push(url.searchParams.get('days') || '');
    return route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: {
          since: new Date().toISOString(),
          usage: [
            { metric: 'rag_query', total: 412 },
            { metric: 'llm_tokens', total: 90210 },
            { metric: 'document_ingest', total: 37 },
          ],
        },
      }),
    });
  });

  await page.goto('/admin/usage');
  await expect(page.getByText('Organization Usage').first()).toBeVisible();
  await expect(page.getByText('412').first()).toBeVisible();
  await expect(page.getByText('90,210').first()).toBeVisible();

  await page.getByRole('button', { name: '7d' }).first().click();
  await expect.poll(() => seenWindows.includes('7')).toBe(true);
});
