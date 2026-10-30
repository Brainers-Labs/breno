// The SDK's model field lists (compile-time tied to its TypeScript types in
// src/fields.ts) must equal the OpenAPI schemas' properties.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const { MODEL_FIELDS } = await import('../dist/index.js');
const specPath = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../../docs/openapi.yaml');

function specProperties(spec, name) {
  const lines = spec.split('\n');
  const s = lines.indexOf('  schemas:');
  const start = lines.indexOf(`    ${name}:`, s);
  assert.ok(s >= 0 && start > s, `schema ${name} not in spec`);
  const out = [];
  let inProps = false;
  for (const l of lines.slice(start + 1)) {
    if (l.trim() !== '' && !l.startsWith('      ')) break;
    if (l === '      properties:') {
      inProps = true;
      continue;
    }
    if (inProps && l.startsWith('      ') && !l.startsWith('       ')) inProps = false;
    const m = /^        ([a-z_]+):/.exec(l);
    if (inProps && m) out.push(m[1]);
  }
  return out;
}

test('SDK models match the OpenAPI schemas', { skip: !existsSync(specPath) && 'docs/openapi.yaml not present' }, () => {
  // Normalize CRLF: exact-value line matching fails on Windows checkouts.
  const spec = readFileSync(specPath, 'utf8').replaceAll('\r\n', '\n');
  for (const [name, fields] of Object.entries(MODEL_FIELDS)) {
    assert.deepEqual([...fields].sort(), specProperties(spec, name).sort(), `${name} drifted from the spec`);
  }
});
