import { test, expect } from '@playwright/test';

// Skills (ADR-019), network-mocked: an admin reviews a draft against the
// approved version and approves it; Teach Breno turns notes into a draft
// through a background session; a member can draft but not approve.

const ok = (data: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify({ success: true, data }) });

const base = {
  purpose: 'Handle refund requests',
  trigger: 'A customer asks for a refund',
  required_context: [],
  required_tools: [],
  decision_rules: ['Refunds over $500 need finance approval'],
  exceptions: [],
  approval_points: [],
  expected_output: 'A refund ticket',
  evidence_requirements: [],
  success_metrics: [],
};
const approved = { ...base, id: 'v1', skill_id: 's1', version: 1, state: 'approved', source: 'manual', source_ref: {}, created_at: '2026-09-20T10:00:00Z', last_validated_at: '2026-09-20T10:00:00Z', steps: [{ text: 'Find the order' }] };
const draft = {
  ...base,
  id: 'v2',
  skill_id: 's1',
  version: 2,
  state: 'candidate',
  source: 'teach',
  source_ref: { transcript: 'I check the order, then anything over two hundred goes to finance.' },
  created_at: new Date().toISOString(),
  steps: [{ text: 'Find the order' }, { text: 'File the refund ticket', tool: 'jira:jira_issue_create' }],
  decision_rules: ['Refunds over $200 need finance approval'],
};
const skill = { id: 's1', name: 'Refunds', status: 'active', approved_version: 1, latest_version: 2, created_at: approved.created_at, updated_at: approved.created_at, approved, candidates: [draft] };

test.beforeEach(async ({ page }) => {
  await page.context().addCookies([{ name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' }]);
  await page.route('**/api/auth/refresh', (r) => r.fulfill(ok({ refreshed: true })));
  await page.route('**/api/agents/definitions/catalog', (r) => r.fulfill(ok({ tools: [{ key: 'jira:jira_issue_create', risk: 'medium' }] })));
});

test('an admin reviews a taught draft against the approved version and approves it', async ({ page }) => {
  let current: object = skill;
  await page.route('**/api/skills', (r) => r.fulfill(ok({ skills: [current], can_review: true })));
  let note = '';
  await page.route('**/api/skills/s1/versions/2/approve', async (r) => {
    note = r.request().postDataJSON().note;
    current = { ...skill, approved_version: 2, approved: { ...draft, state: 'approved' }, candidates: [] };
    await r.fulfill(ok(current));
  });

  await page.goto('/skills');
  await expect(page.getByText('v1 in use')).toBeVisible();
  await expect(page.getByText('1 draft to review')).toBeVisible();
  await expect(page.getByText('Draft v2 · taught by demonstration')).toBeVisible();
  // The changed rule is shown both ways; the new step is marked as added.
  await expect(page.getByText('Refunds over $200 need finance approval')).toBeVisible();
  await expect(page.getByText('Refunds over $500 need finance approval').first()).toBeVisible();
  await expect(page.getByText('File the refund ticket [jira:jira_issue_create]')).toBeVisible();
  await page.getByText('What it was drafted from').click();
  await expect(page.getByText(/anything over two hundred goes to finance/)).toBeVisible();

  await page.getByLabel('Review note for v2').fill('Matches the new finance rule');
  await page.getByRole('button', { name: 'Approve v2' }).click();
  await expect(page.getByText('Approved v2 of Refunds. Agents that follow it use this version now.')).toBeVisible();
  expect(note).toBe('Matches the new finance rule');
});

test('teach Breno from notes: a background session produces a draft', async ({ page }) => {
  let list: object[] = [];
  await page.route('**/api/skills', (r) => r.fulfill(ok({ skills: list, can_review: true })));
  let posted = false;
  await page.route('**/api/skills/teach', (r) => {
    posted = true;
    return r.fulfill(ok({ id: 't1', status: 'processing', stage: 'queued' }, 202));
  });
  let polls = 0;
  await page.route('**/api/skills/teach/t1', (r) => {
    polls++;
    if (polls < 2) return r.fulfill(ok({ id: 't1', status: 'processing', stage: 'drafting the skill' }));
    list = [{ ...skill, approved_version: undefined, approved: undefined, latest_version: 1, candidates: [{ ...draft, version: 1 }] }];
    return r.fulfill(ok({ id: 't1', status: 'drafted', skill_id: 's1', result_version: 1 }));
  });

  await page.goto('/skills');
  await page.getByRole('button', { name: 'Teach Breno' }).click();
  await page.getByLabel('Skill name').fill('Refunds');
  await page.getByLabel('Notes').fill('I check the order, file a Jira ticket, and anything over $200 goes to finance.');
  await page.getByRole('button', { name: 'Draft the skill' }).click();
  await expect(page.getByText(/Working: /)).toBeVisible();
  await expect(page.getByText('Breno drafted v1. Review it below before anything uses it.')).toBeVisible({ timeout: 10000 });
  expect(posted).toBe(true);
  await expect(page.getByText('No approved version yet')).toBeVisible();
});

test('a member drafts but can’t approve', async ({ page }) => {
  await page.route('**/api/skills', (r) => r.fulfill(ok({ skills: [skill], can_review: false })));
  await page.goto('/skills');
  await page.getByRole('button', { name: /Refunds/ }).click();
  await expect(page.getByText('A workspace owner or admin reviews drafts before agents use them.')).toBeVisible();
  await expect(page.getByRole('button', { name: /Approve/ })).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Draft changes' })).toBeVisible();
});
