import { test, expect } from '@playwright/test';

// The portability page brings knowledge in and reports what it found. The
// import is a job: the upload is queued, the worker reads it, and the page
// polls until there is a report.

const adminLogin = {
  success: true,
  data: { access_token: 'e2e-admin-token', refresh_token: 'r', role: 'owner', plan: 'team' },
};

const report = {
  id: 'imp-1',
  format: 'auto',
  detected_format: 'obsidian',
  filename: 'vault.zip',
  bytes: 4096,
  status: 'completed',
  progress: { phase: 'reading', format: 'obsidian', items_total: 12 },
  item_count: 12,
  created_count: 9,
  updated_count: 2,
  skipped_count: 1,
  failed_count: 0,
  warnings: ['2 notes had no owner in this workspace, so they are credited to you.'],
  created_at: '2026-10-09T09:00:00Z',
  finished_at: '2026-10-09T09:01:00Z',
};

test('importing an archive shows the report of what Breno found', async ({ page }) => {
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
  await page.route('**/api/organizations', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { organizations: [{ org_id: 'a', name: 'Acme', is_active: true }] } }) })
  );

  // The import list is empty until an archive is uploaded; after that it holds
  // the finished report. Same route, both methods — the page reads the list
  // before it uploads anything.
  let uploaded = false;
  await page.route('**/api/knowledge/imports*', (route, request) => {
    const json = (body: unknown) =>
      route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });
    if (request.method() === 'POST') {
      uploaded = true;
      return json({ success: true, data: { ...report, status: 'queued', detected_format: '', created_count: 0 } });
    }
    return json({ success: true, data: { imports: uploaded ? [report] : [] } });
  });

  await page.goto('/login');
  await page.locator('input[type="email"]').fill('admin@company-brain.dev');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();
  await expect(page).toHaveURL(/\/library/, { timeout: 15_000 });

  await page.goto('/export');
  await expect(page.getByRole('heading', { name: 'Export' })).toBeVisible();
  await expect(page.getByText('No imports yet.')).toBeVisible();

  // Upload through the button a person would press, so the wiring is covered
  // and not just the hidden input behind it.
  const chooser = page.waitForEvent('filechooser');
  await page.getByRole('button', { name: /choose file/i }).click();
  await (await chooser).setFiles({ name: 'vault.zip', mimeType: 'application/zip', buffer: Buffer.from('PK\x03\x04') });

  await expect(page.getByText(/vault\.zip is being read/)).toBeVisible({ timeout: 10_000 });

  // The report: what was added, what was already there, and what Breno could
  // not take whole.
  await expect(page.getByText('9 added · 2 updated · 1 already there')).toBeVisible();
  await expect(page.getByText(/obsidian vault/)).toBeVisible();
  await expect(page.getByText('1 note about this import')).toBeVisible();
});
