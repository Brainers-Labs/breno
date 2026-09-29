import { test, expect } from '@playwright/test';

// Approvals inbox (ADR-013), network-mocked: an agent's Slack post waits for
// approval with its exact payload, risk and expiry; approving it posts the
// decision; a member who can't decide sees who can instead.

const agentApproval = {
  id: 'a0000000-0000-4000-8000-000000000001',
  subject_type: 'action',
  subject_id: 'b0000000-0000-4000-8000-000000000001',
  title: 'Slack · post',
  risk: 'medium',
  requested_by: 'u-launcher',
  requested_by_kind: 'agent',
  agent_definition_id: 'd0000000-0000-4000-8000-000000000001',
  agent_version: 2,
  reason: 'Announce the confirmed deadline to the team.',
  payload: { channel: '#team', text: 'Reminder: the API deadline is October 12.' },
  evidence: [{ type: 'agent_task', goal: 'Announce the deadline' }],
  approver_roles: ['owner', 'admin'],
  requester_may_approve: true,
  policy_decision: {},
  status: 'pending',
  expires_at: new Date(Date.now() + 23 * 3600e3).toISOString(),
  decision_note: '',
  created_at: new Date().toISOString(),
  expired: false,
  can_decide: true,
};

test.beforeEach(async ({ page }) => {
  await page.context().addCookies([{ name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' }]);
  await page.route('**/api/auth/refresh', (r) =>
    r.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: { refreshed: true } }) })
  );
});

test('an agent proposal waits with its exact payload and can be approved', async ({ page }) => {
  let pending = [agentApproval];
  await page.route('**/api/approvals?status=pending', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: pending }) })
  );
  let note = '';
  await page.route(`**/api/approvals/${agentApproval.id}/approve`, async (route) => {
    note = route.request().postDataJSON().note;
    pending = [];
    await route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: { approval: { ...agentApproval, status: 'approved' } } }),
    });
  });

  await page.goto('/approvals');
  await expect(page.getByText('Slack · post').first()).toBeVisible();
  await expect(page.getByText('medium risk').first()).toBeVisible();
  await expect(page.getByText('Exactly what will be sent').first()).toBeVisible();
  await expect(page.getByText('Reminder: the API deadline is October 12.').first()).toBeVisible();
  await expect(page.getByText(/Agent · v2/).first()).toBeVisible();

  await page.getByPlaceholder(/add a note/i).first().fill('Looks right');
  await page.getByRole('button', { name: /approve & send/i }).first().click();
  await expect(page.getByText('Approved: Slack · post').first()).toBeVisible();
  expect(note).toBe('Looks right');
  await expect(page.getByText('Nothing waiting').first()).toBeVisible();
});

test('someone who cannot decide sees who can, and a failed send is reported', async ({ page }) => {
  await page.route('**/api/approvals?status=pending', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: [
          { ...agentApproval, risk: 'high', title: 'Gmail · email send', can_decide: false, requester_may_approve: false },
          { ...agentApproval, id: 'a0000000-0000-4000-8000-000000000002' },
        ],
      }),
    })
  );
  await page.route('**/api/approvals/a0000000-0000-4000-8000-000000000002/approve', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({
        success: true,
        data: { approval: { ...agentApproval, status: 'approved' }, subject_error: "Slack isn't connected for this workspace, so nothing was sent" },
      }),
    })
  );

  await page.goto('/approvals');
  await expect(page.getByText('Workspace owners or admins can decide this.').first()).toBeVisible();
  await page.getByRole('button', { name: /approve & send/i }).first().click();
  await expect(page.getByText(/nothing was sent/).first()).toBeVisible();
});

test('/actions redirects to your actions', async ({ page }) => {
  await page.route('**/api/approvals?status=*', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
  );
  await page.route('**/api/actions', (route) =>
    route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data: [] }) })
  );
  await page.route('**/api/agents/definitions/catalog', (route) =>
    route.fulfill({
      status: 200,
      contentType: 'application/json',
      body: JSON.stringify({ success: true, data: { runtimes: [], tools: [{ key: 'slack:slack_post', risk: 'medium' }], presets: {} } }),
    })
  );
  await page.goto('/actions');
  await expect(page).toHaveURL(/\/approvals\?tab=actions/);
  await expect(page.getByText('Draft an action').first()).toBeVisible();
});
