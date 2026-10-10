#!/usr/bin/env bash
# ==============================================================================
# Breno — live end-to-end runner (workstream 10D)
#
# One command:
#
#     bash scripts/e2e-live.sh
#
# It brings up the real stack in docker-compose.e2e.yml (Postgres + pgvector,
# Redis, Neo4j, MinIO, and the API built from this repository), waits until the
# API answers /api/v1/health/ready, runs the live Playwright specs in
# apps/web/e2e-live against it in a real browser, and tears the stack down.
#
# The exit code IS the test result: 0 only when every spec passed.
#
# Nothing is mocked. The specs talk to the real API over HTTP and the real app
# in a browser; the API writes to a real Postgres, a real Neo4j and a real
# MinIO object store. See docs/runbooks/e2e-live.md for what this proves and
# what it deliberately does not.
#
# Environment:
#   QWEN_API_KEY / GEMINI_API_KEY / GLM_API_KEY / OPENAI_API_KEY / ANTHROPIC_API_KEY
#         passed through to the API so the "answer with a citation" step can
#         generate a real answer. Without one that step is reported SKIPPED.
#   E2E_REQUIRE_MODEL=1   turn that skip into a failure.
#   E2E_KEEP=1            leave the stack running after the suite finishes.
#   E2E_WEB_PORT          the port the Next.js app is served on (default 3200).
#   E2E_API_ORIGIN        the API origin (default http://localhost:8090).
# ==============================================================================
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COMPOSE_FILE="$ROOT/docker-compose.e2e.yml"
API_ORIGIN="${E2E_API_ORIGIN:-http://localhost:8090}"
API_URL="${API_ORIGIN}/api/v1"
WEB_PORT="${E2E_WEB_PORT:-3200}"
PLAYWRIGHT_VERSION="${E2E_PLAYWRIGHT_VERSION:-1.61.1}"

log()  { printf '\n\033[1;36m==> %s\033[0m\n' "$*"; }
warn() { printf '\033[1;33m!! %s\033[0m\n' "$*" >&2; }
fail() { printf '\033[1;31mXX %s\033[0m\n' "$*" >&2; }

STACK_UP=0
NEXT_ENV_SNAPSHOT=""
# `next build` rewrites apps/web/next-env.d.ts to point at whichever distDir it
# just used, so a live run leaves the working tree dirty with a one-line churn
# that has nothing to do with the change under test. Put the file back the way
# it was found — the committed value points at the normal `.next`.
restore_next_env() {
  if [ -n "$NEXT_ENV_SNAPSHOT" ] && [ -f "$NEXT_ENV_SNAPSHOT" ]; then
    cp "$NEXT_ENV_SNAPSHOT" "$ROOT/apps/web/next-env.d.ts" 2>/dev/null || true
    rm -f "$NEXT_ENV_SNAPSHOT"
    NEXT_ENV_SNAPSHOT=""
  fi
}
cleanup() {
  local rc=$?
  restore_next_env
  if [ "$STACK_UP" = "1" ]; then
    if [ "${E2E_KEEP:-0}" = "1" ]; then
      warn "E2E_KEEP=1 — the stack is still up. Remove it with: docker compose -f $COMPOSE_FILE down -v"
    else
      log "Tearing the stack down"
      docker compose -f "$COMPOSE_FILE" down -v --remove-orphans >/dev/null 2>&1 || true
    fi
  fi
  exit "$rc"
}
trap cleanup EXIT

# --- Preflight ---------------------------------------------------------------
command -v docker >/dev/null 2>&1 || { fail "docker is required but was not found on PATH"; exit 2; }
docker info >/dev/null 2>&1 || { fail "the Docker daemon is not reachable (is Docker Desktop running?)"; exit 2; }
command -v node >/dev/null 2>&1 || { fail "node is required to run Playwright"; exit 2; }
command -v curl >/dev/null 2>&1 || { fail "curl is required to wait for readiness"; exit 2; }

# Export the AI keys (empty when unset) so `docker compose` does not warn about
# every one of them, and so a key in this shell reaches the API container.
export QWEN_API_KEY="${QWEN_API_KEY:-}" QWEN_API_BASE="${QWEN_API_BASE:-}" QWEN_MODEL_NAME="${QWEN_MODEL_NAME:-}"
export GEMINI_API_KEY="${GEMINI_API_KEY:-}" GEMINI_API_BASE="${GEMINI_API_BASE:-}" GEMINI_MODEL_NAME="${GEMINI_MODEL_NAME:-}"
export GLM_API_KEY="${GLM_API_KEY:-}" GLM_API_BASE="${GLM_API_BASE:-}" GLM_MODEL_NAME="${GLM_MODEL_NAME:-}"
export OPENAI_API_KEY="${OPENAI_API_KEY:-}" ANTHROPIC_API_KEY="${ANTHROPIC_API_KEY:-}"

have_model=0
for k in QWEN_API_KEY GEMINI_API_KEY GLM_API_KEY OPENAI_API_KEY ANTHROPIC_API_KEY; do
  [ -n "${!k:-}" ] && have_model=1
done
if [ "$have_model" = "0" ]; then
  warn "No AI provider credential in this shell. The 'generates a grounded answer' step"
  warn "will be reported SKIPPED (retrieval, upload, export and deletion still run for real)."
  warn "Set QWEN_API_KEY (or GEMINI_/GLM_/OPENAI_/ANTHROPIC_API_KEY) to exercise it, or"
  warn "E2E_REQUIRE_MODEL=1 to make the missing credential a hard failure."
fi

# --- Stack -------------------------------------------------------------------
log "Bringing the stack up (docker compose -f $COMPOSE_FILE up -d --build)"
if ! docker compose -f "$COMPOSE_FILE" up -d --build; then
  fail "docker compose up failed — see the output above"
  exit 1
fi
STACK_UP=1

log "Waiting for the API at $API_URL/health/ready (up to 7 minutes)"
deadline=$((SECONDS + 420))
until curl -fsS "$API_URL/health/ready" >/dev/null 2>&1; do
  if [ "$SECONDS" -ge "$deadline" ]; then
    fail "the API did not become ready in time"
    docker compose -f "$COMPOSE_FILE" ps || true
    docker compose -f "$COMPOSE_FILE" logs --tail=120 api || true
    exit 1
  fi
  sleep 3
done
log "API is ready — the stack is live"

# --- Playwright --------------------------------------------------------------
cd "$ROOT/apps/web" || { fail "apps/web is missing"; exit 2; }

if [ ! -x node_modules/.bin/playwright ]; then
  log "Installing Playwright $PLAYWRIGHT_VERSION (ephemeral, matching CI)"
  if ! npm install --no-save --no-package-lock "@playwright/test@$PLAYWRIGHT_VERSION"; then
    fail "could not install @playwright/test@$PLAYWRIGHT_VERSION"
    exit 1
  fi
fi

log "Ensuring the chromium browser is present"
if ! npx --no-install playwright install chromium; then
  fail "could not install the chromium browser"
  exit 1
fi

# --- Run ---------------------------------------------------------------------
# Snapshot next-env.d.ts before the build can rewrite it; cleanup restores it.
if [ -f next-env.d.ts ]; then
  NEXT_ENV_SNAPSHOT="$(mktemp)"
  cp next-env.d.ts "$NEXT_ENV_SNAPSHOT"
fi

log "Running the live specs (the exit code below is the suite's result)"
E2E_API_URL="$API_URL" \
E2E_WEB_PORT="$WEB_PORT" \
E2E_WEB_URL="http://localhost:$WEB_PORT" \
npx --no-install playwright test -c playwright.live.config.ts
rc=$?

if [ "$rc" -eq 0 ]; then
  log "PASS — the live suite is green"
else
  fail "FAIL — the live suite exited $rc"
fi
exit "$rc"
