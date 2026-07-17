import { test, expect } from '@playwright/test';

// Login → dashboard smoke. The backend is mocked at the network layer so this
// exercises the real Next.js app (middleware, BFF-facing fetches, auth-context,
// routing) without a live API. It is the guard that would have caught the
// broken auth wiring the full-stack audit found.

test('login page renders the sign-in form', async ({ page }) => {
  await page.goto('/login');
  await expect(page.getByRole('button', { name: /sign in/i })).toBeVisible();
  await expect(page.getByPlaceholder(/admin@company-brain\.dev/i)).toBeVisible();
});

test('successful login redirects to the dashboard', async ({ page }) => {
  // The AuthProvider fires a silent refresh right after login; the fake
  // session has no refresh cookie, and a 401 there would (correctly, since
  // the expiry-redirect fix) bounce the page back to /login before the
  // dashboard assertion runs.
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );
  // Mock the login BFF: return a session and set the auth cookie the way the
  // real BFF does, so middleware admits the dashboard navigation.
  await page.route('**/api/auth/login', async (route) => {
    await route.fulfill({
      status: 200,
      headers: { 'Set-Cookie': 'token=e2e-test-token; Path=/; SameSite=Lax' },
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: {
          access_token: 'e2e-test-token',
          refresh_token: 'e2e-refresh',
          role: 'Admin',
          account_type: 'organization',
          plan: 'basic',
          user: { id: 'u1', email: 'admin@company-brain.dev', name: 'Admin', role: 'Admin', account_type: 'organization', plan: 'basic' },
        },
      }),
    });
  });

  // Mock the dashboard's data fetches so the page can render.
  await page.route('**/api/graph/statistics', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { node_count: 3, edge_count: 2 } }) })
  );
  await page.route('**/api/documents', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
  );

  await page.goto('/login');
  await page.getByPlaceholder(/admin@company-brain\.dev/i).fill('admin@company-brain.dev');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();

  await expect(page).toHaveURL(/\/dashboard/, { timeout: 15_000 });
});
