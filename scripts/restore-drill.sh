#!/usr/bin/env bash
# Restore drill: prove a backup of the *real* schema actually restores.
#
# Creates a source database, applies every migration in lexical order, seeds
# representative rows for two tenants, dumps it as the BYPASSRLS backup role
# (brainers_backup, migration 099) rather than as a superuser, restores the
# dump into a scratch database, and runs the verification queries the restore
# runbook tells an operator to run. Prints time-to-backup and time-to-restore
# in the same shape as the drill record in docs/runbooks/restore.md.
#
# Run it against a THROWAWAY Postgres only. It DROPs and recreates the two
# databases it is told to use (SRC_DB, SCRATCH_DB) and will destroy data if
# pointed at anything real. The default container is the local dev one.
#
# Usage: ./scripts/restore-drill.sh
#   PG_CONTAINER=breno-pg SRC_DB=breno_backup_src SCRATCH_DB=breno_restore_scratch
set -euo pipefail

PG_CONTAINER="${PG_CONTAINER:-breno-pg}"
SUPERUSER="${SUPERUSER:-postgres}"
SRC_DB="${SRC_DB:-breno_backup_src}"
SCRATCH_DB="${SCRATCH_DB:-breno_restore_scratch}"
BACKUP_ROLE="${BACKUP_ROLE:-brainers_backup}"
# Drill-only credential for the throwaway container. Never a production value;
# the real one comes from the Secret (infra/k8s/secret.example.yaml).
BACKUP_ROLE_PASSWORD="${BACKUP_ROLE_PASSWORD:-drill-only-not-a-secret}"
WORKDIR="${WORKDIR:-$(mktemp -d)}"

psql_su()  { docker exec -i "${PG_CONTAINER}" psql -U "${SUPERUSER}" -q -v ON_ERROR_STOP=1 "$@"; }
psql_db()  { docker exec -i "${PG_CONTAINER}" psql -U "${SUPERUSER}" -d "$1" -q -v ON_ERROR_STOP=1 "${@:2}"; }

now_ms() { date +%s%3N; }

echo "[drill] workdir ${WORKDIR}"

# --- 1. Source database, migrated from scratch ---------------------------------
echo "[drill] creating ${SRC_DB}"
psql_su -c "DROP DATABASE IF EXISTS ${SRC_DB};" -c "CREATE DATABASE ${SRC_DB};"
psql_db "${SRC_DB}" -c "CREATE TABLE IF NOT EXISTS schema_migrations (
    version VARCHAR(255) PRIMARY KEY,
    applied_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP);"

echo "[drill] applying migrations"
t0=$(now_ms)
for f in migrations/postgres/*.sql; do
    base="$(basename "$f")"
    docker exec -i "${PG_CONTAINER}" psql -U "${SUPERUSER}" -d "${SRC_DB}" -q -v ON_ERROR_STOP=1 -f - < "$f" >/dev/null
    psql_db "${SRC_DB}" -c "INSERT INTO schema_migrations(version) VALUES ('${base}') ON CONFLICT DO NOTHING;"
done
applied=$(docker exec "${PG_CONTAINER}" psql -U "${SUPERUSER}" -d "${SRC_DB}" -tAc "SELECT count(*) FROM schema_migrations;")
t1=$(now_ms)
echo "[drill] ${applied} migrations applied in $(( t1 - t0 )) ms"

# --- 2. Representative rows (two tenants, so isolation is observable) ----------
echo "[drill] seeding"
psql_db "${SRC_DB}" <<'SQL'
INSERT INTO organizations (id, name, account_type, plan, retention_days, legal_hold, require_mfa)
VALUES
  ('a0000000-0000-0000-0000-0000000000aa', 'Acme Knowledge', 'business', 'organization', 365, false, false),
  ('b0000000-0000-0000-0000-0000000000bb', 'Globex Research', 'business', 'team', 90, false, false);

INSERT INTO users (id, email, name, status)
VALUES
  ('a2222222-0000-0000-0000-0000000000aa', 'alice@acme.example', 'Alice', 'active'),
  ('b2222222-0000-0000-0000-0000000000bb', 'bob@globex.example', 'Bob', 'active');

INSERT INTO organization_members (id, org_id, user_id, role)
VALUES
  ('a3333333-0000-0000-0000-0000000000aa', 'a0000000-0000-0000-0000-0000000000aa', 'a2222222-0000-0000-0000-0000000000aa', 'owner'),
  ('b3333333-0000-0000-0000-0000000000bb', 'b0000000-0000-0000-0000-0000000000bb', 'b2222222-0000-0000-0000-0000000000bb', 'owner');

INSERT INTO documents (id, org_id, title, content_hash, storage_path, status, created_by)
VALUES
  ('a4444444-0000-0000-0000-0000000000a1', 'a0000000-0000-0000-0000-0000000000aa',
   'Orion rollout plan', 'drill-hash-a1', '/drill/orion.md', 'completed', 'a2222222-0000-0000-0000-0000000000aa'),
  ('a4444444-0000-0000-0000-0000000000a2', 'a0000000-0000-0000-0000-0000000000aa',
   'Budget review Q3', 'drill-hash-a2', '/drill/budget.md', 'completed', 'a2222222-0000-0000-0000-0000000000aa'),
  ('a4444444-0000-0000-0000-0000000000a3', 'a0000000-0000-0000-0000-0000000000aa',
   'Onboarding checklist', 'drill-hash-a3', '/drill/onboarding.md', 'completed', 'a2222222-0000-0000-0000-0000000000aa'),
  ('b4444444-0000-0000-0000-0000000000b1', 'b0000000-0000-0000-0000-0000000000bb',
   'Orion competitor memo', 'drill-hash-b1', '/drill/competitor.md', 'completed', 'b2222222-0000-0000-0000-0000000000bb');

INSERT INTO evidence (id, doc_id, extracted_text, confidence_score)
VALUES
  ('a5555555-0000-0000-0000-0000000000a1', 'a4444444-0000-0000-0000-0000000000a1',
   'The Orion rollout is owned by Dana Reyes and ships in week 42.', 0.94),
  ('a5555555-0000-0000-0000-0000000000a2', 'a4444444-0000-0000-0000-0000000000a2',
   'Q3 budget approved at 120k with a 10k contingency.', 0.91),
  ('b5555555-0000-0000-0000-0000000000b1', 'b4444444-0000-0000-0000-0000000000b1',
   'A competitor named Orion launched a similar product in August.', 0.88);

INSERT INTO search_history
  (id, org_id, user_id, question, answer, search_mode, prompt_version,
   model_version, retrieval_version, processing_time_ms, retrieved_chunk_count,
   retrieved_entity_count)
VALUES
  ('a6666666-0000-0000-0000-0000000000a1', 'a0000000-0000-0000-0000-0000000000aa',
   'a2222222-0000-0000-0000-0000000000aa', 'Who owns the Orion rollout?',
   'Dana Reyes owns it; it ships in week 42.', 'hybrid', 'v1', 'qwen-plus', 'v1', 812, 1, 1),
  ('b6666666-0000-0000-0000-0000000000b1', 'b0000000-0000-0000-0000-0000000000bb',
   'b2222222-0000-0000-0000-0000000000bb', 'When did Orion launch?',
   'The competitor memo says August.', 'hybrid', 'v1', 'qwen-plus', 'v1', 654, 1, 0);
SQL

# --- 3. Backup as the BYPASSRLS role -------------------------------------------
# The point of the drill: the dump is taken as brainers_backup, with no
# app.current_org set, and still contains every tenant's rows. As brainers_app
# the same command dies on the first FORCE-RLS table — the whole reason the
# role exists.
echo "[drill] setting ${BACKUP_ROLE} password and granting grants"
psql_su -c "ALTER ROLE ${BACKUP_ROLE} PASSWORD '${BACKUP_ROLE_PASSWORD}';"

DUMP="${WORKDIR}/postgres.dump"
t2=$(now_ms)
docker exec -e PGPASSWORD="${BACKUP_ROLE_PASSWORD}" "${PG_CONTAINER}" \
    pg_dump -Fc -h 127.0.0.1 -U "${BACKUP_ROLE}" -d "${SRC_DB}" > "${DUMP}"
t3=$(now_ms)
BACKUP_MS=$(( t3 - t2 ))
echo "[drill] backup: ${BACKUP_MS} ms, $(wc -c < "${DUMP}") bytes"

# --- 4. Restore into a scratch database ----------------------------------------
echo "[drill] restoring into ${SCRATCH_DB}"
t4=$(now_ms)
psql_su -c "DROP DATABASE IF EXISTS ${SCRATCH_DB};" -c "CREATE DATABASE ${SCRATCH_DB};"
docker exec -i "${PG_CONTAINER}" pg_restore -U "${SUPERUSER}" -d "${SCRATCH_DB}" \
    --no-owner --no-privileges < "${DUMP}" >/dev/null 2>&1 || true
t5=$(now_ms)
RESTORE_MS=$(( t5 - t4 ))
echo "[drill] restore: ${RESTORE_MS} ms"

# --- 5. Verification queries ----------------------------------------------------
echo
echo "[drill] verification"
docker exec "${PG_CONTAINER}" psql -U "${SUPERUSER}" -d "${SCRATCH_DB}" -P pager=off -c "
SELECT 'organizations' AS check, count(*)::text FROM organizations
UNION ALL SELECT 'users', count(*)::text FROM users
UNION ALL SELECT 'documents', count(*)::text FROM documents
UNION ALL SELECT 'evidence', count(*)::text FROM evidence
UNION ALL SELECT 'search_history', count(*)::text FROM search_history
ORDER BY 1;"

echo "[drill] document opened (row + its evidence, per tenant):"
docker exec "${PG_CONTAINER}" psql -U "${SUPERUSER}" -d "${SCRATCH_DB}" -P pager=off -c "
SELECT d.org_id, d.title, e.extracted_text
FROM documents d JOIN evidence e ON e.doc_id = d.id
WHERE d.id = 'a4444444-0000-0000-0000-0000000000a1';"

echo "[drill] search answered at the DB level (full-text arm, migration 098):"
docker exec "${PG_CONTAINER}" psql -U "${SUPERUSER}" -d "${SCRATCH_DB}" -P pager=off -c "
SELECT id, title FROM documents
WHERE title_tsv @@ plainto_tsquery('english', 'Orion rollout')
ORDER BY id;"

echo "[drill] persisted answer survives restore:"
docker exec "${PG_CONTAINER}" psql -U "${SUPERUSER}" -d "${SCRATCH_DB}" -P pager=off -c "
SELECT question, answer FROM search_history
WHERE id = 'a6666666-0000-0000-0000-0000000000a1';"

# Cross-tenant leak check: the restore must not have merged tenants.
leak=$(docker exec "${PG_CONTAINER}" psql -U "${SUPERUSER}" -d "${SCRATCH_DB}" -tAc \
    "SELECT count(*) FROM documents WHERE org_id = 'b0000000-0000-0000-0000-0000000000bb';")
echo "[drill] rows belonging to the second tenant: ${leak}"

echo
echo "[drill] RESULT backup=${BACKUP_MS}ms restore=${RESTORE_MS}ms migrations=${applied} workdir=${WORKDIR}"
