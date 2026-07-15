import { test, expect } from '@playwright/test';

// Trust screen smoke (P2.1). Network-mocked like auth-smoke: exercises the
// real page, its three BFF fetches, and the conflict-resolve round trip.

const conflict = {
  id: 'c1',
  entity_id: 'policy-vacation',
  entity_type: 'policy',
  property_name: 'allowance',
  val_a: '20 days',
  source_a_id: 'slack-msg-1',
  source_a_type: 'slack',
  val_b: '30 days',
  source_b_id: 'pdf-doc-1',
  source_b_type: 'pdf',
  status: 'pending_review',
  created_at: new Date().toISOString(),
};

test.beforeEach(async ({ page }) => {
  // An authenticated session: middleware only checks the cookie's presence.
  await page.context().addCookies([
    { name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' },
  ]);
  // The AuthProvider's silent refresh hits /api/auth/refresh; with only the
  // fake e2e cookie it would 401 and (since the expiry-redirect fix) send the
  // page to /login mid-test. Mock a benign success so the session persists.
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );

  await page.route('**/api/trust/metrics', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: {
          avg_latency_ms: 420,
          avg_tokens: 900,
          avg_hallucination_rate: 0.04,
          total_queries: 128,
          conflict_count: 1,
          alert_count: 1,
        },
      }),
    })
  );
  await page.route('**/api/trust/alerts', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: [
          {
            id: 'a1',
            alert_type: 'conflict',
            severity: 'medium',
            message: "Knowledge Conflict detected on policy.allowance: '20 days' vs '30 days'",
            resolved: false,
            created_at: new Date().toISOString(),
          },
        ],
      }),
    })
  );
  await page.route('**/api/trust/conflicts', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: [conflict] }),
    })
  );
});

test('trust dashboard renders metrics, alerts, and conflicts', async ({ page }) => {
  await page.goto('/trust');

  await expect(page.getByText('Evidence & Trust Console').first()).toBeVisible();
  await expect(page.getByText('Queries Audited').first()).toBeVisible();
  await expect(page.getByText('128').first()).toBeVisible();
  await expect(page.getByText(/Knowledge Conflict detected on policy.allowance/).first()).toBeVisible();
  await expect(page.getByText('20 days', { exact: true }).first()).toBeVisible();
  await expect(page.getByText('30 days', { exact: true }).first()).toBeVisible();
});

test('resolving a conflict round-trips through the BFF', async ({ page }) => {
  let resolveCalled = false;
  await page.route('**/api/trust/conflicts/c1/resolve', async (route) => {
    resolveCalled = true;
    const body = route.request().postDataJSON();
    expect(body.notes).toContain('30 days');
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: { status: 'conflict marked resolved' } }),
    });
  });

  await page.goto('/trust');
  await page.getByRole('button', { name: /resolve conflict/i }).first().click();
  await page.getByPlaceholder(/resolution notes/i).first().fill('Confirmed 30 days is the HR policy');
  await page.getByRole('button', { name: /^confirm$/i }).first().click();

  await expect.poll(() => resolveCalled).toBe(true);
});
