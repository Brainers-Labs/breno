import assert from 'node:assert';

// minimal fetch mock that records headers
let lastHeaders = null;
global.fetch = async (url, opts) => {
  lastHeaders = opts.headers;
  return {
    ok: true,
    status: 200,
    json: async () => ({ success: true }),
    text: async () => JSON.stringify({ success: true }),
  };
};

// Build first then import
const { Client, SDKError } = await import('./dist/client.js');

{
  const personalId = 'personal-wid-001';
  const client = new Client({ baseURL: 'http://example.com', token: 't', workspaceId: personalId });
  await client.memory.consolidate();
  assert.equal(lastHeaders['X-Workspace-ID'], personalId, 'personal header');
  console.log('PASS personal WithWorkspace header');
}

{
  const client = new Client({ baseURL: 'http://example.com', token: 't' });
  const orgId = 'org-wid-002';
  client.withWorkspace(orgId);
  await client.memory.consolidate();
  assert.equal(lastHeaders['X-Workspace-ID'], orgId, 'org header via withWorkspace');
  assert.equal(client.getWorkspaceId(), orgId);
  console.log('PASS org withWorkspace');
}

{
  const clientWid = 'client-wid';
  const explicitWid = 'explicit-wid';
  const client = new Client({ baseURL: 'http://example.com', token: 't', workspaceId: clientWid });
  // mock recall endpoint
  global.fetch = async (url, opts) => {
    lastHeaders = opts.headers;
    assert.equal(lastHeaders['X-Workspace-ID'], explicitWid, 'explicit overrides client');
    return { ok: true, status: 200, json: async () => ([]), text: async () => '[]' };
  };
  await client.memory.recall(explicitWid, 'q');
  console.log('PASS explicit param overrides');
}

{
  // no workspace falls back with WARN (console.warn)
  let warned = false;
  const origWarn = console.warn;
  console.warn = () => { warned = true; };
  global.fetch = async (url, opts) => {
    lastHeaders = opts.headers;
    assert.equal(lastHeaders['X-Workspace-ID'], undefined, 'no header when no workspace');
    return { ok: true, status: 200, json: async () => ({ success: true }), text: async () => '{}' };
  };
  const client = new Client({ baseURL: 'http://example.com', token: 't' });
  await client.memory.consolidate();
  assert.equal(warned, true, 'should warn fallback');
  console.warn = origWarn;
  console.log('PASS fallback WARN');
}

{
  global.fetch = async () => ({
    ok: false, status: 403, text: async () => 'forbidden: sensitivity "confidential" not granted', json: async () => ({}),
  });
  const client = new Client({ baseURL: 'http://example.com', token: 't', workspaceId: 'wid' });
  try {
    await client.memory.consolidate();
    assert.fail('should throw');
  } catch (e) {
    assert(e instanceof SDKError);
    assert.equal(e.code, 'SENSITIVITY_DENIED');
    assert.equal(e.status, 403);
    console.log('PASS SDKError FORBIDDEN mapping');
  }
}

console.log('All SDK-TS workspace tests passed');
