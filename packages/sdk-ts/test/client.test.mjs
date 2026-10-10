import { test, before, after } from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';

const sdk = await import('../dist/index.js');
const { BrenoClient, PermissionError, RateLimitError, NotFoundError, AuthenticationError } = sdk;

const TOKEN = 'sirmx_mcp_test';
const routes = new Map();
let last = null;
let server;
let client;

const ok = (data, meta) => (req, res) => {
  res.writeHead(200, { 'Content-Type': 'application/json' });
  res.end(JSON.stringify({ success: true, data, meta }));
};
const fail = (status, code, message, headers = {}) => (req, res) => {
  res.writeHead(status, { 'Content-Type': 'application/json', ...headers });
  res.end(JSON.stringify({ success: false, error: { code, message, details: code === 'INSUFFICIENT_SCOPE' ? { required_scope: 'export' } : undefined } }));
};

before(async () => {
  server = http.createServer((req, res) => {
    const chunks = [];
    req.on('data', (c) => chunks.push(c));
    req.on('end', () => {
      const url = new URL(req.url, 'http://x');
      last = { method: req.method, url, headers: req.headers, body: Buffer.concat(chunks) };
      assert.equal(req.headers.authorization, `Bearer ${TOKEN}`);
      const h = routes.get(`${req.method} ${url.pathname}`);
      if (!h) {
        res.writeHead(404);
        return res.end('no route');
      }
      h(req, res);
    });
  });
  await new Promise((r) => server.listen(0, r));
  client = new BrenoClient({ baseUrl: `http://127.0.0.1:${server.address().port}`, token: TOKEN });
});
after(() => server.close());

test('base URL gets /api/v1', () => {
  assert.equal(new BrenoClient({ baseUrl: 'https://b.test/', token: 't' }).baseUrl, 'https://b.test/api/v1');
  assert.equal(new BrenoClient({ baseUrl: 'https://b.test/api/v1', token: 't' }).baseUrl, 'https://b.test/api/v1');
});

test('listDocuments sends filters and pages', async () => {
  routes.set('GET /api/v1/documents', (req, res) => {
    const off = new URL(req.url, 'http://x').searchParams.get('offset');
    if (!off) return ok([{ id: 'd1', title: 'One', source: { provider: 'slack' } }], { limit: 1, offset: 0, count: 1, has_more: true })(req, res);
    return ok([{ id: 'd2', title: 'Two' }], { limit: 1, offset: 1, count: 1, has_more: false })(req, res);
  });
  const page = await client.listDocuments({ limit: 1, source_type: 'note', owner: 'me', q: 'plan', updated_since: new Date('2026-01-02T03:04:05Z') });
  const q = last.url.searchParams;
  assert.equal(q.get('source_type'), 'note');
  assert.equal(q.get('owner'), 'me');
  assert.equal(q.get('q'), 'plan');
  assert.equal(q.get('updated_since'), '2026-01-02T03:04:05.000Z');
  assert.equal(page.items[0].source.provider, 'slack');
  assert.equal(page.meta.has_more, true);
  const ids = [];
  for await (const d of client.iterateDocuments({ limit: 1 })) ids.push(d.id);
  assert.deepEqual(ids, ['d1', 'd2']);
});

test('listDocumentCards', async () => {
  routes.set('GET /api/v1/documents/cards', ok([{ id: 'c1', summary: 'S' }], { limit: 50, offset: 0, count: 1, has_more: false }));
  const p = await client.listDocumentCards({ tag: 'x' });
  assert.equal(p.items[0].summary, 'S');
  assert.equal(last.url.searchParams.get('tag'), 'x');
});

test('getDocument / getText / getContent', async () => {
  routes.set('GET /api/v1/documents/d1', ok({ id: 'd1', title: 'T' }));
  routes.set('GET /api/v1/documents/d1/text', ok({ document_id: 'd1', text: 'hello' }));
  routes.set('GET /api/v1/documents/d1/content', ok({ document_id: 'd1', plain_text: 'p', content_json: null }));
  assert.equal((await client.getDocument('d1')).title, 'T');
  assert.equal((await client.getText('d1')).text, 'hello');
  assert.equal((await client.getContent('d1')).plain_text, 'p');
});

test('updateNote', async () => {
  routes.set('PATCH /api/v1/documents/n1/content', ok({ id: 'n1', updated_at: 'x', previous_version: 3 }));
  const r = await client.updateNote('n1', { plain_text: 'new' });
  assert.equal(r.previous_version, 3);
  assert.deepEqual(JSON.parse(last.body), { plain_text: 'new' });
});

test('search', async () => {
  routes.set('POST /api/v1/search/query', ok([{ document_id: 'd1', text: 'x', source: { provider: 'notion', url: 'https://n' } }]));
  const r = await client.search('zebra');
  assert.equal(r[0].source.url, 'https://n');
  assert.deepEqual(JSON.parse(last.body), { query: 'zebra' });
});

test('search sends the filter set as JSON', async () => {
  routes.set('POST /api/v1/search/query', ok([]));
  await client.search('zebra', { filters: { tags: ['finance', 'board'], date_from: '2026-01-01' } });
  assert.deepEqual(JSON.parse(last.body), {
    query: 'zebra',
    filters: { tags: ['finance', 'board'], date_from: '2026-01-01' },
  });
});

test('ask', async () => {
  routes.set('POST /api/v1/search/ask', ok({ answer: '42', evidence: [{ document_id: 'd1' }] }));
  const a = await client.ask('why?');
  assert.equal(a.answer, '42');
  assert.equal(JSON.parse(last.body).question, 'why?');
});

test('askStream yields chunks then done', async () => {
  routes.set('GET /api/v1/search/ask/stream', (req, res) => {
    res.writeHead(200, { 'Content-Type': 'text/event-stream' });
    res.write('event: chunk\ndata: {"text":"Hel"}\n\n');
    setTimeout(() => {
      res.write('event: chunk\ndata: {"text":"lo"}\n\nevent: done\ndata: {"answer":"Hello","evidence":[]}\n\n');
      res.end();
    }, 10);
  });
  let text = '';
  let final;
  for await (const ev of client.askStream({ question: 'q?', sources: 'knowledge' })) {
    if (ev.type === 'chunk') text += ev.text;
    else final = ev.answer;
  }
  assert.equal(text, 'Hello');
  assert.equal(final.answer, 'Hello');
  assert.equal(last.url.searchParams.get('question'), 'q?');
});

test('askStream repeats a set-valued filter', async () => {
  routes.set('GET /api/v1/search/ask/stream', (req, res) => {
    res.writeHead(200, { 'Content-Type': 'text/event-stream' });
    res.end('event: done\ndata: {"answer":"","evidence":[]}\n\n');
  });
  for await (const _ of client.askStream({
    question: 'q?',
    filters: { source_types: ['note', 'link'], space_ids: ['s1'] },
  })) { /* drain */ }
  assert.deepEqual(last.url.searchParams.getAll('source_type'), ['note', 'link']);
  assert.deepEqual(last.url.searchParams.getAll('space_id'), ['s1']);
});

test('askStream error event throws', async () => {
  routes.set('GET /api/v1/search/ask/stream', (req, res) => {
    res.writeHead(200, { 'Content-Type': 'text/event-stream' });
    res.end('event: error\ndata: {"message":"model down"}\n\n');
  });
  await assert.rejects(async () => {
    for await (const _ of client.askStream('q')) {
    }
  }, /model down/);
});

test('export and exportZip', async () => {
  routes.set('POST /api/v1/knowledge/export', ok({ bundle_version: '1', documents: [{ title: 'A', content: 'x' }] }));
  const b = await client.export(['d1']);
  assert.equal(b.documents[0].title, 'A');
  assert.deepEqual(JSON.parse(last.body), { doc_ids: ['d1'] });
  routes.set('POST /api/v1/knowledge/export/zip', (req, res) => {
    res.writeHead(200, { 'Content-Type': 'application/zip' });
    res.end(Buffer.from('PK\x03\x04zip'));
  });
  const z = await client.exportZip();
  assert.equal(z.length, 7);
  assert.equal(String.fromCharCode(z[0], z[1]), 'PK');
});

test('uploadFile and captureNote send multipart', async () => {
  routes.set('POST /api/v1/documents/upload', (req, res) => {
    res.writeHead(201, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ success: true, data: { id: 'u1', status: 'queued', duplicate: false } }));
  });
  const u = await client.uploadFile(new TextEncoder().encode('%PDF'), 'a.pdf', { visibility: 'private' });
  assert.equal(u.id, 'u1');
  const body = last.body.toString();
  assert.match(last.headers['content-type'], /multipart\/form-data/);
  assert.match(body, /filename="a.pdf"/);
  assert.match(body, /name="visibility"\r\n\r\nprivate/);
  await client.captureNote('Plan', '# Plan');
  const nb = last.body.toString();
  assert.match(nb, /filename="Plan.md"/);
  assert.match(nb, /name="source_type"\r\n\r\nnote/);
  assert.match(nb, /# Plan/);
});

test('captureUrl', async () => {
  routes.set('POST /api/v1/documents/capture', (req, res) => {
    res.writeHead(202, { 'Content-Type': 'application/json' });
    res.end(JSON.stringify({ success: true, data: { document_id: 'c1', job_id: 'j', status: 'queued', duplicate: true } }));
  });
  const r = await client.captureUrl('https://e.test');
  assert.equal(r.duplicate, true);
  assert.deepEqual(JSON.parse(last.body), { url: 'https://e.test' });
});

test('listSources merges connectors and connections', async () => {
  routes.set('GET /api/v1/connectors', ok([{ id: 'n1', provider_name: 'github' }]));
  routes.set('GET /api/v1/integrations/connections', ok({ connections: [{ id: 'h1', provider: 'notion' }] }));
  const s = await client.listSources();
  assert.equal(s.connectors[0].provider_name, 'github');
  assert.equal(s.connections[0].provider, 'notion');
});

test('typed errors', async () => {
  routes.set('POST /api/v1/knowledge/export', fail(403, 'INSUFFICIENT_SCOPE', "This token lacks the 'export' scope"));
  await assert.rejects(client.export(), (e) => e instanceof PermissionError && e.code === 'INSUFFICIENT_SCOPE' && e.details.required_scope === 'export');
  routes.set('GET /api/v1/documents', fail(429, 'RATE_LIMIT_EXCEEDED', 'slow down', { 'Retry-After': '60' }));
  await assert.rejects(client.listDocuments(), (e) => e instanceof RateLimitError && e.retryAfter === 60);
  routes.set('GET /api/v1/documents/x', fail(404, 'NOT_FOUND', 'document not found'));
  await assert.rejects(client.getDocument('x'), NotFoundError);
  routes.set('GET /api/v1/documents/y', fail(401, 'INVALID_TOKEN', 'revoked'));
  await assert.rejects(client.getDocument('y'), AuthenticationError);
});
