import { test, expect } from '@playwright/test';

// Dashboard smoke: the stats grid must map the real /graph/statistics
// contract (total_entities, processing_success_rate) — the previous code
// read nodeCount/total_nodes/score, none of which the API returns, so the
// Entities and Knowledge Score tiles were permanently zero.

test('stats grid maps real statistics fields to the tiles', async ({ page }) => {
  await page.context().addCookies([
    { name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' },
  ]);

  await page.route('**/api/graph/statistics', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: { total_entities: 42, processing_success_rate: 0.85, total_relationships: 61 },
      }),
    })
  );
  await page.route('**/api/documents', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: [{ id: '1' }, { id: '2' }, { id: '3' }] }),
    })
  );

  await page.goto('/dashboard');

  // Extracted Entities → total_entities (42), not the old always-0 mapping.
  await expect(page.getByText('42', { exact: true })).toBeVisible();
  // Knowledge Score → processing_success_rate * 100 → 85.0.
  await expect(page.getByText('85.0', { exact: true })).toBeVisible();
  // Document Registry → array length (3).
  await expect(page.getByText('3', { exact: true }).first()).toBeVisible();
});
