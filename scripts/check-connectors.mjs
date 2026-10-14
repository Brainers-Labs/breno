#!/usr/bin/env node
// Keeps the landing's connectors section honest. It checks, against the API's
// own sources, that:
//   1. the catalog really has more than 1,000 apps (the "1,000+" claim);
//   2. the slider's pool is exactly what the app's LogoBanner shows (the first 28
//      "popular" apps, alphabetical by display name), in the same order;
//   3. every logo in the pool exists under apps/landing/public/assets/connectors;
//   4. the apps listed as bringing knowledge in are exactly the ones the API maps
//      to a native sync (integrations/sync.go syncProviders).
//
//   node scripts/check-connectors.mjs      (exit 1 on any mismatch; run it in CI)
import { readFileSync, existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const read = (p) => readFileSync(join(root, p), 'utf8');
const failures = [];
const fail = (m) => failures.push(m);

// ---- the catalog snapshot
const snapshot = JSON.parse(read('apps/api/internal/integrations/catalog/nango_providers.json'));
// entries are [key, displayName, categories, authMode]
if (snapshot.length <= 1000) fail(`catalog has ${snapshot.length} apps; the landing says "more than 1,000"`);

const popular = snapshot
  .filter((e) => (e[2] || []).includes('popular'))
  .sort((a, b) => (a[1] || a[0]).toLowerCase().localeCompare((b[1] || b[0]).toLowerCase()));
const expected = popular.slice(0, 28).map((e) => ({ key: e[0], name: e[1] || e[0] }));

// ---- the landing's pool
const data = read('apps/landing/components/landing/connectors/data.ts');
const pool = [...data.matchAll(/\{ key: '([^']+)', name: '([^']+)' \}/g)].map((m) => ({ key: m[1], name: m[2] }));

if (pool.length !== expected.length) fail(`pool has ${pool.length} apps, the app's slider has ${expected.length}`);
expected.forEach((e, i) => {
  if (!pool[i] || pool[i].key !== e.key) fail(`pool[${i}] is ${pool[i]?.key}, the app's slider has ${e.key}`);
});
pool.forEach((c) => {
  if (!existsSync(join(root, 'apps/landing/public/assets/connectors', `${c.key}.svg`))) fail(`missing logo for ${c.key}`);
});

// ---- the apps that bring knowledge in
const sync = read('apps/api/internal/integrations/sync.go');
const block = sync.match(/var syncProviders = map\[string\]string\{([\s\S]*?)\n\}/);
if (!block) fail('could not find syncProviders in sync.go');
else {
  const nativeOf = [...block[1].matchAll(/"([a-z0-9-]+)":\s*"([a-z_]+)"/g)].map((m) => m[2]);
  const product = { github: 'GitHub', slack: 'Slack', google_drive: 'Google Drive', gmail: 'Gmail', notion: 'Notion', linear: 'Linear', jira: 'Jira' };
  const unknown = nativeOf.filter((n) => !product[n]);
  if (unknown.length) fail(`sync.go maps to native providers this script does not know: ${[...new Set(unknown)].join(', ')}`);
  const actual = [...new Set(nativeOf.map((n) => product[n]).filter(Boolean))].sort();
  const listed = [...data.matchAll(/BRINGS_KNOWLEDGE_IN = \[([^\]]*)\]/g)][0]?.[1].match(/'([^']+)'/g)?.map((s) => s.slice(1, -1)).sort() ?? [];
  if (JSON.stringify(actual) !== JSON.stringify(listed)) fail(`apps that bring knowledge in: sync.go says [${actual}], the landing lists [${listed}]`);
}

if (failures.length) {
  failures.forEach((f) => console.error('FAIL  ' + f));
  process.exit(1);
}
console.log(`ok  catalog ${snapshot.length} apps · slider pool of ${pool.length} matches the app · 7 apps bring knowledge in`);
