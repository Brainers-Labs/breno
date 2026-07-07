# BrainersOS Disaster Recovery & HA Playbook

This document defines the recovery strategies, backup verification procedures, and failover operations protocols.

## 1. RTO & RPO Metrics Target

| Tier | Recovery Time Objective (RTO) | Recovery Point Objective (RPO) |
|---|---|---|
| Postgres State database | < 1 Hour | < 15 Minutes |
| Neo4j Graph database | < 2 Hours | < 30 Minutes |
| Redis Cache | < 10 Minutes | < 5 Minutes |

---

## 2. Backup Schedules

- **Postgres Database:** Daily pg_dump scripts synced to secure AWS S3 bucket.
- **Neo4j Graph Database:** Weekly full dumps and daily incremental transaction log replication backups.

---

## 3. Database Failover & Restore Drills

To verify and test recovery configurations manually:
```bash
# Verify PG replication slots
patronictl -c /etc/patroni/patroni.yml topology

# Failover postgres leader to replica node
patronictl -c /etc/patroni/patroni.yml failover
```
Restore verifications should run inside isolated namespaces weekly to confirm backups can rebuild active service gates.
