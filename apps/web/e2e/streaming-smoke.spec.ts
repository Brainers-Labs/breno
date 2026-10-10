import { test, expect } from '@playwright/test';

// Streaming answers smoke (R3). Two behaviors, both network-mocked:
// 1. flag ON — a real SSE body streams chunk events, then done; the page
//    shows live text and then the final trust-gated answer.
// 2. flag OFF — the stream endpoint 403s and the hook falls back to the
//    blocking POST transparently.

const doneData = {
  answer: 'Our retention policy is 30 days.',
  confidence: 0.91,
  search_mode: 'HYBRID',
  prompt_version: 'v2',
  model_version: 'mock',
  retrieval_version: 'v1.0',
  processing_time_ms: 42,
  evidence: [],
  history_id: 'hist-stream-1',
  suggestions: [],
};

test.beforeEach(async ({ page }) => {
  await page.context().addCookies([
    { name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' },
  ]);
  // The AuthProvider's silent refresh hits /api/auth/refresh; with only the
  // fake e2e cookie it would 401 and (since the expiry-redirect fix) send the
  // page to /login mid-test. Mock a benign success so the session persists.
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );
  await page.route('**/api/search/history**', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
  );
});

test('streams chunks then renders the trust-gated final answer', async ({ page }) => {
  await page.route('**/api/search/ask/stream**', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'text/event-stream',
      body:
        'event: chunk\ndata: {"text":"Our retention "}\n\n' +
        'event: chunk\ndata: {"text":"policy is 30 days."}\n\n' +
        `event: done\ndata: ${JSON.stringify(doneData)}\n\n`,
    })
  );

  await page.goto('/search');
  await page.getByPlaceholder(/ask a question/i).first().fill('What is our retention policy?');
  await page.getByRole('button', { name: /^search$/i }).first().click();

  await expect(page.getByText('Grounded AI Response').first()).toBeVisible();
  await expect(page.getByText('Our retention policy is 30 days.').first()).toBeVisible();
  await expect(page.getByText('91%').first()).toBeVisible();
});

test('falls back to blocking ask when streaming is flag-disabled', async ({ page }) => {
  await page.route('**/api/search/ask/stream**', (route) =>
    route.fulfill({
      status: 403,
      contentType: 'application/json',
      body: JSON.stringify({ success: false, error: { code: 'FEATURE_DISABLED', message: 'off' } }),
    })
  );
  let blockingCalled = false;
  await page.route('**/api/search/ask', async (route) => {
    blockingCalled = true;
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: doneData }),
    });
  });

  await page.goto('/search');
  await page.getByPlaceholder(/ask a question/i).first().fill('What is our retention policy?');
  await page.getByRole('button', { name: /^search$/i }).first().click();

  await expect(page.getByText('Our retention policy is 30 days.').first()).toBeVisible();
  expect(blockingCalled).toBe(true);
});

test('an answer shows what the workspace remembered and when it was true', async ({ page }) => {
  const withContext = {
    ...doneData,
    answer: 'In March the pricing policy was Policy A (10% annual discount); it changed to Policy B on July 1.',
    context: {
      intent: { kind: 'as_of', as_of: '2026-03-31T23:59:59Z' },
      facts: [{ id: 'f1', key: 'policy:pricing', text: 'Pricing Policy A: 10% annual discount', status: 'Superseded',
        valid_from: '2026-01-01T00:00:00Z', valid_until: '2026-07-01T00:00:00Z', verification: 'unverified', private: false, kind: 'fact' }],
      later_versions: [{ id: 'f2', key: 'policy:pricing', text: 'Pricing Policy B: 20% annual discount', status: 'Observed',
        valid_from: '2026-07-01T00:00:00Z', verification: 'unverified', private: false, kind: 'fact' }],
      decisions: [],
    },
  };
  await page.route('**/api/search/ask/stream**', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'text/event-stream',
      body: `event: chunk\ndata: {"text":"In March…"}\n\nevent: done\ndata: ${JSON.stringify(withContext)}\n\n`,
    })
  );
  await page.goto('/search');
  await page.getByPlaceholder(/ask a question/i).first().fill('What was our pricing policy in March 2026?');
  await page.getByRole('button', { name: /^search$/i }).first().click();

  const panel = page.getByTestId('memory-context').first();
  await expect(panel).toBeVisible();
  await expect(panel.getByText(/Based on 1 remembered fact · as of/)).toBeVisible();
  await panel.getByRole('button').click();
  await expect(panel.getByText('True at the time')).toBeVisible();
  await expect(panel.getByText('Pricing Policy A: 10% annual discount')).toBeVisible();
  await expect(panel.getByText('Changed later')).toBeVisible();
  await expect(panel.getByText('Pricing Policy B: 20% annual discount')).toBeVisible();
});
