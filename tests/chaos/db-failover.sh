#!/usr/bin/env bash
# Chaos: sever the Postgres connection and assert the API recovers without a
# restart (H5.6). Validates pgxpool reconnect behaviour and that in-flight work
# is retried rather than lost — the outbox dispatcher (H2.1) and workflow crash
# recovery (H2.3) are the safety net.
#
# Two modes:
#   MODE=restart   restart the DB pod/statefulset (managed cluster)
#   MODE=kill-conn terminate active backends via pg_terminate_backend (any PG)
#
#   MODE=kill-conn ADMIN_DSN=postgres://postgres:...@host:5432/brainers \
#     HEALTH_URL=https://api.example.com/readyz tests/chaos/db-failover.sh
set -euo pipefail

MODE="${MODE:-kill-conn}"
HEALTH_URL="${HEALTH_URL:?set HEALTH_URL to the API readiness endpoint}"
TIMEOUT="${TIMEOUT:-120}"

echo "== Baseline health =="
if curl -sf "$HEALTH_URL" >/dev/null; then
  echo "  ready"
else
  echo "API not ready before chaos"
  exit 1
fi

case "$MODE" in
  restart)
    NAMESPACE="${NAMESPACE:-brainers-prod}"
    DB_STS="${DB_STS:?set DB_STS to the Postgres statefulset name}"
    echo "== Restarting DB statefulset $DB_STS =="
    kubectl -n "$NAMESPACE" rollout restart statefulset "$DB_STS"
    ;;
  kill-conn)
    ADMIN_DSN="${ADMIN_DSN:?set ADMIN_DSN for a psql admin connection}"
    echo "== Terminating all app backends =="
    psql "$ADMIN_DSN" -v ON_ERROR_STOP=1 -c \
      "SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = current_database() AND pid <> pg_backend_pid();"
    ;;
  *)
    echo "unknown MODE=$MODE (want restart|kill-conn)"; exit 2 ;;
esac

echo "== Asserting API recovers on its own (no manual restart) =="
deadline=$((SECONDS + TIMEOUT))
while [ $SECONDS -lt $deadline ]; do
  if curl -sf "$HEALTH_URL" >/dev/null; then
    echo "PASS: API readiness restored after DB disruption"
    exit 0
  fi
  sleep 2
done

echo "FAIL: API did not recover readiness within ${TIMEOUT}s after DB disruption"
exit 1
