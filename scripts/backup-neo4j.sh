#!/usr/bin/env bash
# Neo4j knowledge-graph backup: APOC Cypher export -> encrypt -> object
# storage -> prune.
#
# APOC's streaming export rather than `neo4j-admin database dump`: the dump
# command is offline-only on Community edition, and the graph is the live
# store the API reads, so a backup that needs the database stopped is a backup
# that only happens during an outage. apoc.export.cypher.all runs online and
# writes a portable script that restores into any Neo4j with cypher-shell.
# This matches scripts/backup.sh, which already uses it for the dev drill.
#
# An empty export is treated as a failure, not a warning: a Cypher file that
# contains only header comments looks exactly like a successful backup, and
# the only time anyone would notice is during a restore.
#
# Required env: NEO4J_URI NEO4J_USER NEO4J_PASSWORD S3_BUCKET BACKUP_AGE_RECIPIENT
# Optional:     S3_ENDPOINT S3_REGION S3_ACCESS_KEY_ID S3_SECRET_ACCESS_KEY
#               BACKUP_PREFIX(neo4j) BACKUP_RETENTION_DAYS(35) BACKUP_WORKDIR(/backup)
#               NEO4J_DATABASE(neo4j)
set -euo pipefail

NEO4J_URI="${NEO4J_URI:?NEO4J_URI is required}"
NEO4J_USER="${NEO4J_USER:?NEO4J_USER is required}"
: "${NEO4J_PASSWORD:?NEO4J_PASSWORD is required}"
NEO4J_DATABASE="${NEO4J_DATABASE:-neo4j}"
S3_BUCKET="${S3_BUCKET:?S3_BUCKET is required}"
BACKUP_PREFIX="${BACKUP_PREFIX:-neo4j}"
BACKUP_RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-35}"
: "${BACKUP_AGE_RECIPIENT:?BACKUP_AGE_RECIPIENT is required}"
WORKDIR="${BACKUP_WORKDIR:-/backup}"

STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
CYPHER="${WORKDIR}/neo4j-${STAMP}.cypher"
ENC="${CYPHER}.age"

log() { echo "[neo4j-backup] $*"; }
die() { echo "[neo4j-backup] FATAL: $*" >&2; exit 1; }

mkdir -p "${WORKDIR}"

log "exporting ${NEO4J_DATABASE} from ${NEO4J_URI}"
cypher-shell -a "${NEO4J_URI}" -u "${NEO4J_USER}" -p "${NEO4J_PASSWORD}" \
    -d "${NEO4J_DATABASE}" --format plain \
    "CALL apoc.export.cypher.all(null, {stream:true, useOptimizations:{type:'UNWIND_BATCH', unwindBatchSize:500}})
     YIELD cypherStatements, nodes, relationships
     RETURN cypherStatements, nodes, relationships;" > "${CYPHER}" \
    || die "cypher-shell export failed (is apoc.export enabled? see NEO4J_PLUGINS)"

# The export streams through a result table, so a successful run always has
# more than the header. Guard against the silent-empty case explicitly.
if [ "$(wc -c < "${CYPHER}")" -lt 64 ] || ! grep -q "CREATE\|MERGE" "${CYPHER}"; then
    die "export produced no graph statements — refusing to ship an empty backup"
fi
log "export: $(wc -c < "${CYPHER}") bytes, $(grep -c 'CREATE\|MERGE' "${CYPHER}") statements"

age --encrypt --recipient "${BACKUP_AGE_RECIPIENT}" --output "${ENC}" "${CYPHER}" \
    || die "age encryption failed"
rm -f "${CYPHER}"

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

rclone copyto "${ENC}" "${REMOTE}/${STAMP}.cypher.age" || die "upload failed"
rclone delete --min-age "${BACKUP_RETENTION_DAYS}d" "${REMOTE}" || die "retention sweep failed"
log "complete: ${STAMP}"
