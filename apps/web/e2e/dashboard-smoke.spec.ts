import { test, expect } from '@playwright/test';

// Dashboard smoke: the KPI overview must map the real backend contracts —
// Knowledge score from graph health overall_score, Entities from
// /graph/statistics total_entities, Documents from the documents list, and
// Open risks from trust conflict + alert counts.

test('KPI row maps real backend fields to the tiles', async ({ page }) => {
  await page.context().addCookies([
    { name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' },
  ]);
  // The AuthProvider's silent refresh hits /api/auth/refresh; with only the
  // fake e2e cookie it would 401 and (since the expiry-redirect fix) send the
  // page to /login mid-test. Mock a benign success so the session persists.
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );

  const json = (body: unknown) => ({
    status: 200,
    contentType: 'application/json',
    body: JSON.stringify(body),
  });

  await page.route('**/api/graph/statistics', (r) =>
    r.fulfill(json({ success: true, data: { total_entities: 47, total_relationships: 61, documents_processed: 3 } }))
  );
  await page.route('**/api/graph/health/history**', (r) =>
    r.fulfill(json({ success: true, data: [{ overall_score: 78 }, { overall_score: 82 }] }))
  );
  await page.route('**/api/graph/health', (r) =>
    r.fulfill(json({
      success: true,
      data: {
        knowledge_density: 0.8, doc_coverage: 0.9, freshness: 0.7,
        decision_confidence: 0.85, compliance_rate: 0.95, overall_score: 82,
      },
    }))
  );
  await page.route('**/api/documents', (r) =>
    r.fulfill(json({ success: true, data: [{ id: '1' }, { id: '2' }, { id: '3' }] }))
  );
  await page.route('**/api/trust/metrics', (r) =>
    r.fulfill(json({ success: true, data: { conflict_count: 3, alert_count: 2 } }))
  );

  await page.goto('/dashboard');

  // Knowledge score → round(overall_score) = 82.
  await expect(page.getByText('Knowledge score').first()).toBeVisible();
  await expect(page.getByText('82', { exact: true }).first()).toBeVisible();
  // Entities → total_entities = 47.
  await expect(page.getByText('47', { exact: true }).first()).toBeVisible();
  // Documents → array length = 3.
  await expect(page.getByText('3', { exact: true }).first()).toBeVisible();
  // Open risks → conflict_count + alert_count = 5.
  await expect(page.getByText('5', { exact: true }).first()).toBeVisible();
});
