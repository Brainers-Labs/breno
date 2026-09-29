import { test, expect, type Page } from '@playwright/test';

// Regression guard for the "update shows success but UI keeps the old value"
// bug: after a successful profile save the client must reflect the new name in
// the always-on chrome (header), not just the input the user typed into.
// Backend is mocked; this exercises the real auth-context updateUser wiring.

const json = (body: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });

async function mockBackend(page: Page) {
  await page.route('**/api/auth/login', (r) =>
    r.fulfill({ ...json({ success: true, data: { access_token: 'e2e-prof-token', refresh_token: 'r',
      role: 'owner', user: { id: 'u1', email: 'user@test.local', name: 'Old Name', role: 'owner' } } }),
      headers: { 'Set-Cookie': 'token=e2e-prof-token; Path=/; SameSite=Lax' } }));
  await page.route('**/api/auth/refresh', (r) => r.fulfill(json({ success: true, data: {} })));
  // Dashboard fetches so the intermediate page renders cleanly.
  await page.route('**/api/graph/statistics', (r) => r.fulfill(json({ success: true, data: {} })));
  await page.route('**/api/documents', (r) => r.fulfill(json({ success: true, data: [] })));
  // The profile save → backend persists and echoes the updated user.
  await page.route('**/api/profile', (r) => {
    if (r.request().method() === 'PATCH') {
      return r.fulfill(json({ success: true, data: { id: 'u1', email: 'user@test.local', name: 'New Name', role: 'owner' } }));
    }
    return r.fulfill(json({ success: true, data: { id: 'u1', email: 'user@test.local', name: 'Old Name', role: 'owner' } }));
  });
}

test('profile name update reflects in the header, not just the input', async ({ page }) => {
  await mockBackend(page);

  await page.goto('/login');
  await page.getByPlaceholder(/admin@company-brain\.dev/i).fill('user@test.local');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();
  await expect(page).toHaveURL(/\/library/, { timeout: 20_000 });

  await page.goto('/profile');

  // getByText matches rendered text (the account menu), NOT the input's
  // value — so this asserts the app chrome specifically.
  await page.getByRole('button', { name: 'Account menu' }).click();
  await expect(page.getByText('Old Name', { exact: true }).first()).toBeVisible({ timeout: 15_000 });
  await page.getByRole('button', { name: 'Account menu' }).click();

  // The Full Name field is the only enabled input on the page (Email is disabled).
  await page.locator('input:not([disabled])').first().fill('New Name');
  await page.getByRole('button', { name: /save changes/i }).click();

  await expect(page.getByText(/updated successfully/i)).toBeVisible();
  // The fix: the chrome now shows the new name and the stale one is gone.
  await page.getByRole('button', { name: 'Account menu' }).click();
  await expect(page.getByText('New Name', { exact: true }).first()).toBeVisible();
  await expect(page.getByText('Old Name', { exact: true })).toHaveCount(0);
});
