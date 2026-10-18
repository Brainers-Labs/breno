#!/usr/bin/env bash
# Daily backup for the one-host stack (docker-compose.prod.yml).
#
#   ./backup-daily.sh run       dump, check, encrypt, copy off-site, prune   (what cron runs)
#   ./backup-daily.sh verify    fetch the newest off-site backup, decrypt it with the private
#                               key, restore it into a scratch database and compare it with
#                               the manifest. This is the proof the backups are usable.
#
# What goes in one archive (breno-<UTC stamp>.tar.age):
#   postgres.dump    Breno's database (accounts, documents, vectors, the coin ledger)
#   nango.dump       Nango's database: every connected tool's encrypted credentials
#   neo4j.cypher     the knowledge graph (APOC export, taken online)
#   env.tar          .env and secrets/ (CREDENTIAL_ENCRYPTION_KEY and NANGO_ENCRYPTION_KEY
#                    cannot be recovered if lost, and without them the dumps are unreadable)
#   MANIFEST.txt     row counts and sizes, read back by `verify`
# Redis is not backed up: counters and caches are rebuilt from Postgres.
# Uploaded files live in R2/S3 (S3_ENDPOINT) and are not in this archive. R2 has no
# versioning, so a deleted upload is gone; replicate that bucket if you need it recoverable.
# The bundled MinIO, if you use it, is NOT covered here.
#
# The archive is encrypted to a PUBLIC age key, so this server can write backups but cannot
# read them. Keep the private key (age-keygen) off the server.
#
# Settings, all in .env (see .env.example):
#   BACKUP_AGE_RECIPIENT       public key: age1... or an SSH public key (quote it)  required
#   BACKUP_S3_BUCKET           bucket for backups (not the uploads bucket)  required
#   BACKUP_S3_ENDPOINT         e.g. https://<account>.r2.cloudflarestorage.com   (empty = AWS S3)
#   BACKUP_S3_ACCESS_KEY_ID / BACKUP_S3_SECRET_ACCESS_KEY / BACKUP_S3_REGION(auto)
#   BACKUP_PREFIX (breno)  BACKUP_RETENTION_DAYS (30)  BACKUP_LOCAL_DAYS (3)
#   BACKUP_HEALTHCHECK_URL     optional; pinged on success and on /fail (healthchecks.io style)
#   BACKUP_AGE_IDENTITY_FILE   private key path, `verify` only
# Testing knobs: ENV_FILE (default .env), COMPOSE_PROJECT (default breno).
set -Eeuo pipefail
cd "$(dirname "$0")"

ENV_FILE="${ENV_FILE:-.env}"
PROJECT="${COMPOSE_PROJECT:-breno}"
LOG() { echo "$(date -u +%FT%TZ) [backup] $*"; }
DIE() { echo "$(date -u +%FT%TZ) [backup] FATAL: $*" >&2; exit 1; }

[ -f "$ENV_FILE" ] || DIE "no $ENV_FILE; run from infra/deploy on the server"
# The environment file is KEY=VALUE lines; read it without executing it.
getenv() { # name -> value of the last uncommented assignment, quotes and trailing comment removed
  local v
  v=$(grep -E "^$1=" "$ENV_FILE" | tail -n1 | cut -d= -f2- | sed -E 's/[[:space:]]+#.*$//; s/^"//; s/"$//; s/^'"'"'//; s/'"'"'$//') || true
  printf '%s' "${v:-}"
}

DB_NAME=$(getenv DB_NAME)
POSTGRES_PASSWORD=$(getenv POSTGRES_PASSWORD)
NEO4J_PASSWORD=$(getenv NEO4J_PASSWORD)
NANGO_ENABLED=$(getenv NANGO_ENABLED)
NANGO_DB_PASSWORD=$(getenv NANGO_DB_PASSWORD)
RECIPIENT=$(getenv BACKUP_AGE_RECIPIENT)
B_BUCKET=$(getenv BACKUP_S3_BUCKET)
B_ENDPOINT=$(getenv BACKUP_S3_ENDPOINT)
B_KEY=$(getenv BACKUP_S3_ACCESS_KEY_ID)
B_SECRET=$(getenv BACKUP_S3_SECRET_ACCESS_KEY)
B_REGION=$(getenv BACKUP_S3_REGION)
PREFIX=$(getenv BACKUP_PREFIX); PREFIX="${PREFIX:-breno}"
KEEP_REMOTE=$(getenv BACKUP_RETENTION_DAYS); KEEP_REMOTE="${KEEP_REMOTE:-30}"
KEEP_LOCAL=$(getenv BACKUP_LOCAL_DAYS); KEEP_LOCAL="${KEEP_LOCAL:-3}"
PING=$(getenv BACKUP_HEALTHCHECK_URL)
DB_NAME="${DB_NAME:-breno}"

DC=(docker compose -p "$PROJECT" --env-file "$ENV_FILE" -f docker-compose.prod.yml)
[ "$NANGO_ENABLED" = true ] && DC+=(--profile nango)

ping_hc() { [ -n "$PING" ] && curl -fsS -m 10 --retry 2 -o /dev/null "$PING$1" || true; }

need() { command -v "$1" >/dev/null || DIE "$1 is not installed (sudo apt-get install -y $2)"; }

setup_remote() {
  need rclone rclone
  [ -n "$B_BUCKET" ] || DIE "BACKUP_S3_BUCKET is empty in $ENV_FILE"
  [ -n "$B_KEY" ] && [ -n "$B_SECRET" ] || DIE "BACKUP_S3_ACCESS_KEY_ID / BACKUP_S3_SECRET_ACCESS_KEY are empty in $ENV_FILE"
  export RCLONE_CONFIG_OFFSITE_TYPE=s3
  export RCLONE_CONFIG_OFFSITE_ACCESS_KEY_ID="$B_KEY"
  export RCLONE_CONFIG_OFFSITE_SECRET_ACCESS_KEY="$B_SECRET"
  export RCLONE_CONFIG_OFFSITE_REGION="${B_REGION:-auto}"
  if [ -n "$B_ENDPOINT" ]; then
    export RCLONE_CONFIG_OFFSITE_PROVIDER=Other
    export RCLONE_CONFIG_OFFSITE_ENDPOINT="$B_ENDPOINT"
    export RCLONE_CONFIG_OFFSITE_FORCE_PATH_STYLE=true
    # R2 rejects the bucket-creation probe rclone otherwise makes on first write
    export RCLONE_CONFIG_OFFSITE_NO_CHECK_BUCKET=true
  else
    export RCLONE_CONFIG_OFFSITE_PROVIDER=AWS
  fi
  REMOTE="offsite:${B_BUCKET}/${PREFIX}"
}

# ------------------------------------------------------------------------------
cmd_run() {
  need docker docker.io; need age age; need tar tar; need gzip gzip
  [ -n "$RECIPIENT" ] || DIE "BACKUP_AGE_RECIPIENT is empty in $ENV_FILE (create a key with: age-keygen)"
  # an age key (age1...) or an SSH public key (ssh-ed25519 ... / ssh-rsa ...), which age also accepts
  case "$RECIPIENT" in age1*|"ssh-ed25519 "*|"ssh-rsa "*) ;; *) DIE "BACKUP_AGE_RECIPIENT must be an age public key (age1...) or an SSH public key (ssh-ed25519 ...)";; esac
  [ -n "$POSTGRES_PASSWORD" ] || DIE "POSTGRES_PASSWORD is empty in $ENV_FILE"
  setup_remote

  # one run at a time (a slow upload must not overlap tomorrow's start)
  exec 9>"/tmp/${PROJECT}-backup.lock"
  if command -v flock >/dev/null; then flock -n 9 || DIE "another backup is still running"; fi

  local stamp archive size
  stamp=$(date -u +%Y%m%dT%H%M%SZ)
  mkdir -p backups; chmod 700 backups
  WORK="backups/work-$stamp"; mkdir -p "$WORK"
  trap 'rc=$?; rm -rf "$WORK"; if [ $rc -ne 0 ]; then ping_hc /fail; echo "$(date -u +%FT%TZ) [backup] FAILED (exit $rc)" >&2; fi' EXIT
  ping_hc /start

  LOG "Postgres ($DB_NAME)"
  "${DC[@]}" exec -T -e PGPASSWORD="$POSTGRES_PASSWORD" postgres \
    pg_dump -U postgres -d "$DB_NAME" -Fc > "$WORK/postgres.dump"
  # the dump must be readable: pg_restore --list parses its table of contents
  "${DC[@]}" exec -T postgres pg_restore --list < "$WORK/postgres.dump" > "$WORK/postgres.toc" \
    || DIE "postgres.dump is not a readable archive"
  grep -q ' TABLE ' "$WORK/postgres.toc" || DIE "postgres.dump has no tables in it"

  local docs users
  docs=$("${DC[@]}" exec -T -e PGPASSWORD="$POSTGRES_PASSWORD" postgres psql -U postgres -d "$DB_NAME" -tAc "SELECT count(*) FROM documents" 2>/dev/null | tr -d '[:space:]' || true)
  users=$("${DC[@]}" exec -T -e PGPASSWORD="$POSTGRES_PASSWORD" postgres psql -U postgres -d "$DB_NAME" -tAc "SELECT count(*) FROM users" 2>/dev/null | tr -d '[:space:]' || true)

  if [ "$NANGO_ENABLED" = true ]; then
    LOG "Nango database"
    "${DC[@]}" exec -T -e PGPASSWORD="$NANGO_DB_PASSWORD" nango-db \
      pg_dump -U nango -d nango -Fc > "$WORK/nango.dump"
    "${DC[@]}" exec -T nango-db pg_restore --list < "$WORK/nango.dump" > /dev/null \
      || DIE "nango.dump is not a readable archive"
  else
    LOG "Nango is off (NANGO_ENABLED is not true): skipping its database"
  fi

  LOG "Neo4j graph"
  "${DC[@]}" exec -T neo4j cypher-shell -a bolt+ssc://localhost:7687 -u neo4j -p "$NEO4J_PASSWORD" --format plain \
    "CALL apoc.export.cypher.all(null, {stream:true, useOptimizations:{type:'UNWIND_BATCH', unwindBatchSize:500}}) YIELD cypherStatements RETURN cypherStatements;" \
    > "$WORK/neo4j.cypher" || DIE "Neo4j export failed"
  # an export of an empty graph is legitimate on day one, but a missing file or a Cypher
  # error is not: require the header the exporter always writes
  grep -qiE "CREATE|MERGE|BEGIN|schema" "$WORK/neo4j.cypher" || DIE "Neo4j export has no Cypher in it"
  local nodes
  nodes=$(grep -ciE "^(UNWIND|CREATE \()" "$WORK/neo4j.cypher" || true)

  LOG "configuration (.env, secrets/)"
  tar -cf "$WORK/env.tar" "$ENV_FILE" $( [ -d secrets ] && echo secrets )

  {
    echo "stamp=$stamp"
    echo "host=$(hostname)"
    echo "documents=${docs:-unknown}"
    echo "users=${users:-unknown}"
    echo "neo4j_statements=${nodes:-0}"
    echo "postgres_dump_bytes=$(wc -c < "$WORK/postgres.dump" | tr -d ' ')"
    [ -f "$WORK/nango.dump" ] && echo "nango_dump_bytes=$(wc -c < "$WORK/nango.dump" | tr -d ' ')"
  } > "$WORK/MANIFEST.txt"
  rm -f "$WORK/postgres.toc"

  LOG "encrypting"
  archive="backups/breno-$stamp.tar.age"
  tar -cf - -C "$WORK" . | age --encrypt --recipient "$RECIPIENT" --output "$archive"
  size=$(wc -c < "$archive" | tr -d ' ')
  [ "$size" -gt 1024 ] || DIE "the encrypted archive is only $size bytes"

  LOG "copying off-site ($size bytes)"
  rclone copyto "$archive" "$REMOTE/breno-$stamp.tar.age" \
    || DIE "upload failed"
  remote_size=$(rclone lsf --format s "$REMOTE/breno-$stamp.tar.age" | tr -d '[:space:]')
  [ "$remote_size" = "$size" ] || DIE "uploaded size ($remote_size) differs from local ($size)"

  LOG "pruning (off-site older than ${KEEP_REMOTE} days, local older than ${KEEP_LOCAL} days)"
  rclone delete --min-age "${KEEP_REMOTE}d" "$REMOTE" --include 'breno-*.tar.age' || LOG "WARN: off-site pruning failed"
  find backups -maxdepth 1 -name 'breno-*.tar.age' -mtime +"$KEEP_LOCAL" -delete

  LOG "done: breno-$stamp.tar.age (documents=${docs:-?}, users=${users:-?})"
  trap - EXIT; rm -rf "$WORK"
  ping_hc ""
}

# ------------------------------------------------------------------------------
cmd_verify() {
  need age age; setup_remote
  local ident
  ident=$(getenv BACKUP_AGE_IDENTITY_FILE); ident="${BACKUP_AGE_IDENTITY_FILE:-$ident}"
  [ -n "$ident" ] && [ -f "$ident" ] || DIE "set BACKUP_AGE_IDENTITY_FILE to the private key file (the age-keygen output) to verify; it should not live on this server permanently"

  local latest
  latest=$(rclone lsf --files-only "$REMOTE" --include 'breno-*.tar.age' | sort | tail -n1)
  [ -n "$latest" ] || DIE "no backups found in $REMOTE"
  LOG "newest off-site backup: $latest"

  local maxh mod age_h
  maxh="${BACKUP_MAX_AGE_HOURS:-30}"
  mod=$(rclone lsf --format t "$REMOTE/$latest" | head -n1)
  age_h=$(( ( $(date -u +%s) - $(date -u -d "$mod" +%s 2>/dev/null || echo 0) ) / 3600 ))
  [ "$age_h" -le "$maxh" ] || DIE "the newest backup was written $mod (${age_h} hours ago, limit ${maxh}): backups have stopped"

  mkdir -p backups; TMPV=$(mktemp -d backups/verify.XXXXXX); trap 'rm -rf "$TMPV"' EXIT
  rclone copyto "$REMOTE/$latest" "$TMPV/b.tar.age"
  age --decrypt --identity "$ident" "$TMPV/b.tar.age" | tar -x -C "$TMPV" || DIE "could not decrypt or unpack the backup"
  for f in postgres.dump neo4j.cypher env.tar MANIFEST.txt; do [ -s "$TMPV/$f" ] || DIE "$f is missing from the backup"; done
  LOG "manifest: $(tr '\n' ' ' < "$TMPV/MANIFEST.txt")"

  local scratch=breno_restore_check
  LOG "restoring into scratch database $scratch (the live database is not touched)"
  "${DC[@]}" exec -T -e PGPASSWORD="$POSTGRES_PASSWORD" postgres psql -U postgres -d postgres -qc "DROP DATABASE IF EXISTS $scratch" -c "CREATE DATABASE $scratch"
  # roles missing in the scratch copy only produce warnings about ownership; data is what matters
  "${DC[@]}" exec -T -e PGPASSWORD="$POSTGRES_PASSWORD" postgres \
    pg_restore -U postgres -d "$scratch" --no-owner --no-privileges --exit-on-error < "$TMPV/postgres.dump" \
    || { "${DC[@]}" exec -T -e PGPASSWORD="$POSTGRES_PASSWORD" postgres psql -U postgres -d postgres -qc "DROP DATABASE IF EXISTS $scratch"; DIE "pg_restore failed"; }

  local want got ok=0
  want=$(grep '^documents=' "$TMPV/MANIFEST.txt" | cut -d= -f2)
  got=$("${DC[@]}" exec -T -e PGPASSWORD="$POSTGRES_PASSWORD" postgres psql -U postgres -d "$scratch" -tAc "SELECT count(*) FROM documents" | tr -d '[:space:]')
  if [ "$want" = "unknown" ] || [ "$want" = "$got" ]; then LOG "documents: manifest=$want restored=$got OK"; else LOG "documents: manifest=$want restored=$got MISMATCH"; ok=1; fi
  "${DC[@]}" exec -T -e PGPASSWORD="$POSTGRES_PASSWORD" postgres psql -U postgres -d postgres -qc "DROP DATABASE $scratch"
  grep -q "CREATE\|MERGE" "$TMPV/neo4j.cypher" && LOG "neo4j.cypher has graph statements" || LOG "WARN: neo4j.cypher is empty (fine only if the graph is empty)"
  [ "$ok" = 0 ] || DIE "restore check FAILED"
  LOG "restore check passed for $latest"
}

case "${1:-}" in
  run) cmd_run ;;
  verify) cmd_verify ;;
  *) sed -n '2,5p' "$0"; exit 1 ;;
esac
