// Live end-to-end: a real MCP client against the real server (workstream 10D).
//
// The app's MCP endpoint is not a stub behind a flag here: this suite registers
// a real account, mints a real `sirmx_mcp_*` token through the product's own
// token API, and then speaks the Streamable HTTP transport at the API root
// (`/mcp`) exactly as an external client would — initialize, tools/list,
// tools/call, DELETE. Every tool call runs as the token's owner against the
// live Postgres, so what it reads and writes is real workspace knowledge.

import { expect, request, test, type APIRequestContext } from '@playwright/test';

import {
  API_URL,
  createMCPToken,
  register,
  uniqueEmail,
  uploadTextDocument,
  waitForIngestion,
  type MCPToken,
  type Session,
} from './support/api';
import { MCPClient } from './support/mcp';

const RARE = 'quibblex-4a71';
const NOTE_MARKER = 'vurmix-2b8e';
const PASSWORD = 'e2e-live-Correct-Horse-1';

const DOC_BODY = `# ${RARE} handover

The ${RARE} handover is chaired by Priya Raman and the backup owner is Tomás Iversen.
The dossier is kept in the Platform space and reviewed every second Friday.`;

test.describe.serial('live: MCP client against the real server', () => {
  let api: APIRequestContext;
  let session: Session;
  let mcpToken: MCPToken;
  let documentId = '';

  test.beforeAll(async () => {
    api = await request.newContext({ baseURL: API_URL });
  });

  test.afterAll(async () => {
    await api?.dispose();
  });

  test('prepares a real workspace: an account, a searchable item and an MCP token', async () => {
    session = await register(
      api,
      uniqueEmail('mcp'),
      PASSWORD,
      'E2E MCP Client',
      `E2E MCP Workspace ${RARE}`,
    );

    const uploaded = await uploadTextDocument(api, session.accessToken, `${RARE}.md`, DOC_BODY);
    documentId = uploaded.id;
    const status = await waitForIngestion(api, session.accessToken, documentId);
    expect(status.status, 'the item MCP will read is searchable').toBe('completed');

    mcpToken = await createMCPToken(api, session.accessToken, 'e2e-live-mcp', ['read', 'write']);
    expect(mcpToken.token, 'a raw MCP token was issued once').toMatch(/^sirmx_mcp_/);
  });

  test('initializes a session, lists tools and calls them against the live server', async () => {
    expect(session, 'the preparation step ran').toBeTruthy();
    const mcp = new MCPClient(api, mcpToken.token);

    await mcp.initialize();

    // tools/list — the advertised tools an external client would see.
    const tools = await mcp.listTools();
    expect(tools, 'tools/list advertises the knowledge tools').toEqual(
      expect.arrayContaining(['search', 'fetch', 'capture_note']),
    );

    // tools/call search — a real retrieval over real workspace knowledge.
    const search = await mcp.callTool('search', { query: RARE });
    expect(search.isError, `search returned an error: ${search.text}`).toBe(false);
    const results = (search.json?.results ?? []) as Array<{ id: string; title: string; url: string }>;
    const hit = results.find((r) => r.id === documentId);
    expect(hit, `search found no result for the uploaded item (${results.length} results)`).toBeTruthy();
    expect(hit!.url, 'the MCP search result links at the item').toContain(`/knowledge/${documentId}`);

    // tools/call fetch — the full item, with the content that was uploaded.
    const fetched = await mcp.callTool('fetch', { id: documentId });
    expect(fetched.isError, `fetch returned an error: ${fetched.text}`).toBe(false);
    expect(fetched.json?.id, 'fetch returns the requested item').toBe(documentId);
    expect(String(fetched.json?.text ?? ''), 'fetch returns the real content').toContain('Priya Raman');

    // tools/call capture_note — a write that lands in the real database.
    const note = `# ${NOTE_MARKER} note\n\nWritten over MCP by the live end-to-end suite.`;
    const captured = await mcp.callTool('capture_note', { title: `${NOTE_MARKER} note`, content: note });
    expect(captured.isError, `capture_note returned an error: ${captured.text}`).toBe(false);
    expect(captured.json?.id, 'capture_note returns the new item id').toBeTruthy();

    // The note is real: the product's own API reports it as this account's.
    const noteStatus = await waitForIngestion(api, session.accessToken, captured.json.id);
    expect(noteStatus.status, 'the note captured over MCP reached the searchable state').toBe('completed');

    await mcp.end();
  });
});
