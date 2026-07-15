import { test, expect } from '@playwright/test';

// REAL end-to-end settings test against the live stack: register → UI login →
// edit the org profile → save (real PATCH to the backend) → reload and confirm
// the value persisted. This is the guard for "save shows success but doesn't
// reflect" — it asserts the reload actually shows the saved value.

const API = 'http://localhost:8080/api/v1';

test('org settings save persists across reload', async ({ page, request }) => {
  // Full-stack test: requires the real backend. The CI smoke job runs the
  // frontend alone, so skip (not fail) when :8080 is unreachable — locally
  // and in integration stages this runs for real.
  const alive = await request.get(`${API}/health/live`).then((r) => r.ok()).catch(() => false);
  test.skip(!alive, 'backend not running — full-stack settings test skipped');

  const email = `e2e_settings_${Date.now()}@test.local`;
  const password = 'Passw0rd!23';
  const reg = await request.post(`${API}/auth/register`, {
    data: { email, password, name: 'Settings Tester', organization_name: 'Init Corp' },
  });
  expect(reg.ok()).toBeTruthy();

  await page.goto('/login');
  await page.getByPlaceholder(/admin@company-brain\.dev/i).fill(email);
  await page.locator('input[type="password"]').fill(password);
  await page.getByRole('button', { name: /sign in/i }).click();
  await expect(page).toHaveURL(/\/dashboard/, { timeout: 20_000 });

  await page.goto('/admin/settings');

  const displayName = page.getByPlaceholder('Acme Inc.');
  await expect(displayName).toBeVisible({ timeout: 15_000 });
  // Type like a real user — Playwright's fill() sets the DOM value without
  // firing React's onChange for these controlled inputs, so use keystrokes.
  await displayName.click();
  await displayName.pressSequentially(`Renamed${Date.now()}`, { delay: 15 });
  const entered = await displayName.inputValue();
  expect(entered.length).toBeGreaterThan(3);

  await page.getByRole('button', { name: /save changes/i }).click();
  await expect(page.getByText(/saved successfully/i)).toBeVisible({ timeout: 10_000 });

  // The real proof: reload and the saved value comes back from the backend.
  await page.reload();
  await expect(page).toHaveURL(/\/admin\/settings/);
  await expect(page.getByPlaceholder('Acme Inc.')).toHaveValue(entered, { timeout: 15_000 });
});
