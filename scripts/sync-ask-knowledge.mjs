#!/usr/bin/env node
// Copies the documentation (apps/landing/content/docs) into the Ask Breno
// knowledge base (apps/api/internal/askbreno/knowledge/docs), so the answering
// service reads exactly what the website publishes. One source, one copy.
//
//   node scripts/sync-ask-knowledge.mjs           write the copies
//   node scripts/sync-ask-knowledge.mjs --check   exit 1 if a copy has drifted (CI)
import { readdirSync, readFileSync, writeFileSync, mkdirSync, existsSync, rmSync, statSync } from 'node:fs';
import { join, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const src = join(root, 'apps/landing/content/docs');
const dst = join(root, 'apps/api/internal/askbreno/knowledge/docs');
const check = process.argv.includes('--check');

const files = [];
for (const section of readdirSync(src)) {
  const dir = join(src, section);
  if (!statSync(dir).isDirectory()) continue;
  for (const f of readdirSync(dir)) if (f.endsWith('.md')) files.push([section, f]);
}

let drift = 0;
const want = new Set();
for (const [section, f] of files) {
  const name = `${section}__${f}`;
  want.add(name);
  const text = readFileSync(join(src, section, f), 'utf8');
  const out = join(dst, name);
  const have = existsSync(out) ? readFileSync(out, 'utf8') : null;
  if (have === text) continue;
  drift++;
  if (check) console.error(`DRIFTED  ${name}`);
  else {
    mkdirSync(dst, { recursive: true });
    writeFileSync(out, text);
    console.log(`written  ${name}`);
  }
}
if (existsSync(dst)) {
  for (const f of readdirSync(dst)) {
    if (f.endsWith('.md') && !want.has(f)) {
      drift++;
      if (check) console.error(`STALE    ${f}`);
      else rmSync(join(dst, f));
    }
  }
}
if (check && drift) {
  console.error('run: node scripts/sync-ask-knowledge.mjs');
  process.exit(1);
}
console.log(check ? `ok  ${files.length} docs in sync` : `done  ${files.length} docs`);
