import { test, expect } from '@playwright/test';

// Routines (ADR-018), network-mocked: create a weekly routine for an agent,
// see its next run; a routine's history shows results, failures and actions
// waiting for approval; someone who can't change a routine sees no controls.

const ok = (data: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify({ success: true, data }) });

const agent = { id: 'a1', name: 'Weekly reporter', status: 'active' };
const routine = {
  id: 'r1',
  owner_id: 'u1',
  name: 'Monday digest',
  agent_definition_id: 'a1',
  agent_name: 'Weekly reporter',
  instructions: "Summarize last week's decisions.",
  schedule_kind: 'weekly',
  days: [1],
  times: ['09:00'],
  cron: '',
  timezone: 'UTC',
  destination: 'notify',
  status: 'active',
  next_run_at: '2026-10-05T09:00:00Z',
  can_change: true,
};

test.beforeEach(async ({ page }) => {
  await page.context().addCookies([{ name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' }]);
  await page.route('**/api/auth/refresh', (r) => r.fulfill(ok({ refreshed: true })));
  await page.route('**/api/agents/definitions', (r) => r.fulfill(ok([agent])));
});

test('create a weekly routine for an agent', async ({ page }) => {
  let list: object[] = [];
  let posted: Record<string, unknown> | null = null;
  await page.route('**/api/routines', async (route) => {
    if (route.request().method() === 'POST') {
      posted = route.request().postDataJSON();
      list = [routine];
      return route.fulfill(ok(routine, 201));
    }
    return route.fulfill(ok(list));
  });

  await page.goto('/routines');
  await expect(page.getByText('No routines yet')).toBeVisible();
  await page.getByRole('button', { name: 'New routine' }).click();
  await page.getByPlaceholder('Monday decisions digest').fill('Monday digest');
  await page.getByPlaceholder(/Summarize last week/).fill("Summarize last week's decisions.");
  await page.getByRole('button', { name: 'Wed' }).click();
  await page.getByLabel('Timezone').selectOption('UTC');
  await page.getByRole('button', { name: 'Create routine' }).click();

  await expect(page.getByText(/Created Monday digest\. Next run/)).toBeVisible();
  expect(posted).toMatchObject({ name: 'Monday digest', agent_definition_id: 'a1', schedule_kind: 'weekly', days: [1, 3], times: ['09:00'], timezone: 'UTC', destination: 'notify' });
  await expect(page.getByText('Weekly reporter · Mon at 09:00 · UTC')).toBeVisible();
});

test('history shows results, failures and actions waiting for approval', async ({ page }) => {
  const runs = [
    { id: 'n2', trigger: 'schedule', scheduled_for: '2026-09-28T09:00:00Z', status: 'succeeded', summary: '3 decisions last week.', action_outcomes: [{ tool: 'slack:slack_post', status: 'waiting_for_approval' }], created_at: '2026-09-28T09:00:05Z' },
    { id: 'n1', trigger: 'schedule', scheduled_for: '2026-09-21T09:00:00Z', status: 'failed', summary: '', action_outcomes: [], error: 'model unavailable', created_at: '2026-09-21T09:00:05Z' },
  ];
  await page.route('**/api/routines', (r) => r.fulfill(ok([{ ...routine, last_run: runs[0] }])));
  await page.route('**/api/routines/r1/runs', (r) => r.fulfill(ok(runs)));
  let ran = false;
  await page.route('**/api/routines/r1/run', (r) => {
    ran = true;
    return r.fulfill(ok({ id: 'n3', trigger: 'manual', status: 'queued' }, 202));
  });

  await page.goto('/routines');
  await page.getByRole('button', { name: /Instructions and history/ }).click();
  await expect(page.getByText('3 decisions last week.')).toBeVisible();
  await expect(page.getByText('model unavailable')).toBeVisible();
  await expect(page.getByRole('link', { name: 'Review in Approvals' })).toBeVisible();
  await page.getByRole('button', { name: 'Run now' }).click();
  await expect(page.getByText(/Started Monday digest/)).toBeVisible();
  expect(ran).toBe(true);
});

test("someone else's routine has no controls", async ({ page }) => {
  await page.route('**/api/routines', (r) => r.fulfill(ok([{ ...routine, can_change: false, status: 'paused', pause_reason: 'this agent is paused or archived — the routine was paused' }])));
  await page.goto('/routines');
  await expect(page.getByText('Monday digest')).toBeVisible();
  await expect(page.getByText(/the routine was paused/)).toBeVisible();
  await expect(page.getByRole('button', { name: /run now|pause|resume/i })).toHaveCount(0);
});
