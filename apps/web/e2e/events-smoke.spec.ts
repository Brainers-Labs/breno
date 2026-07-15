import { test, expect } from '@playwright/test';

// Events/ENS smoke (P2.5). The SSE stream is served by a mocked BFF response
// (a real text/event-stream body), so this exercises the page's EventSource
// consumer — the product's first real-time wire — plus DLQ, triggers, trace.

test('events console: live SSE feed, DLQ, trigger create, trace lookup', async ({ page }) => {
  await page.context().addCookies([
    { name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' },
  ]);
  // The AuthProvider's silent refresh hits /api/auth/refresh; with only the
  // fake e2e cookie it would 401 and (since the expiry-redirect fix) send the
  // page to /login mid-test. Mock a benign success so the session persists.
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );

  // A real SSE body: connected handshake then one named event.
  await page.route('**/api/events/stream', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'text/event-stream',
      body:
        'event: connected\ndata: ok\n\n' +
        'event: Document.Ingested\ndata: {"id":"evt-1","type":"Document.Ingested"}\n\n',
    })
  );
  await page.route('**/api/events/dlq', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: [
          { id: 'd1', event_id: 'e9', event_type: 'Workflow.Failed', error_message: 'handler timeout', failed_at: new Date().toISOString() },
        ],
      }),
    })
  );

  const triggers: object[] = [];
  let createdTrigger: { name?: string; pattern?: string } | null = null;
  await page.route('**/api/events/triggers', async (route) => {
    if (route.request().method() === 'POST') {
      createdTrigger = route.request().postDataJSON();
      triggers.push({ id: 't1', name: createdTrigger!.name, event_type_pattern: createdTrigger!.pattern, is_active: true, created_at: new Date().toISOString() });
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { status: 'ok' } }) });
      return;
    }
    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: triggers }) });
  });
  await page.route('**/api/events/trace/**', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: [
          { id: 'x1', event_type: 'Document.Uploaded', aggregate_id: 'doc-7', created_at: new Date().toISOString() },
          { id: 'x2', event_type: 'Document.Ingested', aggregate_id: 'doc-7', created_at: new Date().toISOString() },
        ],
      }),
    })
  );

  await page.goto('/admin/events');

  // Live feed consumed the named SSE event.
  await expect(page.getByText('Document.Ingested').first()).toBeVisible();

  // DLQ renders.
  await expect(page.getByText('handler timeout').first()).toBeVisible();

  // Trigger create round-trips.
  await page.getByPlaceholder(/trigger name/i).first().fill('Doc pipeline watch');
  await page.getByPlaceholder(/event pattern/i).first().fill('Document.*');
  await page.getByRole('button', { name: /add trigger/i }).first().click();
  await expect.poll(() => createdTrigger?.pattern).toBe('Document.*');

  // Trace lookup resolves a chain.
  await page.getByPlaceholder(/correlation id/i).first().fill('7b0e8a3c-0000-4000-8000-00000000dead');
  await page.getByRole('button', { name: /^trace$/i }).first().click();
  await expect(page.getByText('doc-7').first()).toBeVisible();
});
