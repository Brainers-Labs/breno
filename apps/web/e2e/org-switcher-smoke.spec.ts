import { test, expect } from '@playwright/test';

// PE Phase A: a personal user who also belongs to an organization can see both
// in the sidebar org switcher and switch between them. Switching re-mints the
// session and lands on the new org's edition home (/dashboard for organization).

const personalLogin = {
  success: true,
  data: { access_token: 'e2e-personal-token', refresh_token: 'r', role: 'Admin', account_type: 'personal', plan: 'free' },
};

const twoOrgs = {
  success: true,
  data: {
    organizations: [
      { org_id: 'p-1', name: "Maya's Brain", account_type: 'personal', plan: 'free', role: 'Admin', is_active: true },
      { org_id: 'o-1', name: 'Acme Inc', account_type: 'organization', plan: 'basic', role: 'Admin', is_active: false },
    ],
  },
};

test('the org switcher lists memberships and switches org + edition', async ({ page }) => {
  await page.route('**/api/auth/login', (route) =>
    route.fulfill({
      status: 200,
      headers: { 'Set-Cookie': 'token=e2e-personal-token; Path=/; SameSite=Lax' },
      contentType: 'application/json',
      body: JSON.stringify(personalLogin),
    })
  );
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );
  await page.route('**/api/organizations', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(twoOrgs) })
  );
  // Switching returns an organization-edition session; the client routes to /dashboard.
  await page.route('**/api/auth/switch-org', (r) =>
    r.fulfill({
      status: 200,
      headers: { 'Set-Cookie': 'token=e2e-org-token; Path=/; SameSite=Lax' },
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: { access_token: 'e2e-org-token', refresh_token: 'r', role: 'Admin', account_type: 'organization', plan: 'basic', org_id: 'o-1' } }),
    })
  );
  // Let both home pages render without live data.
  await page.route('**/api/graph/statistics', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: {} }) })
  );
  await page.route('**/api/documents**', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
  );

  await page.goto('/login');
  await page.locator('input[type="email"]').fill('maya@example.com');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();

  // Personal edition opens on the Library.
  await expect(page).toHaveURL(/\/library/, { timeout: 15_000 });

  // The switcher labels the active org-of-one "Personal" — its auto-generated
  // backend name is an implementation detail the personal shell hides.
  await expect(page.getByRole('button', { name: /Personal/i }).first()).toBeVisible();

  // Open it and switch into the organization (real orgs keep their names).
  await page.getByRole('button', { name: /Personal/i }).first().click();
  await page.getByRole('button', { name: /Acme Inc/i }).first().click();

  // Switching lands on the organization edition home.
  await expect(page).toHaveURL(/\/dashboard/, { timeout: 15_000 });
});
