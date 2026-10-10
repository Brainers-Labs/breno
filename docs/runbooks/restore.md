# Restore Runbook

How to get Breno's state back from a backup, and how to tell whether the backup
you are holding is any good.

Scope, stated before anything else: the Postgres backup and restore path in this
runbook has been **executed end to end** (see [Drill record](#drill-record)) —
dump as the backup role, age encryption, upload to an S3-compatible bucket,
download, decrypt, restore into a scratch database, verify. The Nango restore,
the Neo4j restore and the object-storage replication are **written but not
executed**: they need a Nango instance, a Neo4j server and a real bucket
respectively, none of which exist in this repository's test environment. They
are marked as such below. Do not treat an unexecuted section as tested.

## What is backed up

| Store | Mechanism | Destination | Cadence | RPO |
|-------|-----------|-------------|---------|-----|
| Postgres `company_brain` | `pg_dump -Fc` as `brainers_backup`, age-encrypted, `scripts/backup-postgres.sh` | `s3://<backups-bucket>/postgres/<stamp>.dump.age` + `.manifest.json` | hourly, :00 | ≤ 1 h |
| Nango Postgres | same script, pointed at Nango's database, `infra/k8s/cronjob-nango-backup.yaml` | `…/nango/<stamp>.dump.age` | hourly, :30 | ≤ 1 h |
| Neo4j graph | `apoc.export.cypher.all`, age-encrypted, `scripts/backup-neo4j.sh` | `…/neo4j/<stamp>.cypher.age` | hourly, :15 | ≤ 1 h |
| Object storage (uploaded documents) | provider bucket **versioning** + replication | the documents bucket itself | continuous | provider-defined |
| Redis | **not backed up** | — | — | n/a — rate-limit counters, permission cache and idempotency keys are all derived and rebuild from Postgres |
| The backups themselves | provider versioning / object-lock on the backups bucket | `s3://<backups-bucket>` | continuous | — |

A backup is only a backup if something checks it: `infra/k8s/cronjob-backup-verify.yaml`
runs daily at 05:00, pulls the newest archive, restores it into a scratch
database and compares the row counts against the manifest. It exits non-zero
(and so fails the Job) when the newest archive is older than
`BACKUP_MAX_AGE_HOURS`, is missing, will not decrypt, or restores to counts that
do not match. See [When a backup is bad](#when-a-backup-is-bad).

## The backup role, and why it is the only one with BYPASSRLS

Migration `099_backup_role.sql` creates `brainers_backup` (`LOGIN BYPASSRLS`)
and grants it `pg_read_all_data`.

Every tenant table is under `FORCE ROW LEVEL SECURITY` (migration 023 and
076-077). `pg_dump` sets `row_security = off` so that it dumps *all* rows; without
`BYPASSRLS` the policy refuses that and the dump dies with:

```
pg_dump: error: query failed: ERROR:  query would be affected by row-level
security policy for table "actions"
```

The original `cronjob-backup.yaml` dumped as `brainers_app`, so it hit exactly
this and never produced a backup. `brainers_app` must **never** be given
`BYPASSRLS` — the API refuses to boot in production when its own role has it
(`apps/api/internal/config/production_safety.go`), because it would silently
disable every tenant policy.

When the migrator cannot create the role (it needs `BYPASSRLS` or superuser),
migration 099 is a no-op with a `NOTICE`. Create it by hand as a superuser:

```sql
CREATE ROLE brainers_backup LOGIN BYPASSRLS;
GRANT pg_read_all_data TO brainers_backup;
GRANT CONNECT ON DATABASE company_brain TO brainers_backup;
GRANT USAGE ON SCHEMA public TO brainers_backup;
```

Then set its password from the Secret (`brainers-backup-secrets`,
`DB_BACKUP_PASSWORD`) and record the same value there:

```sql
ALTER ROLE brainers_backup PASSWORD '<DB_BACKUP_PASSWORD from the secret>';
```

Revoking it: `DROP ROLE brainers_backup;` after the CronJobs stop referencing it.

## Restoring Postgres

You need two things that are not in the cluster: the backups bucket credential
and the **age identity** (private key). The identity is in the
`brainers-backup-restore-keys` Secret and, crucially, in an offline copy — a
passphrase-protected file held outside the cluster. A restore after a cluster
loss needs it, and a key that only ever existed inside the cluster it was
backing up is not a backup.

### 1. Fetch and decrypt

```bash
# One-time per shell: the same remote settings the jobs use.
export RCLONE_CONFIG_BACKUP_TYPE=s3
export RCLONE_CONFIG_BACKUP_PROVIDER=Other            # omit for real AWS S3
export RCLONE_CONFIG_BACKUP_ENDPOINT="$S3_ENDPOINT"
export RCLONE_CONFIG_BACKUP_FORCE_PATH_STYLE=true
export RCLONE_CONFIG_BACKUP_ACCESS_KEY_ID="$S3_ACCESS_KEY_ID"
export RCLONE_CONFIG_BACKUP_SECRET_ACCESS_KEY="$S3_SECRET_ACCESS_KEY"
export RCLONE_CONFIG_BACKUP_REGION="${S3_REGION:-auto}"

# Newest first. The manifest next to each dump records the row counts the
# restore will be checked against.
rclone lsf "backup:${S3_BUCKET}/postgres" | grep '\.dump\.age$' | sort | tail -1

STAMP=20261009T132013Z
rclone copyto "backup:${S3_BUCKET}/postgres/${STAMP}.dump.age" ./restore.dump.age
rclone copyto "backup:${S3_BUCKET}/postgres/${STAMP}.manifest.json" ./restore.manifest.json
cat restore.manifest.json

age --decrypt --identity ./brainers-backup-identity.txt -o restore.dump restore.dump.age
pg_restore -l restore.dump | head    # an archive that lists is not truncated
```

### 2a. Restore into a migrated schema (the usual case)

Restores data into a database whose schema is already at the current version.
Roles, grants and migrations stay exactly as the deploy set them up, which is
what you want when the loss is data and not the cluster.

```bash
psql "$ADMIN_DSN" -c "CREATE DATABASE company_brain_restore;"
# Bring the empty database to the current schema first, so the data lands in
# the shape the API expects. In production that is the migrator Job:
kubectl -n brainers-prod create job --from=cronjob/... # or: apps/api/cmd/migrate
pg_restore --data-only --no-owner --no-privileges -d "$TARGET_DSN" restore.dump
```

### 2b. Cold cluster (full restore)

For a region loss, where the roles and the schema are gone too.

```bash
psql "$ADMIN_DSN" -c "CREATE DATABASE company_brain;"
# 1. Recreate the roles and the schema by applying migrations to the empty
#    database as the migrate role (they create brainers_app and
#    brainers_backup). Migrations newer than the backup will also run; the
#    restore below then backfills the data.
# 2. Load the data. --no-owner because the dump records owners that may not
#    exist yet on a fresh cluster.
pg_restore --no-owner --no-privileges -d "$TARGET_DSN" restore.dump
# 3. Re-grant the application role what it needs (023 does this for tables that
#    existed then; re-run the migration's GRANT block for the restored ones):
psql "$TARGET_DSN" -c "GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO brainers_app;
                       GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO brainers_app;"
```

Point the API at the restored database and let it start; it verifies the schema
version at boot and refuses to serve traffic if the database is behind
(`ErrSchemaBehind`).

### 3. Verify

Row counts must match the manifest. Read them as `brainers_backup`: a restored
table is still under `FORCE ROW LEVEL SECURITY`, so the same counts read as
`brainers_app` (or any role without `BYPASSRLS`) come back as zero and look like
a failed restore.

```bash
psql -U brainers_backup -d "$TARGET_DSN" -c "
  SELECT 'organizations' AS check, count(*) FROM organizations
  UNION ALL SELECT 'users', count(*) FROM users
  UNION ALL SELECT 'documents', count(*) FROM documents
  UNION ALL SELECT 'evidence', count(*) FROM evidence
  UNION ALL SELECT 'search_history', count(*) FROM search_history;"
```

Then the two checks that a count cannot make — a row being present is not the
same as its content being readable:

```bash
# A document opened: the row and its extracted text both came back.
psql -U brainers_backup -d "$TARGET_DSN" -c "
  SELECT d.org_id, d.title, e.extracted_text
  FROM documents d JOIN evidence e ON e.doc_id = d.id
  WHERE e.extracted_text <> ''
  ORDER BY d.created_at DESC LIMIT 5;"

# A search answered, through the retrieval path the app actually uses
# (migration 098's full-text arm), and through the API once it is up.
psql -U brainers_backup -d "$TARGET_DSN" -c "
  SELECT id, title FROM documents
  WHERE title_tsv @@ plainto_tsquery('english', '<a word you know is in there>');"

curl -sS -X POST "$API/api/v1/search/ask" \
  -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \
  -d '{"question":"<a question the restored corpus should answer>"}'
```

Finally `GET /api/v1/health/deep` — it reports Postgres, Neo4j and Redis
together, so it catches a restore that left one of the three pointing at a
half-built database.

## Restoring Nango's Postgres — **not executed in the drill**

Nango's database holds the third-party connection tokens. Restoring it without
the **same `NANGO_ENCRYPTION_KEY`** as when the dump was taken restores the rows
and none of the tokens: they stay encrypted with a key the new Nango does not
have, and every connection has to be re-authorised by hand. This is the one
piece of the restore where the key matters more than the data — see
[NANGO_SCALING.md](../operations/NANGO_SCALING.md#restore--the-encryption-key-is-the-whole-thing).

```bash
rclone copyto "backup:${S3_BUCKET}/nango/${STAMP}.dump.age" ./nango.dump.age
age --decrypt --identity ./brainers-backup-identity.txt -o nango.dump nango.dump.age
psql "$NANGO_ADMIN_DSN" -c "CREATE DATABASE nango;"
pg_restore --no-owner --no-privileges -d "$NANGO_DSN" nango.dump
```

Nango's Redis is not restored; it comes back empty and the replicas repopulate
locks and caches on their own.

## Restoring Neo4j — **not executed in the drill**

The export is a Cypher script (`apoc.export.cypher.all`, online), not a database
image, so it imports into any empty Neo4j of the same major version.

```bash
rclone copyto "backup:${S3_BUCKET}/neo4j/${STAMP}.cypher.age" ./neo4j.cypher.age
age --decrypt --identity ./brainers-backup-identity.txt -o neo4j.cypher neo4j.cypher.age
cypher-shell -a "$NEO4J_URI" -u "$NEO4J_USER" -p "$NEO4J_PASSWORD" < neo4j.cypher
cypher-shell -a "$NEO4J_URI" -u "$NEO4J_USER" -p "$NEO4J_PASSWORD" \
  "MATCH (n) RETURN count(n) AS nodes; MATCH ()-[r]->() RETURN count(r) AS rels;"
```

The graph is derived, so a rebuild from Postgres is possible — it is a queue of
thousands of LLM calls, and it does not reproduce human decisions recorded as
merged entities or resolved conflicts. Prefer the export.

## Object storage and its replication

Bucket configuration, not Kubernetes YAML — it belongs to whoever creates the
buckets:

- Enable **versioning** on the documents bucket. An overwrite or a delete then
  leaves the previous object recoverable, which covers the "somebody deleted the
  wrong file" case that no database backup touches.
- Enable **cross-region replication** if the provider offers it, to a region
  other than the primary. Same-region replication does not survive the failure
  it is meant to cover.
- Put a **lifecycle rule** on the backups bucket as the backstop to the
  retention sweep (`BACKUP_RETENTION_DAYS`, 35 days). The sweep runs in the
  backup job and follows the credential; the lifecycle rule belongs to the
  bucket and survives a job that stops running.
- Consider **object-lock / immutability** on the backups bucket. A credential
  that can rewrite history can also delete the evidence that it did.

## Timings

Dominant term is the size of the data and, for a cold cluster, the number of
migrations. Measure again at production size; the numbers below are from a
single-node dev machine and a seeded dataset.

| Operation | Dataset | Measured |
|---|---|---|
| Backup (`pg_dump` + manifest + age + upload) | 147 tables, 5 documents, 15 MB database | 2.1 s |
| Restore (`DROP`/`CREATE` + `pg_restore` into a scratch database) | 468 KB archive | 17.1 s |
| Migrations from empty (cold-cluster only, not part of RTO for a same-version restore) | 98 migrations | 117–165 s (Windows + one `psql` per file; far faster in a pod) |

The backup figure includes a `pg_dump` that has to read catalog and lock 147
tables; the restore figure is dominated by creating the schema objects. Neither
is a linear extrapolation to production volumes — record the real numbers here
when they exist.

## When a backup is bad

Order matters: do not delete anything until the replacement is verified.

1. **The verification job is failing.** Read its log first; it says which check
   failed, and the four failures need different responses:
   - *"no .dump.age objects"* or *"newest backup is Nh old"* — the backup job
     stopped. Check its last few Job objects and their logs, then the Secret and
     the bucket credentials. Nothing is lost yet; fix the job and run it by hand
     (`kubectl -n brainers-prod create job --from=cronjob/brainers-postgres-backup backup-manual`)
     before assuming the gap is closed.
   - *"decryption failed"* — the identity does not match the archive. Either the
     wrong identity file is mounted, or the archives were re-encrypted to a new
     recipient and the identity was not rotated with them. The archives are
     **not** lost if you still hold the old identity.
   - *"MISMATCH \<table\>: restored X, manifest Y"* — the archive is incomplete.
     Go back one generation: `rclone lsf` and pick the previous stamp, then run
     the verification against it by hand before promoting it.
   - *sha256 mismatch* — the object was truncated in transit or altered in the
     bucket. Treat the bucket as suspect for that object only; versioning will
     still hold the original upload.
2. **You need to restore and the newest archive is bad.** Restore the newest
   archive that passes verification, and accept the data loss between it and
   now. Say the actual gap in the incident record — RPO is a claim until it is
   measured against a real gap.
3. **No archive passes, or the bucket is gone.** The graph can be rebuilt from
   Postgres; documents can be re-uploaded from the provider connectors if their
   tokens survive in Nango's database. Postgres is the one store with no
   rebuild path — that is why it is the one the verification job checks.

## Drill record

Run the whole thing with `scripts/restore-drill.sh` against a throwaway
Postgres. It applies every migration from `migrations/postgres/` in lexical
order, seeds two tenants, dumps as `brainers_backup`, restores into a scratch
database and runs the verification queries. Do not point it at anything real: it
drops and recreates the databases it is given.

| Date | Migrations | Backup | Restore | Archive | Parity | Notes |
|------|-----------|--------|---------|---------|--------|-------|
| 2026-10-09 | 98 | 2.1 s | 17.1 s | 468 KB | row counts matched; a document opened and its evidence text read back; a full-text search returned the right document; both tenants' rows present | `scripts/restore-drill.sh` on the dev Postgres (`pgvector/pgvector:pg17`), drilled database 15 MB |

Verification queries as the drill ran them (output verbatim):

```
     check      | count
----------------+-------
 documents      | 5
 evidence       | 4
 organizations  | 3
 search_history | 2
 users          | 3

 a0000000-0000-0000-0000-0000000000aa | Orion rollout plan | The Orion rollout is owned by Dana Reyes and ships in week 42.
 a4444444-0000-0000-0000-0000000000a1 | Orion rollout plan          -- the full-text arm found it
 Who owns the Orion rollout? | Dana Reyes owns it; it ships in week 42.
 rows belonging to the second tenant: 1
```

(The `organizations` / `users` / `documents` / `evidence` counts are one higher
than the drill seeds, because migration 004 seeds a default organisation and a
sample document of its own. That is the point of counting rather than asserting
a fixed number.)

Separately, the object-storage half was exercised for real against an
S3-compatible server: `scripts/backup-postgres.sh` dumped as `brainers_backup`,
encrypted with age to a public key, uploaded dump and manifest, and
`scripts/verify-backup.sh` downloaded, decrypted, restored into a scratch
database and matched all five counts. Three failure paths were confirmed to fail
rather than pass quietly — an empty bucket, a wrong age identity, and a partial
archive (produced by dumping as a role *without* `BYPASSRLS`, which is the
truncated-dump case the count comparison exists to catch).

Re-run the drill quarterly and append a row, and after any change to the backup
scripts or the image they run in. A restore procedure that has never been
executed is not a restore procedure.

## What this runbook does not cover

Stated plainly so nothing here is mistaken for tested:

- **Nango and Neo4j restores were not executed.** The commands above are written
  from the tools' documented behaviour; no Nango instance or Neo4j server was
  restored during the drill.
- **No real object-storage provider was used.** The upload/download path was
  verified against an S3-compatible mock, not Cloudflare R2 or AWS S3. Path-style
  addressing, retention and bucket policy behave the same; provider-specific
  features (R2's lack of bucket versioning on some plans, for instance) do not.
- **No `pg_basebackup` or WAL archiving.** RPO is bounded by the hourly dump,
  so up to an hour of writes is lost on a restore. Continuous archiving would
  cut that to seconds and is the next step if the business needs it; it is
  database configuration, not a manifest in this repository.
- **The manifests were not applied to a cluster.** The CronJobs and the backup
  image definition are written and the image builds, but nothing was deployed:
  no cluster was available. The image itself was built and its scripts run.
