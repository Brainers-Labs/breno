import { test, expect } from '@playwright/test';

// One product: every workspace gets the same minimal rail. Owners and admins
// additionally see the Workspace hub (members, integrations, audit…); members
// and viewers don't. Also guards the role-mapping bug where the login
// response's top-level `role` (no nested user object) was dropped.

async function loginAs(page: import('@playwright/test').Page, role: string) {
  await page.route('**/api/auth/login', (route) =>
    route.fulfill({
      status: 200,
      headers: { 'Set-Cookie': 'token=e2e-token; Path=/; SameSite=Lax' },
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: { access_token: 'e2e-token', refresh_token: 'r', role, plan: 'team' } }),
    })
  );
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );
  await page.route('**/api/documents**', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
  );
  await page.goto('/login');
  await page.getByPlaceholder(/admin@company-brain\.dev/i).fill('someone@example.com');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();
  await expect(page).toHaveURL(/\/library/, { timeout: 15_000 });
}

test('an owner sees the Workspace hub in the rail', async ({ page }) => {
  await loginAs(page, 'owner');
  await expect(page.getByRole('link', { name: 'Workspace' }).first()).toBeVisible();
  await expect(page.getByRole('link', { name: 'Memory' }).first()).toBeVisible();
});

test('a member gets the same rail without the Workspace hub', async ({ page }) => {
  await loginAs(page, 'member');
  await expect(page.getByRole('link', { name: 'Memory' }).first()).toBeVisible();
  await expect(page.getByRole('link', { name: 'Workspace' })).toHaveCount(0);
});
