#!/usr/bin/env bash
# Hourly Postgres backup: dump -> manifest -> encrypt -> object storage -> prune.
#
# Runs as brainers_backup, never as brainers_app and never as a superuser.
# brainers_app is the role the tenant policies in migration 023 are written
# against, so a dump taken as it dies on the first FORCE-RLS table with
# "query would be affected by row-level security policy for table ..." —
# which is why the original cronjob-backup.yaml never produced a backup.
# brainers_backup carries BYPASSRLS (migration 099) precisely so the dump is
# every tenant's rows.
#
# The archive is encrypted with age before it leaves the cluster, and the
# recipient is a *public* key: a pod that can create backups still cannot read
# them. Decryption needs the identity, which lives only in the restore/verify
# secret (infra/k8s/secret.example.yaml). Encryption here is not a substitute
# for the bucket's own SSE — it is the part that survives a bucket-level
# access mistake.
#
# Idempotent and safe to run on a schedule. Every step fails the script (and
# so the CronJob) rather than continuing with a partial backup.
#
# Required env: DB_HOST DB_NAME DB_BACKUP_PASSWORD S3_BUCKET
#               BACKUP_AGE_RECIPIENT
# Optional:     DB_PORT(5432) DB_BACKUP_USER(brainers_backup)
#               S3_ENDPOINT S3_REGION S3_ACCESS_KEY_ID S3_SECRET_ACCESS_KEY
#               BACKUP_PREFIX(postgres) BACKUP_RETENTION_DAYS(35)
#               BACKUP_WORKDIR(/backup)
#               BACKUP_COUNT_TABLES(organizations users documents evidence
#                                   search_history) — the tables whose row
#               counts are recorded in the manifest for the verification job to
#               assert against. Tables that do not exist are skipped, so the
#               same script covers Nango's database (cronjob-nango-backup.yaml)
#               without carrying Breno's table names into it.
set -euo pipefail

DB_HOST="${DB_HOST:?DB_HOST is required}"
DB_PORT="${DB_PORT:-5432}"
DB_NAME="${DB_NAME:?DB_NAME is required}"
DB_BACKUP_USER="${DB_BACKUP_USER:-brainers_backup}"
: "${DB_BACKUP_PASSWORD:?DB_BACKUP_PASSWORD is required}"
S3_BUCKET="${S3_BUCKET:?S3_BUCKET is required}"
BACKUP_PREFIX="${BACKUP_PREFIX:-postgres}"
BACKUP_RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-35}"
: "${BACKUP_AGE_RECIPIENT:?BACKUP_AGE_RECIPIENT is required}"
WORKDIR="${BACKUP_WORKDIR:-/backup}"

STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
DUMP="${WORKDIR}/postgres-${STAMP}.dump"
ENC="${DUMP}.age"
MANIFEST="${WORKDIR}/postgres-${STAMP}.manifest.json"

log() { echo "[backup] $*"; }
die() { echo "[backup] FATAL: $*" >&2; exit 1; }

mkdir -p "${WORKDIR}"
export PGPASSWORD="${DB_BACKUP_PASSWORD}"
CONN=(-h "${DB_HOST}" -p "${DB_PORT}" -U "${DB_BACKUP_USER}" -d "${DB_NAME}")
PG_ARGS=("${CONN[@]}" -v ON_ERROR_STOP=1) # psql only; pg_dump rejects -v

# --- 1. Dump ---------------------------------------------------------------
# -Fc (custom format) so a restore can be parallel, selective, and listed
# without being fully applied — which is what the verification job checks.
# -f rather than a shell redirect: pg_dump picks its compression differently
# when it is handed an output file than when it writes to a redirected stdout
# (same archive contents, roughly double the bytes), and it can report a write
# error to a file it opened itself. The explicit form keeps the size stable.
log "dumping ${DB_NAME} from ${DB_HOST}:${DB_PORT} as ${DB_BACKUP_USER}"
pg_dump -Fc "${CONN[@]}" -f "${DUMP}" || die "pg_dump failed"

# A dump that cannot even list its table of contents is corrupt; catch that
# here, while the run is still cheap to fail, rather than in the verify job a
# day later.
pg_restore -l "${DUMP}" > /dev/null 2>&1 || die "pg_dump produced an unreadable archive"

SIZE=$(wc -c < "${DUMP}")
[ "${SIZE}" -gt 0 ] || die "pg_dump produced an empty archive"
log "dump: ${SIZE} bytes"

# --- 2. Manifest -----------------------------------------------------------
# Row counts are the assertion the verification job restores against. They are
# read as the backup role for the same reason the dump is: as brainers_app they
# would all be zero.
COUNT_TABLES="${BACKUP_COUNT_TABLES:-organizations users documents evidence search_history}"
# The list is interpolated into the SQL below (psql does not substitute :vars
# in a -c command), so refuse anything that is not a bare identifier rather
# than trusting that whoever sets the environment variable meant well.
for t in ${COUNT_TABLES}; do
    case "${t}" in
        *[!A-Za-z0-9_]*|"") die "BACKUP_COUNT_TABLES contains a non-identifier: ${t}" ;;
    esac
done
# to_regclass filtering is what lets one script serve both Breno's database and
# Nango's: a table that is not there is skipped, and the manifest records
# exactly which ones were counted.
counts="$(psql "${PG_ARGS[@]}" -tAc "
    SELECT t || '=' || (xpath('/row/c/text()',
               query_to_xml(format('SELECT count(*) AS c FROM %I', t), false, true, '')))[1]::text
    FROM unnest(string_to_array('${COUNT_TABLES}', ' ')) AS t
    WHERE to_regclass(t) IS NOT NULL
    ORDER BY 1;")" || die "count query failed"
[ -n "${counts}" ] || die "no counted table exists in ${DB_NAME}; set BACKUP_COUNT_TABLES to tables this database actually has"

schema_version="$(psql "${PG_ARGS[@]}" -tAc \
    "SELECT COALESCE(max(version),'unknown') FROM schema_migrations;" 2>/dev/null || echo unknown)"

sha="$(sha256sum "${DUMP}" | cut -d' ' -f1)"
json_rows=""
while IFS='=' read -r k v; do
    [ -n "${k}" ] || continue
    json_rows="${json_rows}\"${k}\":${v},"
done <<< "${counts}"
json_rows="${json_rows%,}"

{
    printf '{\n'
    printf '  "stamp": "%s",\n' "${STAMP}"
    printf '  "database": "%s",\n' "${DB_NAME}"
    printf '  "backup_user": "%s",\n' "${DB_BACKUP_USER}"
    printf '  "schema_version": "%s",\n' "${schema_version}"
    printf '  "dump_sha256": "%s",\n' "${sha}"
    printf '  "dump_bytes": %s,\n' "${SIZE}"
    printf '  "row_counts": {%s}\n' "${json_rows}"
    printf '}\n'
} > "${MANIFEST}"
log "manifest: $(tr -d '\n' < "${MANIFEST}")"

# --- 3. Encrypt ------------------------------------------------------------
age --encrypt --recipient "${BACKUP_AGE_RECIPIENT}" --output "${ENC}" "${DUMP}" \
    || die "age encryption failed"
rm -f "${DUMP}" # the plaintext never leaves the pod
log "encrypted: $(wc -c < "${ENC}") bytes"

# --- 4. Ship to object storage --------------------------------------------
# rclone instead of mc: MinIO archived its OSS client and server in 2025 (the
# download endpoints return 410 Gone), so a manifest that depends on mc is a
# manifest that cannot be rebuilt. rclone talks to any S3-compatible endpoint
# and is still maintained.
set_rclone_remote() {
    export RCLONE_CONFIG_BACKUP_TYPE=s3
    export RCLONE_CONFIG_BACKUP_ACCESS_KEY_ID="${S3_ACCESS_KEY_ID:-}"
    export RCLONE_CONFIG_BACKUP_SECRET_ACCESS_KEY="${S3_SECRET_ACCESS_KEY:-}"
    export RCLONE_CONFIG_BACKUP_REGION="${S3_REGION:-auto}"
    if [ -n "${S3_ENDPOINT:-}" ]; then
        # R2, MinIO and the s3mock used in CI all want path-style addressing;
        # virtual-host style needs wildcard DNS the endpoint usually lacks.
        export RCLONE_CONFIG_BACKUP_PROVIDER=Other
        export RCLONE_CONFIG_BACKUP_ENDPOINT="${S3_ENDPOINT}"
        export RCLONE_CONFIG_BACKUP_FORCE_PATH_STYLE=true
    else
        export RCLONE_CONFIG_BACKUP_PROVIDER=AWS
    fi
}
set_rclone_remote

REMOTE="backup:${S3_BUCKET}/${BACKUP_PREFIX}"
rclone copyto "${ENC}"      "${REMOTE}/${STAMP}.dump.age"      || die "upload of the dump failed"
rclone copyto "${MANIFEST}" "${REMOTE}/${STAMP}.manifest.json" || die "upload of the manifest failed"
log "shipped to ${REMOTE}/${STAMP}.dump.age"

# --- 5. Retention ----------------------------------------------------------
# Object-count pruning, not a bucket lifecycle rule, because the rule is part
# of the bucket's configuration and silently disappears when a bucket is
# recreated by hand. The lifecycle rule (and versioning) is still recommended
# as the backstop — see docs/runbooks/restore.md.
rclone delete --min-age "${BACKUP_RETENTION_DAYS}d" "${REMOTE}" \
    || die "retention sweep failed"
log "pruned objects older than ${BACKUP_RETENTION_DAYS}d"

log "complete: ${STAMP}"
