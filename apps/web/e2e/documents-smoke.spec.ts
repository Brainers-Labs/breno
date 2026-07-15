import { test, expect } from '@playwright/test';

// Documents smoke: the page must render inside the app shell (sidebar nav)
// and its content must be legible — it previously shipped without
// DashboardLayout and dark-themed, so it had no nav and white-on-white text.

test('documents page renders in the app shell with a legible list', async ({ page }) => {
  await page.context().addCookies([
    { name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' },
  ]);
  // The AuthProvider's silent refresh hits /api/auth/refresh; with only the
  // fake e2e cookie it would 401 and (since the expiry-redirect fix) send the
  // page to /login mid-test. Mock a benign success so the session persists.
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );

  await page.route('**/api/documents', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: [
          {
            id: 'doc-1',
            org_id: 'o1',
            title: 'testdoc.txt',
            status: 'completed',
            content_hash: '8a205953c4736ade160d13dfa22715a7',
            created_at: new Date().toISOString(),
            updated_at: new Date().toISOString(),
          },
        ],
      }),
    })
  );

  await page.goto('/documents');

  // App shell: the sidebar nav must be present (regression — page had none).
  // .first() handles React 19.2's brief streamed-reveal DOM duplication.
  await expect(page.locator('aside').first()).toBeVisible();
  await expect(page.getByRole('link', { name: 'Dashboard' }).first()).toBeVisible();

  // Page content renders from the real document contract.
  await expect(page.getByText('Knowledge Base').first()).toBeVisible();
  await expect(page.getByText('testdoc.txt').first()).toBeVisible();
  await expect(page.getByText('Completed').first()).toBeVisible();
  // Stats row (Total Documents = 1).
  await expect(page.getByText('Total Documents').first()).toBeVisible();
});
