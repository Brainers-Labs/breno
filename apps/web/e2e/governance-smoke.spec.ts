import { test, expect } from '@playwright/test';

// Governance smoke (P2.3). Network-mocked: role gate, policy list, and the
// create round trip.

test.beforeEach(async ({ page }) => {
  await page.context().addCookies([
    { name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' },
  ]);
  // The AuthProvider's silent refresh hits /api/auth/refresh; with only the
  // fake e2e cookie it would 401 and (since the expiry-redirect fix) send the
  // page to /login mid-test. Mock a benign success so the session persists.
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );
});

test('non-admin sees the access gate, not the policy list', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('cb_user', JSON.stringify({ id: 'u2', email: 'user@x.dev', name: 'User', role: 'Standard User' }));
  });
  await page.goto('/governance');
  await expect(page.getByText(/administrator access required/i).first()).toBeVisible();
});

test('admin lists and creates a policy', async ({ page }) => {
  await page.addInitScript(() => {
    localStorage.setItem('cb_user', JSON.stringify({ id: 'u1', email: 'admin@x.dev', name: 'Admin', role: 'Admin' }));
  });

  const policies = [
    { id: 'p1', name: 'PII redaction baseline', version: 'v1', status: 'Published', policy_type: 'GDPR', risk_threshold: 40, created_at: new Date().toISOString() },
  ];
  let created: { name?: string; policy_type?: string } | null = null;

  await page.route('**/api/governance/policies', async (route) => {
    if (route.request().method() === 'POST') {
      created = route.request().postDataJSON();
      policies.push({ ...policies[0], id: 'p2', name: created!.name!, policy_type: created!.policy_type! });
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: policies[1] }) });
      return;
    }
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: policies }) });
  });

  await page.goto('/governance');
  await expect(page.getByText('PII redaction baseline').first()).toBeVisible();

  await page.getByPlaceholder(/policy name/i).first().fill('AI answer risk ceiling');
  await page.getByRole('button', { name: /create policy/i }).first().click();

  await expect(page.getByText('AI answer risk ceiling').first()).toBeVisible();
  expect(created!.name).toBe('AI answer risk ceiling');
});
