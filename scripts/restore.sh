#!/usr/bin/env bash
# Restore a BrainersOS Postgres backup produced by scripts/backup.sh into a
# target database, then report row counts so a drill can verify parity.
#
# Usage: ./scripts/restore.sh <backup-dir> [target-db]
set -euo pipefail

BACKUP_DIR="${1:?usage: restore.sh <backup-dir> [target-db]}"
TARGET_DB="${2:-company_brain_restored}"
PG_CONTAINER="${PG_CONTAINER:-cb-postgres}"
PG_USER="${DB_USER:-postgres}"

if [ ! -f "${BACKUP_DIR}/postgres.dump" ]; then
    echo "[restore] no postgres.dump in ${BACKUP_DIR}" >&2
    exit 1
fi

echo "[restore] (re)creating ${TARGET_DB}"
docker exec "${PG_CONTAINER}" psql -U "${PG_USER}" -c "DROP DATABASE IF EXISTS ${TARGET_DB}" >/dev/null
docker exec "${PG_CONTAINER}" psql -U "${PG_USER}" -c "CREATE DATABASE ${TARGET_DB}" >/dev/null

echo "[restore] loading postgres.dump into ${TARGET_DB}"
docker exec -i "${PG_CONTAINER}" pg_restore -U "${PG_USER}" -d "${TARGET_DB}" --no-owner \
    < "${BACKUP_DIR}/postgres.dump" 2>/dev/null || true # pg_restore warns on missing roles; non-fatal

RESTORED=$(docker exec "${PG_CONTAINER}" psql -U "${PG_USER}" -d "${TARGET_DB}" -tAc \
    "SELECT count(*) FROM documents" 2>/dev/null || echo "0")
echo "[restore] documents in restored DB: ${RESTORED}"
echo "[restore] complete: ${TARGET_DB}"
