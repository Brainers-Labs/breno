#!/usr/bin/env node
// Fail only on gosec findings that are not in the committed baseline.
// Normalized by rule + repo-relative file + details, so line-number churn does
// not create false "new" findings.
import { spawnSync } from 'node:child_process';
import { readFileSync, writeFileSync, mkdtempSync, rmSync, existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';

const root = resolve(process.cwd());
const tmp = mkdtempSync(join(tmpdir(), 'gosec-'));
const report = join(tmp, 'current.json');

try {
  spawnSync('gosec', ['-fmt=json', '-out=' + report, './apps/api/...'], {
    cwd: root,
    stdio: 'inherit',
  });
  if (!existsSync(report)) {
    console.error('gosec did not produce a report');
    process.exit(1);
  }

  const normalize = (issue) => ({
    rule_id: issue.rule_id,
    file: String(issue.file).replace(/^.*?\/apps\//, 'apps/'),
    details: issue.details,
  });
  const sortKey = (row) => JSON.stringify(row);
  const current = JSON.parse(readFileSync(report, 'utf8')).Issues.map(normalize)
    .sort((a, b) => sortKey(a).localeCompare(sortKey(b)));

  const baselinePath = join(root, 'scripts', 'gosec-baseline.json');
  const baseline = JSON.parse(readFileSync(baselinePath, 'utf8'));

  const seen = new Set(baseline.map(sortKey));
  const fresh = current.filter((row) => !seen.has(sortKey(row)));

  if (fresh.length > 0) {
    console.error('New gosec findings not in the baseline:');
    for (const row of fresh) console.error(`${row.rule_id} ${row.file}: ${row.details}`);
    console.error('If intentional, add them to scripts/gosec-baseline.json with a justification in the PR.');
    process.exit(1);
  }

  console.log(`No new gosec findings beyond the ${baseline.length}-item baseline.`);
} finally {
  rmSync(tmp, { recursive: true, force: true });
}
