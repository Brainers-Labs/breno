#!/usr/bin/env node
// Copies the Ask Breno widget (packages/ask-breno) into each app that shows it.
//
//   node scripts/sync-ask-breno.mjs           write the copies
//   node scripts/sync-ask-breno.mjs --check   exit 1 if a copy has drifted (CI)
import { readFileSync, writeFileSync, mkdirSync, existsSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const FILES = ['AskBreno.tsx', 'ask-breno.css'];
const APPS = ['web', 'landing', 'admin'];
const BANNER = {
  'AskBreno.tsx': '// GENERATED from packages/ask-breno by scripts/sync-ask-breno.mjs. Do not edit here.\n',
  'ask-breno.css': '/* GENERATED from packages/ask-breno by scripts/sync-ask-breno.mjs. Do not edit here. */\n',
};
const check = process.argv.includes('--check');
let drift = 0;
for (const app of APPS) {
  for (const f of FILES) {
    const want = BANNER[f] + readFileSync(join(root, 'packages/ask-breno', f), 'utf8');
    const out = join(root, 'apps', app, 'components/ask-breno', f);
    const have = existsSync(out) ? readFileSync(out, 'utf8') : null;
    if (have === want) { console.log(`ok       apps/${app}/components/ask-breno/${f}`); continue; }
    drift++;
    if (check) console.error(`DRIFTED  apps/${app}/components/ask-breno/${f}`);
    else { mkdirSync(dirname(out), { recursive: true }); writeFileSync(out, want); console.log(`written  apps/${app}/components/ask-breno/${f}`); }
  }
}
if (check && drift) { console.error('run: node scripts/sync-ask-breno.mjs'); process.exit(1); }
