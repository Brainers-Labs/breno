import { test, expect } from '@playwright/test';

// PE Phase E: the meetings page turns a pasted transcript into minutes and shows
// the decisions and action items, with items that toggle done.

const adminLogin = {
  success: true,
  data: { access_token: 'e2e-admin-token', refresh_token: 'r', role: 'Admin', account_type: 'organization', plan: 'basic' },
};

const meeting = {
  id: 'm1',
  title: 'Q3 Planning',
  summary: 'The team planned Q3 and prioritized mobile.',
  decisions: ['Ship mobile first'],
  action_items: [{ id: 'a1', text: 'Own the API integration', owner: 'Tom', status: 'open' }],
  created_at: new Date().toISOString(),
};

test('a transcript becomes minutes with decisions and action items', async ({ page }) => {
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
  // List: empty first; the created meeting after POST.
  let created = false;
  await page.route('**/api/meetings', (r) => {
    if (r.request().method() === 'POST') {
      created = true;
      return r.fulfill({ status: 201, contentType: 'application/json', body: JSON.stringify({ success: true, data: meeting }) });
    }
    return r.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: { meetings: created ? [{ ...meeting, open_items: 1 }] : [] } }),
    });
  });
  await page.route('**/api/meetings/m1/action-items/a1', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { updated: true } }) })
  );

  await page.goto('/login');
  await page.locator('input[type="email"]').fill('admin@company-brain.dev');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();
  await expect(page).toHaveURL(/\/dashboard/, { timeout: 15_000 });

  await page.goto('/meetings');
  await expect(page.getByRole('heading', { name: /Meeting Minutes/i })).toBeVisible();

  await page.getByPlaceholder(/Paste the meeting transcript/i).fill('Sarah: ship mobile first. Tom owns the API.');
  await page.getByRole('button', { name: /Generate minutes/i }).click();

  // Minutes render: summary, a decision, and the owned action item.
  await expect(page.getByText('The team planned Q3 and prioritized mobile.')).toBeVisible({ timeout: 10_000 });
  await expect(page.getByText('Ship mobile first')).toBeVisible();
  await expect(page.getByText('Own the API integration')).toBeVisible();
  await expect(page.getByText('@Tom')).toBeVisible();

  // Ticking the action item marks it done (strike-through applied).
  await page.getByText('Own the API integration').click();
  await expect(page.locator('.line-through', { hasText: 'Own the API integration' })).toBeVisible({ timeout: 10_000 });
});
