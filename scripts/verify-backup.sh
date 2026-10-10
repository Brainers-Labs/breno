#!/usr/bin/env bash
# Scheduled backup verification: prove the newest backup restores and is not
# empty, and fail loudly the moment it does not.
#
# A backup that has never been restored is a hope. Neither failure this job
# exists to catch announces itself on its own:
#
#   1. The backup stopped running (a broken secret, a suspended CronJob, a
#      rotated bucket credential). Caught by the age check — the newest object
#      must be younger than BACKUP_MAX_AGE_HOURS.
#   2. The backup runs but the archive is incomplete — a dump killed partway,
#      a truncated upload, or the wrong database entirely. pg_dump does fail
#      loudly on a FORCE-RLS table without BYPASSRLS, but a *partial* archive
#      is a perfectly readable file, so only restoring it and comparing the
#      counts against the manifest the backup job wrote can tell.
#
# It needs the age *identity* (private key) to decrypt, so it runs with the
# restore secret, not the backup secret. Treat its RBAC as restore-grade.
#
# Two credentials, deliberately: the admin role (CREATEDB) creates the scratch
# database and runs pg_restore, but its count queries would return zero on
# every FORCE-RLS table, because a restored table is still under the tenant
# policy and nothing has set app.current_org. The assertions therefore read
# through the backup role, which has BYPASSRLS (migration 099).
#
# Required env: DB_HOST DB_ADMIN_USER DB_ADMIN_PASSWORD
#               DB_BACKUP_USER DB_BACKUP_PASSWORD S3_BUCKET
#               BACKUP_AGE_IDENTITY (path to the age identity file)
# Optional:     DB_PORT(5432) S3_ENDPOINT S3_REGION S3_ACCESS_KEY_ID
#               S3_SECRET_ACCESS_KEY BACKUP_PREFIX(postgres)
#               SCRATCH_DB(breno_restore_verify) BACKUP_MAX_AGE_HOURS(3)
#               BACKUP_WORKDIR(/tmp/backup-verify)
#               BACKUP_COUNT_TABLES — must match what the backup job recorded;
#               the same name is used on both sides so they cannot drift.
set -euo pipefail

DB_HOST="${DB_HOST:?DB_HOST is required}"
DB_PORT="${DB_PORT:-5432}"
DB_ADMIN_USER="${DB_ADMIN_USER:?DB_ADMIN_USER is required}"
: "${DB_ADMIN_PASSWORD:?DB_ADMIN_PASSWORD is required}"
DB_BACKUP_USER="${DB_BACKUP_USER:-brainers_backup}"
: "${DB_BACKUP_PASSWORD:?DB_BACKUP_PASSWORD is required}"
S3_BUCKET="${S3_BUCKET:?S3_BUCKET is required}"
BACKUP_PREFIX="${BACKUP_PREFIX:-postgres}"
: "${BACKUP_AGE_IDENTITY:?BACKUP_AGE_IDENTITY is required}"
SCRATCH_DB="${SCRATCH_DB:-breno_restore_verify}"
MAX_AGE_HOURS="${BACKUP_MAX_AGE_HOURS:-3}"
WORKDIR="${BACKUP_WORKDIR:-/tmp/backup-verify}"

log() { echo "[verify] $*"; }
die() { echo "[verify] FAIL: $*" >&2; exit 1; }

mkdir -p "${WORKDIR}"
PSQL=(psql -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_ADMIN_USER}" -v ON_ERROR_STOP=1)

# Counts go through the bypassing role; everything else through the admin.
sql_backup() {
    PGPASSWORD="${DB_BACKUP_PASSWORD}" psql -h "${DB_HOST}" -p "${DB_PORT}" \
        -U "${DB_BACKUP_USER}" -d "$1" -tAc "$2"
}

export RCLONE_CONFIG_BACKUP_TYPE=s3
export RCLONE_CONFIG_BACKUP_ACCESS_KEY_ID="${S3_ACCESS_KEY_ID:-}"
export RCLONE_CONFIG_BACKUP_SECRET_ACCESS_KEY="${S3_SECRET_ACCESS_KEY:-}"
export RCLONE_CONFIG_BACKUP_REGION="${S3_REGION:-auto}"
if [ -n "${S3_ENDPOINT:-}" ]; then
    export RCLONE_CONFIG_BACKUP_PROVIDER=Other
    export RCLONE_CONFIG_BACKUP_ENDPOINT="${S3_ENDPOINT}"
    export RCLONE_CONFIG_BACKUP_FORCE_PATH_STYLE=true
else
    export RCLONE_CONFIG_BACKUP_PROVIDER=AWS
fi
REMOTE="backup:${S3_BUCKET}/${BACKUP_PREFIX}"

# --- 1. Newest backup, and is it recent? -----------------------------------
# A missing prefix is not an infrastructure error, it is the loudest possible
# symptom of the failure this job exists to catch, so list tolerantly and let
# the emptiness check below speak.
listing="$(rclone lsf --files-only "${REMOTE}" 2>/dev/null || true)"
NEWEST="$(printf '%s\n' "${listing}" | grep '\.dump\.age$' | sort | tail -1 || true)"
[ -n "${NEWEST}" ] || die "no .dump.age objects in ${REMOTE} — no backup has ever been shipped"
STAMP="${NEWEST%.dump.age}"
log "newest backup: ${STAMP}"

# The stamp is the object name; comparing it to now is what catches a backup
# job that stopped running without anybody noticing.
stamp_epoch="$(date -u -d "$(echo "${STAMP}" | sed -E 's/([0-9]{4})([0-9]{2})([0-9]{2})T([0-9]{2})([0-9]{2})([0-9]{2})Z/\1-\2-\3 \4:\5:\6/')" +%s 2>/dev/null || echo 0)"
# Fail closed on an unparseable stamp: "no backup is recent" and "I cannot tell
# how recent it is" are the same risk, and the second one must not pass.
[ "${stamp_epoch}" -gt 0 ] \
    || die "cannot read a timestamp out of ${STAMP}; refusing to skip the freshness check"
age_h=$(( ( $(date -u +%s) - stamp_epoch ) / 3600 ))
log "backup age: ${age_h}h (limit ${MAX_AGE_HOURS}h)"
[ "${age_h}" -le "${MAX_AGE_HOURS}" ] \
    || die "newest backup is ${age_h}h old (> ${MAX_AGE_HOURS}h) — the backup job is not running"

# --- 2. Fetch and decrypt ---------------------------------------------------
ENC="${WORKDIR}/${STAMP}.dump.age"
DUMP="${WORKDIR}/${STAMP}.dump"
MANIFEST="${WORKDIR}/${STAMP}.manifest.json"
rclone copyto "${REMOTE}/${NEWEST}" "${ENC}" || die "could not download ${NEWEST}"
rclone copyto "${REMOTE}/${STAMP}.manifest.json" "${MANIFEST}" \
    || die "no manifest beside ${NEWEST}; a dump with no recorded counts cannot be verified"
age --decrypt --identity "${BACKUP_AGE_IDENTITY}" --output "${DUMP}" "${ENC}" \
    || die "decryption failed — wrong identity, or the archive is corrupt"

expected="$(sha256sum "${DUMP}" | cut -d' ' -f1)"
recorded="$(sed -n 's/.*"dump_sha256": *"\([0-9a-f]*\)".*/\1/p' "${MANIFEST}")"
[ -n "${recorded}" ] || die "manifest has no dump_sha256"
[ "${expected}" = "${recorded}" ] || die "decrypted dump sha256 ${expected} != manifest ${recorded}"

# --- 3. Restore into a scratch database -------------------------------------
# A dropped-and-recreated scratch database on the server the job is pointed
# at; in production point DB_HOST at a scratch instance if you do not want a
# restore competing with the live server for IO.
log "restoring into ${SCRATCH_DB}"
PGPASSWORD="${DB_ADMIN_PASSWORD}" "${PSQL[@]}" -d postgres -q \
    -c "DROP DATABASE IF EXISTS ${SCRATCH_DB};" -c "CREATE DATABASE ${SCRATCH_DB};" \
    || die "could not create the scratch database (needs CREATEDB)"
PGPASSWORD="${DB_ADMIN_PASSWORD}" pg_restore -h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_ADMIN_USER}" -d "${SCRATCH_DB}" \
    --no-owner --no-privileges "${DUMP}" >/dev/null 2>&1 || true
# pg_restore's warnings (missing roles, absent extensions) are not failures;
# the assertions below are. What is a failure is an archive with nothing in it,
# which pg_restore also reports as a warning — hence the counts.

# --- 4. Assert ---------------------------------------------------------------
fail=0
COUNT_TABLES="${BACKUP_COUNT_TABLES:-organizations users documents evidence search_history}"
for table in ${COUNT_TABLES}; do
    want="$(sed -n "s/.*\"${table}\": *\([0-9]*\).*/\1/p" "${MANIFEST}")"
    [ -n "${want}" ] || { log "manifest has no count for ${table}"; fail=1; continue; }
    got="$(sql_backup "${SCRATCH_DB}" "SELECT count(*) FROM ${table};" 2>/dev/null || echo missing)"
    if [ "${got}" != "${want}" ]; then
        log "MISMATCH ${table}: restored ${got}, manifest ${want}"
        fail=1
    else
        log "ok ${table}=${got}"
    fi
done

# Matching counts are not enough on their own. If the counts are all zero they
# match a manifest that the same broken job wrote, so the restore would pass
# while holding nothing: assert the backup is non-empty independently of the
# comparison above.
total=0
for table in ${COUNT_TABLES}; do
    n="$(sql_backup "${SCRATCH_DB}" "SELECT count(*) FROM ${table};" 2>/dev/null || echo 0)"
    case "${n}" in ''|*[!0-9]*) n=0 ;; esac
    total=$(( total + n ))
done
[ "${total}" -gt 0 ] || { log "FAIL: every counted table restored empty — the archive is readable but carries no data"; fail=1; }

# A document opened: the row and its extracted content are both present, which
# counts alone would not prove (a dump can carry document rows and lose the
# evidence join). Only meaningful for the Breno database, which is the one with
# those tables.
if printf '%s' " ${COUNT_TABLES} " | grep -q " documents "; then
    join_n="$(sql_backup "${SCRATCH_DB}" "SELECT count(*) FROM documents d JOIN evidence e ON e.doc_id = d.id WHERE e.extracted_text <> '';" 2>/dev/null || echo 0)"
    [ "${join_n}" -gt 0 ] || { log "FAIL: no document has readable evidence text after restore"; fail=1; }
fi

PGPASSWORD="${DB_ADMIN_PASSWORD}" "${PSQL[@]}" -d postgres -q -c "DROP DATABASE IF EXISTS ${SCRATCH_DB};" >/dev/null 2>&1 || true

if [ "${fail}" -ne 0 ]; then
    die "verification of ${STAMP} failed"
fi
log "PASS: ${STAMP} restores, counts match the manifest, and its content reads back"
