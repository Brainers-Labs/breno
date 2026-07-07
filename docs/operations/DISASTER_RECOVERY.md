# Disaster Recovery Runbook

This runbook is **tested**, not aspirational. The procedure below was executed
as a drill on 2026-07-07 (see "Drill record"); the scripts it references live
in `scripts/`.

## Stores and what protects them

| Store | Holds | Backup mechanism |
|-------|-------|------------------|
| Postgres | documents, evidence, embeddings, RBAC, audit, workflows, trust | `pg_dump -Fc` (custom format) via `scripts/backup.sh`; production adds WAL archiving |
| Neo4j | knowledge graph (entities, relationships) | `apoc.export.cypher.all` via `scripts/backup.sh` |
| Redis | rate-limit counters, permission cache, idempotency keys | **Not backed up** — all Redis state is derived/ephemeral and rebuilds from Postgres; RPO N/A |
| Object storage / `storage/` | raw uploaded documents | replicate the bucket (provider-native versioning) |

## Objectives

- **RPO (max data loss):** bounded by backup frequency. The scheduled
  CronJob (`infra/k8s/cronjob-backup.yaml`) runs **hourly**, so RPO ≤ 1h.
  For RPO in seconds, enable Postgres WAL archiving to object storage
  (`archive_mode=on`) — recommended for production and additive to this
  procedure.
- **RTO (max time to restore):** dominated by dump size. In the drill,
  backup took **4s** and restore **1s** for the dev dataset. RTO scales
  roughly with data volume; re-measure at production size and record here.

## Backup

```bash
BACKUP_DEST=s3://brainers-backups ./scripts/backup.sh   # prod: sync output dir to object storage
BACKUP_DEST=/backups ./scripts/backup.sh                # local / drill
```

Produces a timestamped directory containing `postgres.dump`,
`neo4j.cypher`, and a `manifest.txt` row-count record.

## Restore

```bash
./scripts/restore.sh <backup-dir> company_brain          # Postgres into the target DB
# Neo4j: cypher-shell < <backup-dir>/neo4j.cypher
```

`restore.sh` reports the restored `documents` count so parity against the
backup manifest can be confirmed.

## Full recovery order (region loss)

1. Provision fresh Postgres + Neo4j (pgvector/pgvector:pg17 image for
   Postgres — required by migration 026).
2. Restore Postgres from the latest `postgres.dump`.
3. Restore Neo4j from `neo4j.cypher`.
4. Deploy the API (`infra/k8s/`) pointed at the restored stores. It applies
   any migrations newer than the backup on boot and recovers in-flight
   workflow runs automatically (H2.3).
5. Redis and search caches warm on first use — no restore needed.

## Drill record

| Date | Backup | Restore | Parity | Notes |
|------|--------|---------|--------|-------|
| 2026-07-07 | 4s | 1s | ✅ source orgs = restored orgs; a row seeded pre-backup was present post-restore | dev dataset via `scripts/backup.sh` + `scripts/restore.sh` |

Re-run the drill quarterly and append a row. A DR procedure that has never
been executed is not a DR procedure.
