import { test, expect, type Page } from '@playwright/test';

// Functional proof that the Knowledge-Graph toolbar actually filters the
// canvas: search-by-name, entity-type dropdown, and the min-confidence slider.
// Graph data is mocked at the network layer so the node set is known exactly,
// and we assert the REAL client-side filter logic (graph-canvas.tsx) by
// counting the ReactFlow nodes it renders. No live Neo4j / no assumptions.

const node = (id: string, name: string, type: string, description: string, confidence: number) => ({
  id, name, type, description, confidence,
  doc_count: 1, evidence_count: 1, status: 'active', processing_version: 'v1.0',
  created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z',
});

// 5 nodes with distinct types + confidences so each filter has a checkable answer.
const NODES = [
  node('n1', 'Alice Anderson', 'PERSON', 'Staff engineer', 0.9),
  node('n2', 'Acme Corporation', 'ORGANIZATION', 'External vendor', 0.8),
  node('n3', 'Project Apollo', 'PROJECT', 'Roadmap initiative', 0.95),
  node('n4', 'Bob Brown', 'PERSON', 'Engineering manager', 0.5),
  node('n5', 'Data Retention Policy', 'POLICY', 'Compliance rule', 0.7),
];
const EDGES = [
  { id: 'e1', type: 'WORKS_ON', confidence: 0.9, source_node_id: 'n1', target_node_id: 'n3',
    supporting_evidence: [], doc_ids: [], doc_count: 1, status: 'active',
    created_at: '2026-01-01T00:00:00Z', updated_at: '2026-01-01T00:00:00Z' },
];

const json = (body: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(body) });

async function mockBackend(page: Page) {
  await page.route('**/api/auth/login', (r) =>
    r.fulfill({ ...json({ success: true, data: { access_token: 'e2e-graph-token', refresh_token: 'r',
      role: 'Admin', user: { id: 'u1', email: 'admin@company-brain.dev', name: 'Admin', role: 'Admin' } } }),
      headers: { 'Set-Cookie': 'token=e2e-graph-token; Path=/; SameSite=Lax' } }));
  await page.route('**/api/auth/refresh', (r) => r.fulfill(json({ success: true, data: {} })));
  // The graph node/edge feed the canvas filters operate on.
  await page.route('**/api/graph?*', (r) => r.fulfill(json({ success: true, data: { nodes: NODES, edges: EDGES } })));
  // Ancillary panels on the page — mock so nothing errors or clobbers the canvas.
  await page.route('**/api/graph/statistics', (r) => r.fulfill(json({ success: true,
    data: { total_entities: 5, total_relationships: 1, graph_density: 0.1, documents_processed: 2 } })));
  await page.route('**/api/graph/review', (r) => r.fulfill(json({ success: true, data: { relationships: [], merges: [] } })));
  await page.route('**/api/graph/as-of*', (r) => r.fulfill(json({ success: true, data: { count: 1 } })));
  await page.route('**/api/documents', (r) => r.fulfill(json({ success: true, data: [] })));
}

// React controlled-input safe: set the value through the native setter and fire
// input+change so React's onChange (and the graph state) actually updates.
async function setSlider(page: Page, selector: string, value: string) {
  await page.$eval(selector, (el, v) => {
    const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value')!.set!;
    setter.call(el, v);
    el.dispatchEvent(new Event('input', { bubbles: true }));
    el.dispatchEvent(new Event('change', { bubbles: true }));
  }, value);
}

test('graph search, type filter, and confidence slider each filter the canvas', async ({ page }) => {
  await mockBackend(page);

  // Log in the way the app does so middleware admits /graph and auth-context is populated.
  await page.goto('/login');
  await page.getByPlaceholder(/admin@company-brain\.dev/i).fill('admin@company-brain.dev');
  await page.locator('input[type="password"]').fill('password123');
  await page.getByRole('button', { name: /sign in/i }).click();
  await expect(page).toHaveURL(/\/dashboard/, { timeout: 20_000 });

  await page.goto('/graph');
  const nodes = page.locator('.react-flow__node');

  // Baseline: all 5 nodes load onto the canvas.
  await expect(nodes).toHaveCount(5, { timeout: 20_000 });

  // 1) SEARCH — by name (case-insensitive). "alice" -> only Alice Anderson.
  const search = page.getByPlaceholder(/Search entities by name/i);
  await search.fill('alice');
  await expect(nodes).toHaveCount(1);
  await expect(page.locator('.react-flow__node', { hasText: 'Alice' })).toHaveCount(1);

  //    …and it matches DESCRIPTION too: "engineer" -> Alice (Staff engineer) + Bob (Engineering manager).
  await search.fill('engineer');
  await expect(nodes).toHaveCount(2);
  await search.fill('');
  await expect(nodes).toHaveCount(5);

  // 2) TYPE filter — PERSON -> Alice + Bob.
  await page.locator('select').selectOption('PERSON');
  await expect(nodes).toHaveCount(2);
  await page.locator('select').selectOption('POLICY');
  await expect(nodes).toHaveCount(1); // Data Retention Policy
  await page.locator('select').selectOption(''); // All Entity Types
  await expect(nodes).toHaveCount(5);

  // 3) CONFIDENCE slider — >= 0.85 keeps Alice (0.9) + Apollo (0.95).
  await setSlider(page, 'input[type="range"].w-24', '0.85');
  await expect(nodes).toHaveCount(2);
  await expect(page.locator('.react-flow__node', { hasText: 'Apollo' })).toHaveCount(1);

  // …and filters COMPOSE: confidence>=0.85 AND type PROJECT -> just Apollo.
  await page.locator('select').selectOption('PROJECT');
  await expect(nodes).toHaveCount(1);
  await expect(page.locator('.react-flow__node', { hasText: 'Apollo' })).toHaveCount(1);
});
