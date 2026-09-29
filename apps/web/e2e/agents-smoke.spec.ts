import { test, expect } from '@playwright/test';

// Agents & Workflows smoke (P2.2). Network-mocked: catalog + task submit on
// /agents, and the run-detail approve round trip on /workflows/[id].
//
// Note on .first(): React 19.2 throttles streamed Suspense reveals, so for
// ~300ms after load the dehydrated server copy of the page coexists in
// React's hidden container with the live tree. Users never see it, but DOM
// queries resolve 2 elements. The guards are correct handling of that state,
// not flake tape (measured: settles by 400ms on 100% of loads).

const runId = '7b0e8a3c-0000-4000-8000-000000000001';
const stepId = '9d1f2b4a-0000-4000-8000-000000000002';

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
});

test('agents page lists the catalog and submits a task', async ({ page }) => {
  await page.route('**/api/agents', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: [
          { name: 'researcher', role: 'Finds and summarizes internal knowledge' },
          { name: 'analyst', role: 'Cross-references graph entities' },
        ],
      }),
    })
  );
  let submitted: { agent_name?: string; goal?: string } = {};
  await page.route('**/api/agents/tasks', async (route) => {
    // The page also GETs task history from this URL.
    if (route.request().method() === 'GET') {
      return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) });
    }
    submitted = route.request().postDataJSON();
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: {
          id: 'aaaaaaaa-0000-4000-8000-000000000003',
          agent_name: 'researcher',
          goal: submitted.goal,
          // The redesigned agents page renders outputs.result for 'succeeded'
          // tasks (the real engine's status enum) instead of raw JSON.
          status: 'succeeded',
          outputs: { result: 'Weekly summary: done', trace: { model: 'qwen-plus', total_tokens: 42 } },
          duration_ms: 12,
          created_at: new Date().toISOString(),
        },
      }),
    });
  });

  await page.route('**/api/agents/definitions', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
  );
  await page.route('**/api/agents/definitions/catalog', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { runtimes: [], tools: [], presets: {} } }) })
  );

  await page.goto('/agents');
  await expect(page.getByText('Quick tasks').first()).toBeVisible();
  await expect(page.getByText('researcher').first()).toBeVisible();

  await page.getByText('researcher').first().click();
  await page.getByPlaceholder(/describe the goal/i).first().fill('Summarize the week');
  await page.getByRole('button', { name: /submit task/i }).first().click();

  await expect(page.getByText(/Weekly summary: done/).first()).toBeVisible();
  await expect(page.getByText('qwen-plus').first()).toBeVisible();
  expect(submitted.agent_name).toBe('researcher');
});

test('run detail shows steps and approves a waiting step', async ({ page }) => {
  await page.route(`**/api/agents/workflows/runs/${runId}`, (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: { id: runId, status: 'suspended', created_at: new Date().toISOString(), updated_at: new Date().toISOString() },
      }),
    })
  );
  await page.route(`**/api/agents/workflows/runs/${runId}/steps`, (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: [
          { id: 'step-1', node_id: 'gather', agent_name: 'researcher', goal: 'Gather sources', status: 'succeeded', duration_ms: 40, step_order: 1, retry_count: 0, max_retries: 2 },
          { id: stepId, node_id: 'publish', agent_name: 'publisher', goal: 'Publish the digest', status: 'suspended', duration_ms: 0, step_order: 2, retry_count: 0, max_retries: 2 },
        ],
      }),
    })
  );
  await page.route(`**/api/agents/reflections/${runId}`, (route) =>
    route.fulfill({ status: 404, contentType: 'application/json', body: JSON.stringify({ success: false }) })
  );

  let approved = false;
  await page.route(`**/api/agents/workflows/steps/${stepId}/approve`, async (route) => {
    approved = true;
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: { status: 'approved' } }),
    });
  });

  await page.goto(`/workflows/${runId}`);
  await expect(page.getByText('Step timeline').first()).toBeVisible();
  await expect(page.getByText('Publish the digest').first()).toBeVisible();

  await page.getByRole('button', { name: /^approve$/i }).first().click();
  await expect.poll(() => approved).toBe(true);
});
