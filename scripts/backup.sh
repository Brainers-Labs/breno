#!/usr/bin/env bash
# Backup BrainersOS stateful stores (Postgres + Neo4j) to a timestamped
# directory. In production, BACKUP_DEST should be an object-store path synced
# by `aws s3 cp`/`gcloud storage cp` after this script runs; locally it is a
# directory. Idempotent and safe to run on a schedule (cron / K8s CronJob).
#
# Usage: BACKUP_DEST=/backups ./scripts/backup.sh
set -euo pipefail

PG_CONTAINER="${PG_CONTAINER:-cb-postgres}"
NEO4J_CONTAINER="${NEO4J_CONTAINER:-cb-neo4j}"
PG_USER="${DB_USER:-postgres}"
PG_DB="${DB_NAME:-company_brain_dev}"
NEO4J_USER="${NEO4J_USER:-neo4j}"
NEO4J_PASSWORD="${NEO4J_PASSWORD:-company_brain_pass}"

STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
DEST="${BACKUP_DEST:-./backups}/${STAMP}"
mkdir -p "${DEST}"

echo "[backup] Postgres ${PG_DB} -> ${DEST}/postgres.dump"
# Custom format (-Fc) enables parallel, selective restore.
docker exec "${PG_CONTAINER}" pg_dump -U "${PG_USER}" -d "${PG_DB}" -Fc \
    > "${DEST}/postgres.dump"

echo "[backup] Neo4j -> ${DEST}/neo4j.cypher"
# APOC export produces a portable, restore-anywhere Cypher script.
docker exec "${NEO4J_CONTAINER}" cypher-shell -u "${NEO4J_USER}" -p "${NEO4J_PASSWORD}" \
    "CALL apoc.export.cypher.all(null, {stream:true}) YIELD cypherStatements RETURN cypherStatements" \
    > "${DEST}/neo4j.cypher" 2>/dev/null || \
    echo "[backup] WARN: Neo4j export skipped (apoc.export may be disabled; enable apoc.export.file.enabled)"

# Record what was captured so the restore drill can verify.
docker exec "${PG_CONTAINER}" psql -U "${PG_USER}" -d "${PG_DB}" -tAc \
    "SELECT 'documents='||count(*) FROM documents" > "${DEST}/manifest.txt" 2>/dev/null || true

echo "[backup] complete: ${DEST}"
echo "${DEST}"
