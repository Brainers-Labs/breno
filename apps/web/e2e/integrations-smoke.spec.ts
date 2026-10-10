import { test, expect } from '@playwright/test';

// Integrations (ADR-015), network-mocked: an admin connects GitHub through
// Nango's Connect window and the new connection is recorded when the window
// closes; a viewer sees connections without controls; a server without
// Nango says so instead of showing an empty catalog.

const github = {
  unique_key: 'github',
  provider: 'github',
  display_name: 'GitHub',
  connections: [] as object[],
};
const slack = { unique_key: 'slack', provider: 'slack', display_name: 'Slack', connections: [] as object[] };
const connection = {
  id: 'c0000000-0000-4000-8000-000000000001',
  integration: 'github',
  provider: 'github',
  name: 'GitHub',
  state: 'Connected',
  connection_id: 'n-1',
  created_at: new Date().toISOString(),
};

const ok = (data: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify({ success: true, data }) });

test.beforeEach(async ({ page }) => {
  await page.context().addCookies([{ name: 'token', value: 'e2e-test-token', domain: 'localhost', path: '/' }]);
  await page.route('**/api/auth/refresh', (r) => r.fulfill(ok({ refreshed: true })));
});

test('an admin connects an integration through the Connect window', async ({ page }) => {
  let connected = false;
  await page.route('**/api/integrations', (route) =>
    route.fulfill(ok({ can_manage: true, integrations: [slack, { ...github, connections: connected ? [connection] : [] }] }))
  );
  await page.route('**/api/integrations/github/connect', (route) =>
    route.fulfill(ok({ token: 't', connect_link: 'about:blank', expires_at: new Date().toISOString() }))
  );
  let synced = 0;
  await page.route('**/api/integrations/sync', (route) => {
    synced++;
    connected = true;
    return route.fulfill(ok([connection]));
  });

  await page.goto('/admin/integrations');
  await expect(page.getByText('GitHub').first()).toBeVisible();
  const popupOpened = page.waitForEvent('popup');
  await page.locator('li', { hasText: 'GitHub' }).getByRole('button', { name: 'Connect' }).click();
  const popup = await popupOpened;
  await expect(page.getByText('Waiting for the window…')).toBeVisible();
  await popup.close();

  await expect(page.getByText('Connected: GitHub')).toBeVisible();
  expect(synced).toBe(1);
  await expect(page.getByText('1 connected account')).toBeVisible();
  await expect(page.getByRole('button', { name: /disconnect/i })).toBeVisible();
});

test('a viewer sees connections but no controls', async ({ page }) => {
  await page.route('**/api/integrations', (route) =>
    route.fulfill(ok({ can_manage: false, integrations: [{ ...github, connections: [connection] }] }))
  );
  await page.goto('/admin/integrations');
  await expect(page.getByText('1 connected account')).toBeVisible();
  await expect(page.getByRole('button', { name: /^(connect|disconnect|add account)$/i })).toHaveCount(0);
  await expect(page.getByText(/owners and admins can connect/i)).toBeVisible();
});

test('a server without Nango explains why nothing is listed', async ({ page }) => {
  await page.route('**/api/integrations', (route) =>
    route.fulfill({
      status: 503,
      contentType: 'application/json',
      body: JSON.stringify({ success: false, error: { code: 'CONNECTIONS_NOT_CONFIGURED', message: 'connections are not configured (Nango).' } }),
    })
  );
  await page.goto('/admin/integrations');
  await expect(page.getByText("Integrations aren't available yet")).toBeVisible();
  await expect(page.getByText(/NANGO_SERVER_URL/)).toBeVisible();
});

const mcpTool = (over: object) => ({
  id: 't1',
  name: 'create_issue',
  description: 'Create an issue in the tracker',
  input_schema: { type: 'object', properties: { title: { type: 'string' } } },
  annotations: { destructiveHint: false },
  enabled: false,
  risk: 'high',
  changed_since_review: false,
  ...over,
});

test('an admin reviews an MCP tool and enables it with a risk level', async ({ page }) => {
  let tool = mcpTool({});
  const changed = mcpTool({ id: 't2', name: 'send_invoice', changed_since_review: true });
  await page.route('**/api/integrations', (route) => route.fulfill(ok({ can_manage: true, integrations: [] })));
  await page.route('**/api/integrations/mcp', (route) =>
    route.fulfill(
      ok({
        can_manage: true,
        servers: [{ id: 's1', name: 'Tracker', slug: 'tracker', url: 'https://mcp.tracker.example/mcp', auth_mode: 'none', status: 'active', server_info: { version: '2.0.0' }, tools: [tool, changed] }],
      })
    )
  );
  let patched: { enabled: boolean; risk: string } | null = null;
  await page.route('**/api/integrations/mcp/tools/t1', async (route) => {
    patched = route.request().postDataJSON();
    tool = mcpTool({ enabled: true, risk: patched!.risk });
    await route.fulfill(ok(tool));
  });

  await page.goto('/admin/integrations');
  await expect(page.getByRole('heading', { name: 'MCP servers' })).toBeVisible();
  await expect(page.getByText('0 of 2 tools on', { exact: false })).toBeVisible();
  await expect(page.getByText('Changed since review')).toBeVisible();

  await page.getByText('create_issue').click();
  await expect(page.getByText('mcp:tracker/create_issue')).toBeVisible();

  await page.getByLabel('Risk for create_issue').selectOption('medium');
  await page.getByRole('button', { name: 'Review & enable' }).first().click();
  await expect(page.getByText('Enabled create_issue at medium risk.')).toBeVisible();
  expect(patched).toEqual({ enabled: true, risk: 'medium' });
  await expect(page.getByText('1 of 2 tools on', { exact: false })).toBeVisible();
});

test('a viewer sees MCP tools without controls', async ({ page }) => {
  await page.route('**/api/integrations', (route) => route.fulfill(ok({ can_manage: false, integrations: [] })));
  await page.route('**/api/integrations/mcp', (route) =>
    route.fulfill(
      ok({
        can_manage: false,
        servers: [{ id: 's1', name: 'Tracker', slug: 'tracker', url: 'https://mcp.tracker.example/mcp', auth_mode: 'none', status: 'active', server_info: {}, tools: [mcpTool({ enabled: true, risk: 'medium' })] }],
      })
    )
  );
  await page.goto('/admin/integrations');
  await expect(page.getByText('create_issue')).toBeVisible();
  await expect(page.getByText('medium risk')).toBeVisible();
  await expect(page.getByRole('button', { name: /review & enable|turn off|refresh tools|add and discover/i })).toHaveCount(0);
});

test('an admin configures a connection to sync and starts a sync', async ({ page }) => {
  const sync = {
    syncable: true,
    policy: 'ManualOnly',
    config: {},
    settings: [{ key: 'repository', label: 'Repository', help: 'owner/name, e.g. acme/api', required: true }],
  };
  let current: Record<string, unknown> = { ...sync };
  await page.route('**/api/integrations', (route) =>
    route.fulfill(ok({ can_manage: true, integrations: [{ ...github, connections: [{ ...connection, sync: current }] }] }))
  );
  await page.route('**/api/integrations/mcp', (route) => route.fulfill(ok({ can_manage: true, servers: [] })));
  let saved: { policy: string; config: Record<string, string> } | null = null;
  await page.route(`**/api/integrations/connections/${connection.id}/sync`, async (route) => {
    saved = route.request().postDataJSON();
    current = { ...sync, policy: saved!.policy, config: saved!.config };
    await route.fulfill(ok(current));
  });
  let started = false;
  await page.route(`**/api/integrations/connections/${connection.id}/sync-now`, (route) => {
    started = true;
    current = { ...current, last: { state: 'Completed', items_processed: 3, items_failed: 0, finished_at: new Date().toISOString() } };
    return route.fulfill(ok({ id: 'job-1', state: 'Queued' }, ));
  });

  await page.goto('/admin/integrations');
  await expect(page.getByText('Needs: Repository')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Sync now' })).toBeDisabled();
  await page.getByRole('button', { name: 'Sync settings' }).click();
  await page.getByLabel('Sync', { exact: true }).selectOption('EveryHour');
  await page.getByLabel(/Repository/).fill('acme/core');
  await page.getByRole('button', { name: 'Save' }).click();
  await expect(page.getByText('Sync settings saved: Every hour.')).toBeVisible();
  expect(saved).toEqual({ policy: 'EveryHour', config: { repository: 'acme/core' } });

  await page.getByRole('button', { name: 'Sync now' }).click();
  await expect(page.getByText(/Sync started/)).toBeVisible();
  expect(started).toBe(true);
  await expect(page.getByText(/Last sync completed .* 3 items/)).toBeVisible();
});
