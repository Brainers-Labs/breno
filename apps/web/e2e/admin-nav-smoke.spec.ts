import { test, expect } from '@playwright/test';

// Guards the client role-mapping bug: the login response returns `role` at the
// top level of `data` with NO nested `user` object, so reading data.user?.role
// dropped every admin to 'Standard User' and hid the admin nav (Connectors,
// Providers, Governance, …) from real admins.

test('an admin login reveals the admin nav (Connectors, Providers)', async ({ page }) => {
  // Real backend login shape: role at top level, no user object.
  await page.route('**/api/auth/login', (route) =>
    route.fulfill({
      status: 200,
      headers: { 'Set-Cookie': 'token=e2e-admin-token; Path=/; SameSite=Lax' },
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: { access_token: 'e2e-admin-token', refresh_token: 'r', role: 'Admin' },
      }),
    })
  );
  // Silent refresh fires right after login; without a refresh_token cookie it
  // would 401 and clear the session. Real login sets that cookie — mock a
  // benign success here so the session (and admin role) persists.
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );
  // Let the dashboard render without live data.
  await page.route('**/api/graph/statistics', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: {} }) })
  );
  await page.route('**/api/documents', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
  );

  await page.goto('/login');
  await page.getByPlaceholder(/admin@company-brain\.dev/i).fill('admin@company-brain.dev');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();
  await expect(page).toHaveURL(/\/dashboard/, { timeout: 15_000 });

  // Admin-only nav entries must now be present (were hidden pre-fix).
  await expect(page.getByRole('link', { name: 'Connectors' }).first()).toBeVisible();
  await expect(page.getByRole('link', { name: 'Providers' }).first()).toBeVisible();
  await expect(page.getByRole('link', { name: 'Governance' }).first()).toBeVisible();
});
