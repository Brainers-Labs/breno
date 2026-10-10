import { test, expect } from '@playwright/test';

// One product: a person can belong to several workspaces (their own and ones
// they were invited into). The top-bar switcher lists them by their real
// names, with role and size, re-mints the session on selection and lands on
// the same home in every workspace.

const login = {
  success: true,
  data: { access_token: 'e2e-token', refresh_token: 'r', role: 'owner', plan: 'solo', onboarding_completed: true },
};

const twoWorkspaces = {
  success: true,
  data: {
    organizations: [
      { org_id: 'p-1', name: "Maya's workspace", plan: 'solo', member_count: 1, role: 'owner', is_active: true },
      { org_id: 'o-1', name: 'Acme Inc', plan: 'team', member_count: 12, role: 'member', is_active: false },
    ],
  },
};

test('the workspace switcher lists memberships and switches workspace', async ({ page }) => {
  await page.route('**/api/auth/login', (route) =>
    route.fulfill({
      status: 200,
      headers: { 'Set-Cookie': 'token=e2e-token; Path=/; SameSite=Lax' },
      contentType: 'application/json',
      body: JSON.stringify(login),
    })
  );
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );
  await page.route('**/api/organizations', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(twoWorkspaces) })
  );
  let switchedTo = '';
  await page.route('**/api/auth/switch-org', (r) => {
    switchedTo = r.request().postDataJSON().org_id;
    return r.fulfill({
      status: 200,
      headers: { 'Set-Cookie': 'token=e2e-acme-token; Path=/; SameSite=Lax' },
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: { access_token: 'e2e-acme-token', refresh_token: 'r', role: 'member', plan: 'team', org_id: 'o-1' } }),
    });
  });
  await page.route('**/api/documents**', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
  );

  await page.goto('/login');
  await page.locator('input[type="email"]').fill('maya@example.com');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();
  await expect(page).toHaveURL(/\/library/, { timeout: 15_000 });

  // The active workspace shows its real name — no "Personal" edition label.
  await page.getByRole('button', { name: /Maya's workspace/i }).first().click();
  await expect(page.getByText(/owner · Just you/i).first()).toBeVisible();
  await expect(page.getByText(/member · 12 people/i).first()).toBeVisible();

  await page.getByRole('button', { name: /Acme Inc/i }).first().click();
  await expect(page).toHaveURL(/\/library/, { timeout: 15_000 });
  expect(switchedTo).toBe('o-1');
});
