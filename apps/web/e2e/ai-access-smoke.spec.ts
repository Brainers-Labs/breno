import { test, expect } from '@playwright/test';

// PE Phase D: the AI Access page can mint an external MCP token and shows the
// raw value once with the connection endpoint.

const adminLogin = {
  success: true,
  data: { access_token: 'e2e-admin-token', refresh_token: 'r', role: 'Admin', account_type: 'organization', plan: 'basic' },
};

test('minting an MCP token shows the raw token once', async ({ page }) => {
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
  // Token list: empty first, then the created one after POST.
  let created = false;
  await page.route('**/api/mcp/tokens', (r) => {
    if (r.request().method() === 'POST') {
      created = true;
      return r.fulfill({
        status: 201,
        contentType: 'application/json',
        body: JSON.stringify({ success: true, data: { id: 't1', name: 'Claude Desktop', scopes: ['read', 'ask'], created_at: new Date().toISOString(), token: 'sirmx_mcp_secretvalue123' } }),
      });
    }
    return r.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: { tokens: created ? [{ id: 't1', name: 'Claude Desktop', scopes: ['read', 'ask'], created_at: new Date().toISOString() }] : [] } }),
    });
  });

  await page.goto('/login');
  await page.locator('input[type="email"]').fill('admin@company-brain.dev');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();
  await expect(page).toHaveURL(/\/dashboard/, { timeout: 15_000 });

  await page.goto('/ai-access');
  await expect(page.getByRole('heading', { name: /External AI Access/i })).toBeVisible();

  await page.getByPlaceholder('Claude Desktop').fill('Claude Desktop');
  await page.getByRole('button', { name: /Create token/i }).click();

  // The raw token appears once, and the token shows up in the active list.
  await expect(page.getByText('sirmx_mcp_secretvalue123')).toBeVisible({ timeout: 10_000 });
  await expect(page.getByText('Claude Desktop').first()).toBeVisible();
});
