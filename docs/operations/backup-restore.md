# Backup and Restore

## Scope

| Store | Backup | Tool |
|---|---|---|
| Postgres | nightly base backup + WAL/PITR in production | `pg_dump` for small installs; managed PITR for cloud |
| Neo4j | nightly dump | `neo4j-admin database dump` |
| S3/MinIO | bucket versioning + lifecycle | provider-side |
| Redis | not a source of truth | rebuild from Postgres |

`cronjob-backup.yaml`, `cronjob-backup-verify.yaml`,
`cronjob-neo4j-backup.yaml` and `cronjob-retention.yaml` implement the in-cluster
schedule. The verification job restores the latest Postgres dump into a scratch
database and runs a row-count sanity check.

## Targets

- **RPO:** 24 hours for self-hosted; 15 minutes with managed PITR.
- **RTO:** 4 hours for a full self-hosted restore.
- A backup is not "done" until the verification job has restored it.

## Restore order

1. Stop API writers (scale to zero) so no new writes occur.
2. Restore Postgres to the target time.
3. Apply the migration table check: `SELECT max(version) FROM schema_migrations;`
   must match the deployed image's expected version.
4. Restore Neo4j; the graph is rebuildable from Postgres, so a stale graph is
   recoverable by replaying projections.
5. Restore object storage or re-point `STORAGE_PATH`/S3 to the restored bucket.
6. Start the API; watch `/api/v1/health/ready` and the error budget.
7. Run the deletion-receipt and audit checks; those tables are append-only.

## Verification

```bash
# Postgres scratch restore
createdb restore_check
pg_restore --clean --if-exists -d restore_check latest.dump
psql restore_check -c 'SELECT count(*) FROM organizations;'
psql restore_check -c 'SELECT max(version) FROM schema_migrations;'

# Neo4j
neo4j-admin database load neo4j --from-path=/backups --overwrite-destination=true
```

## Key rotation interaction

Credentials are encrypted with `CREDENTIAL_ENCRYPTION_KEY`. A restore into an
environment with a different key requires `cmd/reseal` before connectors are
usable. The reseal job is idempotent and writes an audit entry.

## What not to do

- Do not restore a database dump into an environment with a newer migration
  version without applying the intervening migrations.
- Do not treat a Redis snapshot as durable state.
- Do not delete the previous backup until the verification job has passed.
