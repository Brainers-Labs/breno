#!/usr/bin/env bash
# docs-lint (H5.7): enforce docs/code parity. Every capability documented in
# docs/CAPABILITIES.md must reference a test that actually exists, so the docs
# cannot claim a capability the code no longer proves. Fails non-zero on the
# first dangling reference.
#
# Reference format in the doc: path/to/file_test.go::TestFuncName
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
DOC="$ROOT/docs/CAPABILITIES.md"

if [ ! -f "$DOC" ]; then
  echo "docs-lint: $DOC not found"; exit 1
fi

# Pull every "file_test.go::TestName" token out of the doc.
refs=$(grep -oE '[A-Za-z0-9_./-]+_test\.go::[A-Za-z0-9_]+' "$DOC" | sort -u)

if [ -z "$refs" ]; then
  echo "docs-lint: no capability references found in CAPABILITIES.md"; exit 1
fi

fail=0
count=0
while IFS= read -r ref; do
  file="${ref%%::*}"
  func="${ref##*::}"
  count=$((count + 1))
  if [ ! -f "$ROOT/$file" ]; then
    echo "MISSING FILE: $file (referenced as $ref)"
    fail=1
    continue
  fi
  if ! grep -qE "func +${func}\b" "$ROOT/$file"; then
    echo "MISSING TEST: func $func not found in $file"
    fail=1
    continue
  fi
done <<< "$refs"

if [ "$fail" -ne 0 ]; then
  echo "docs-lint: FAILED — CAPABILITIES.md references tests that do not exist"
  exit 1
fi

echo "docs-lint: OK — $count documented capabilities each map to an existing test"
