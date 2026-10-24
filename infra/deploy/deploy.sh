#!/usr/bin/env bash
# One command for the whole backend on this host.
#
#   ./deploy.sh init      create .env with fresh secrets (once)
#   ./deploy.sh up        build, migrate, start everything (also how you update)
#   ./deploy.sh update    git pull, then up
#   ./deploy.sh admin-create <email> <name> <viewer|operator>   add an admin-portal administrator
#   ./deploy.sh demo-access mint|list|revoke ...   demo access links (docs/runbooks/demo-access.md)
#   ./deploy.sh nango-setup  register the core integrations in Nango from the developer apps in .env
#   ./deploy.sh status    is it healthy, and what is configured
#   ./deploy.sh logs [service]
#   ./deploy.sh psql      a psql shell as the superuser
#   ./deploy.sh backup    full daily backup (Postgres, Nango, Neo4j, .env), encrypted, copied off-site
#   ./deploy.sh backup-verify   restore the newest off-site backup into a scratch database and check it
#   ./deploy.sh down      stop (data stays); `down -v` would delete it, so it is refused
set -euo pipefail
cd "$(dirname "$0")"

DC=(docker compose --env-file .env -f docker-compose.prod.yml)

die() { echo "error: $*" >&2; exit 1; }
need() { command -v "$1" >/dev/null || die "$1 is required"; }

secret() { openssl rand -hex "${1:-24}"; }

cmd_init() {
  need openssl
  [ -f .env ] && die ".env already exists; refusing to overwrite its secrets. Edit it by hand."
  cp .env.example .env
  set_kv() { # key value
    if grep -q "^$1=" .env; then
      # portable in-place edit (macOS and Linux)
      tmp=$(mktemp); awk -v k="$1" -v v="$2" 'BEGIN{FS=OFS="="} $1==k{print k"="v; next} {print}' .env > "$tmp" && cat "$tmp" > .env && rm -f "$tmp"
    fi
  }
  set_kv POSTGRES_PASSWORD "$(secret 24)"
  set_kv APP_DB_PASSWORD "$(secret 24)"
  set_kv PLATFORM_DB_PASSWORD "$(secret 24)"
  set_kv NEO4J_PASSWORD "$(secret 24)"
  set_kv REDIS_PASSWORD "$(secret 24)"
  set_kv S3_ACCESS_KEY_ID "brn$(secret 8)"
  set_kv S3_SECRET_ACCESS_KEY "$(secret 24)"
  set_kv NANGO_ENCRYPTION_KEY "$(openssl rand -base64 32 | tr -d '\n')"
  set_kv NANGO_ADMIN_KEY "$(openssl rand -base64 32 | tr -d '\n')"
  set_kv NANGO_DB_PASSWORD "$(secret 24)"
  set_kv NANGO_DASHBOARD_PASSWORD "$(secret 16)"
  set_kv NANGO_WEBHOOK_SECRET "$(secret 24)"
  set_kv JWT_SECRET "$(openssl rand -base64 48 | tr -d '\n')"
  set_kv CREDENTIAL_ENCRYPTION_KEY "$(openssl rand -base64 32 | tr -d '\n')"
  chmod 600 .env
  echo "Created .env with fresh secrets. Now edit it: API_DOMAIN, FRONTEND_URL, a model key (GEMINI_API_KEY)."
  echo "Back up the file somewhere safe: CREDENTIAL_ENCRYPTION_KEY cannot be recovered."
}

check_env() {
  DC=(docker compose --env-file .env -f docker-compose.prod.yml)
  [ -f .env ] || die "no .env; run ./deploy.sh init"
  # shellcheck disable=SC1091
  set -a; . ./.env; set +a
  for k in API_DOMAIN FRONTEND_URL POSTGRES_PASSWORD APP_DB_PASSWORD PLATFORM_DB_PASSWORD NEO4J_PASSWORD REDIS_PASSWORD S3_ACCESS_KEY_ID S3_SECRET_ACCESS_KEY JWT_SECRET CREDENTIAL_ENCRYPTION_KEY; do
    [ -n "${!k:-}" ] || die "$k is empty in .env"
  done
  # No S3_ENDPOINT = the bundled MinIO holds uploads; with one (R2, S3) it does not start.
  [ -z "${S3_ENDPOINT:-}" ] && DC+=(--profile local-storage)
  if [ "${NANGO_ENABLED:-false}" = true ]; then
    for k in NANGO_DOMAIN NANGO_CONNECT_DOMAIN NANGO_ENCRYPTION_KEY NANGO_ADMIN_KEY NANGO_DB_PASSWORD NANGO_DASHBOARD_PASSWORD; do
      [ -n "${!k:-}" ] || die "NANGO_ENABLED=true but $k is empty in .env"
    done
    DC+=(--profile nango)
  fi
  if [ -z "${GEMINI_API_KEY:-}${QWEN_API_KEY:-}${OPENAI_API_KEY:-}${ANTHROPIC_API_KEY:-}" ]; then
    die "set a model key (GEMINI_API_KEY, QWEN_API_KEY, OPENAI_API_KEY or ANTHROPIC_API_KEY): the API refuses to start in production without one"
  fi
}

cmd_up() {
  need docker; check_env
  "${DC[@]}" build api-image
  "${DC[@]}" up -d --remove-orphans
  echo "waiting for the API to report ready..."
  for i in $(seq 1 90); do
    st=$("${DC[@]}" ps --format '{{.Service}} {{.Health}}' api 2>/dev/null | awk '{print $2}')
    [ "$st" = "healthy" ] && { echo "API is healthy."; cmd_status; return 0; }
    sleep 4
  done
  echo "The API did not become healthy. Last log lines:" >&2
  "${DC[@]}" logs --tail 40 api migrate dbroles >&2 || true
  exit 1
}

cmd_status() {
  check_env
  "${DC[@]}" ps
  local scheme=https port=${HTTPS_PORT:-443}
  local url="https://${API_DOMAIN}"; [ "$port" != 443 ] && url="https://${API_DOMAIN}:${port}"
  echo; echo "public check: $url/api/v1/health/ready"
  curl -ksS -m 10 "$url/api/v1/health/ready" || echo "(not reachable from here: DNS, firewall, or still starting)"
  echo
  echo "nango: $([ "${NANGO_ENABLED:-false}" = true ] && echo "on ($([ -n "${NANGO_SECRET_KEY:-}" ] && echo 'API linked' || echo 'API NOT linked: NANGO_SECRET_KEY empty'))" || echo off)"
  echo "configured: model=$([ -n "${GEMINI_API_KEY:-}${QWEN_API_KEY:-}${OPENAI_API_KEY:-}${ANTHROPIC_API_KEY:-}" ] && echo yes || echo NO)  paystack=$([ -n "${PAYSTACK_SECRET_KEY:-}" ] && echo yes || echo 'no (waiting for the key)')  stripe=$([ -n "${STRIPE_SECRET_KEY:-}" ] && echo yes || echo no)  email=$([ -n "${RESEND_API_KEY:-}" ] && echo yes || echo no)"
}

cmd_nango_setup() {
  check_env
  [ "${NANGO_ENABLED:-false}" = true ] || die "set NANGO_ENABLED=true in .env and run ./deploy.sh up first"
  [ -n "${NANGO_SECRET_KEY:-}" ] || die "NANGO_SECRET_KEY is empty: copy it from Nango's dashboard (Environment settings) into .env, then ./deploy.sh up"
  "${DC[@]}" --profile nango-setup run --rm nango-setup
}

cmd_admin_create() {
  check_env
  local email="${1:-}" name="${2:-}" role="${3:-viewer}"
  [ -n "$email" ] || die "usage: ./deploy.sh admin-create <email> \"<name>\" <viewer|operator>"
  "${DC[@]}" run --rm --no-deps --entrypoint /app/company-brain-seed-platform-admin \
    -e MIGRATION_DATABASE_URL="postgres://postgres:${POSTGRES_PASSWORD}@postgres:5432/${DB_NAME}?sslmode=require" \
    migrate -email "$email" -name "$name" -role "$role"
}

cmd_demo_access() {
  check_env
  "${DC[@]}" run --rm --no-deps --entrypoint /app/company-brain-demo-access     -e MIGRATION_DATABASE_URL="postgres://postgres:${POSTGRES_PASSWORD}@postgres:5432/${DB_NAME}?sslmode=require"     migrate "$@"
}

case "${1:-}" in
  init) cmd_init ;;
  up) cmd_up ;;
  update) git -C ../.. pull --ff-only && cmd_up ;;
  status) cmd_status ;;
  logs) shift; check_env; "${DC[@]}" logs -f --tail 100 "$@" ;;
  psql) check_env; "${DC[@]}" exec -e PGPASSWORD="$POSTGRES_PASSWORD" postgres psql -U postgres -d "$DB_NAME" ;;
  admin-create) shift; cmd_admin_create "$@" ;;
  demo-access) shift; cmd_demo_access "$@" ;;
  nango-setup) cmd_nango_setup ;;
  backup) ./backup-daily.sh run ;;
  backup-verify) ./backup-daily.sh verify ;;
  down) shift; [ "${1:-}" = "-v" ] && die "refusing to delete the data volumes"; check_env; "${DC[@]}" down ;;
  *) sed -n '2,15p' "$0"; exit 1 ;;
esac
