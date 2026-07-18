import { test, expect } from '@playwright/test';

// PE Phase B: an admin can mint a shareable invite link, and an invitee can
// accept an email invitation from the landing page.

const adminLogin = {
  success: true,
  data: { access_token: 'e2e-admin-token', refresh_token: 'r', role: 'Admin', account_type: 'organization', plan: 'basic' },
};

async function stubSession(page: import('@playwright/test').Page) {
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
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { organizations: [] } }) })
  );
}

test('admin mints a shareable invite link', async ({ page }) => {
  await stubSession(page);
  await page.route('**/api/users', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
  );
  await page.route('**/api/organizations/invitations', (r) => {
    if (r.request().method() === 'POST') {
      return r.fulfill({
        status: 201,
        contentType: 'application/json',
        body: JSON.stringify({ success: true, data: { id: 'i-1', invite_type: 'link', role: 'Standard User', status: 'pending', token: 'linktoken123' } }),
      });
    }
    return r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { invitations: [] } }) });
  });

  await page.goto('/login');
  await page.locator('input[type="email"]').fill('admin@company-brain.dev');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();
  await expect(page).toHaveURL(/\/dashboard/, { timeout: 15_000 });

  await page.goto('/admin/users');
  await page.getByRole('button', { name: /^Link$/ }).click();
  await page.getByRole('button', { name: /Create Invite Link/i }).click();

  // The generated share URL must contain the returned token.
  await expect(page.getByText(/\/invite\/linktoken123/)).toBeVisible({ timeout: 10_000 });
});

test('an invitee accepts an email invitation from the landing page', async ({ page }) => {
  await stubSession(page);
  await page.route('**/api/invitations/tok-email', (r) =>
    r.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: { org_name: 'Acme Inc', role: 'Editor', invite_type: 'email', status: 'pending' } }),
    })
  );
  await page.route('**/api/invitations/tok-email/accept', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { org_id: 'o-1', status: 'accepted' } }) })
  );
  await page.route('**/api/auth/switch-org', (r) =>
    r.fulfill({
      status: 200,
      headers: { 'Set-Cookie': 'token=e2e-org-token; Path=/; SameSite=Lax' },
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: { access_token: 'e2e-org-token', refresh_token: 'r', role: 'Editor', account_type: 'organization', plan: 'basic', org_id: 'o-1' } }),
    })
  );
  await page.route('**/api/documents**', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
  );

  // Log in first so the session cookie lets middleware serve /invite.
  await page.goto('/login');
  await page.locator('input[type="email"]').fill('editor@example.com');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();
  await expect(page).toHaveURL(/\/dashboard/, { timeout: 15_000 });

  await page.goto('/invite/tok-email');
  await expect(page.getByRole('heading', { name: 'Acme Inc' })).toBeVisible({ timeout: 10_000 });
  await page.getByRole('button', { name: /Accept invitation/i }).click();

  // Accepting switches into the org and lands on its dashboard.
  await expect(page).toHaveURL(/\/dashboard/, { timeout: 15_000 });
});
