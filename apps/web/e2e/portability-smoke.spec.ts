import { test, expect } from '@playwright/test';

// PE Phase C: the knowledge portability page can import a bundle and reports the
// per-document results.

const adminLogin = {
  success: true,
  data: { access_token: 'e2e-admin-token', refresh_token: 'r', role: 'Admin', account_type: 'organization', plan: 'basic' },
};

test('importing a bundle shows per-document results', async ({ page }) => {
  await page.route('**/api/auth/login', (r) =>
    r.fulfill({
      status: 200,
      headers: { 'Set-Cookie': 'token=e2e-admin-token; Path=/; SameSite=Lax' },
      contentType: 'application/json',
      body: JSON.stringify(adminLogin),
    })
  );
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );
  await page.route('**/api/graph/statistics', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: {} }) })
  );
  await page.route('**/api/organizations', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { organizations: [{ org_id: 'a', name: 'Acme', is_active: true }] } }) })
  );
  await page.route('**/api/knowledge/import', (r) =>
    r.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: { results: [{ title: 'Imported Doc', ok: true }] } }),
    })
  );

  await page.goto('/login');
  await page.locator('input[type="email"]').fill('admin@company-brain.dev');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();
  await expect(page).toHaveURL(/\/dashboard/, { timeout: 15_000 });

  await page.goto('/knowledge');
  await expect(page.getByRole('heading', { name: /Knowledge Portability/i })).toBeVisible();

  // Feed a bundle file into the hidden import input.
  const bundle = JSON.stringify({ bundle_version: '1.0', documents: [{ title: 'Imported Doc', content: 'hello' }] });
  await page.setInputFiles('input[type="file"]', {
    name: 'bundle.json',
    mimeType: 'application/json',
    buffer: Buffer.from(bundle),
  });

  await expect(page.getByText('Imported Doc')).toBeVisible({ timeout: 10_000 });
  await expect(page.getByText(/Imported 1 documents/i)).toBeVisible();
});
