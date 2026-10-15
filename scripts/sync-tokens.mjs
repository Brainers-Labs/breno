#!/usr/bin/env node
// Copies packages/design-tokens/tokens.css into each app that consumes it.
//   node scripts/sync-tokens.mjs           write the copies
//   node scripts/sync-tokens.mjs --check   exit 1 if a copy has drifted (CI)
import { readFileSync, writeFileSync, existsSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const source = join(root, 'packages/design-tokens/tokens.css');
const targets = ['apps/web/app/tokens.css', 'apps/landing/app/tokens.css', 'apps/admin/app/tokens.css'];
const banner =
  '/* GENERATED from packages/design-tokens/tokens.css by scripts/sync-tokens.mjs. Do not edit here. */\n';

const norm = (s) => s.replace(/\r\n/g, '\n');
const body = banner + norm(readFileSync(source, 'utf8'));
const check = process.argv.includes('--check');
let drift = 0;

for (const t of targets) {
  const path = join(root, t);
  const current = existsSync(path) ? norm(readFileSync(path, 'utf8')) : null;
  if (current === body) {
    console.log(`ok       ${t}`);
    continue;
  }
  if (check) {
    console.error(`DRIFTED  ${t}  (run: node scripts/sync-tokens.mjs)`);
    drift++;
  } else {
    writeFileSync(path, body);
    console.log(`written  ${t}`);
  }
}
process.exit(drift ? 1 : 0);
