#!/usr/bin/env node
// A ratchet on hard-coded hex colours in the two web apps.
//
// DESIGN.md says colour comes from tokens (packages/design-tokens/tokens.css).
// The codebase already contains hex literals that predate that rule, so this
// does not demand zero. It demands NO MORE than the recorded baseline, per
// file: a file may drop hex literals, never gain them, and a file not in the
// baseline may not introduce any.
//
//   node scripts/check-colors.mjs            check (exit 1 on a regression)
//   node scripts/check-colors.mjs --update   rewrite scripts/color-baseline.json
//                                            (do this when you REMOVE hex, to
//                                            lock in the gain)
import { readdirSync, readFileSync, writeFileSync, existsSync, statSync } from 'node:fs';
import { dirname, join, relative, sep } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const baselinePath = join(root, 'scripts/color-baseline.json');
const roots = ['apps/web/app', 'apps/web/components', 'apps/landing/app', 'apps/landing/components', 'apps/landing/lib', 'apps/admin/app', 'apps/admin/components'];
const exts = new Set(['.tsx', '.ts', '.css']);
const skipDirs = new Set(['node_modules', '.next']);
// The tokens themselves, and generated copies of them, are where hex belongs.
const skipFiles = new Set(['tokens.css']);
// Email clients run no stylesheets and no CSS custom properties, so an email body must carry literal
// hex. These files build email HTML in the design tokens' values (the Go emails are held to a palette
// allow-list by apps/api/internal/infrastructure/email/email_test.go; this one uses the same values).
const emailFiles = new Set(['apps/landing/app/api/contact/route.ts']);
const HEX = /(?<![\w&])#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6}|[0-9a-fA-F]{3})\b/g;

function* walk(dir) {
  if (!existsSync(dir)) return;
  for (const name of readdirSync(dir)) {
    const p = join(dir, name);
    const st = statSync(p);
    if (st.isDirectory()) {
      if (!skipDirs.has(name)) yield* walk(p);
    } else if (exts.has(name.slice(name.lastIndexOf('.'))) && !skipFiles.has(name)) {
      yield p;
    }
  }
}

const counts = {};
for (const r of roots) {
  for (const file of walk(join(root, r))) {
    if (emailFiles.has(relative(root, file).split(sep).join('/'))) continue;
    const text = readFileSync(file, 'utf8');
    // ignore url(#id) SVG references
    const n = (text.replace(/url\(#[^)]*\)/g, '').match(HEX) || []).length;
    if (n) counts[relative(root, file).split(sep).join('/')] = n;
  }
}

if (process.argv.includes('--update')) {
  const sorted = Object.fromEntries(Object.entries(counts).sort(([a], [b]) => a.localeCompare(b)));
  writeFileSync(baselinePath, JSON.stringify(sorted, null, 2) + '\n');
  const total = Object.values(sorted).reduce((a, b) => a + b, 0);
  console.log(`baseline written: ${Object.keys(sorted).length} files, ${total} hex literals`);
  process.exit(0);
}

const baseline = existsSync(baselinePath) ? JSON.parse(readFileSync(baselinePath, 'utf8')) : {};
let bad = 0;
for (const [file, n] of Object.entries(counts)) {
  const allowed = baseline[file] ?? 0;
  if (n > allowed) {
    console.error(`REGRESSION ${file}: ${n} hex literals, baseline ${allowed}. Use a token from packages/design-tokens/tokens.css.`);
    bad++;
  }
}
const total = Object.values(counts).reduce((a, b) => a + b, 0);
const base = Object.values(baseline).reduce((a, b) => a + b, 0);
console.log(`${total} hex literals now vs ${base} in the baseline${total < base ? ' (run --update to lock in the gain)' : ''}`);
process.exit(bad ? 1 : 0);
