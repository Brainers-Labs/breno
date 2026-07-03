# Graph Synchronization Specification

## Company Brain — Phase 2.8

---

## 1. Synchronization Flow

```
PostgreSQL (Evidence Source) 
     │
     ├── 1. Read AI Entities & Relationships
     │
     ├── 2. Map Entity to Canonical Name & Deterministic UUID
     │
     ├── 3. Execute MERGE Cypher for canonical Entity node
     │
     ├── 4. Execute MERGE Cypher for SUPPORTED_BY evidence relationship
     │
     ├── 5. Recalculate node average confidence & degree metrics
     │
     └── 6. Sync canonical edges & merge duplicate relationship facts
```

---

## 2. Idempotency Guarantees
Every database projection sync operation is designed to be completely idempotent:
- **Canonical Node Identification**: Merged based on the unique combination of `(org_id, entity_type, canonical_name)`.
- **EVIDENCE Relationships**: Linked uniquely via `SUPPORTED_BY` relationships containing the raw Postgres `ai_entities.id` as the merge key constraint.
- **Relationship Edges**: Checked via the stable UUID hash: `generateStableUUID(rel.DocID, rel.RelationType, fromCanonical + ":" + toCanonical)`.

If the same processing job is projected multiple times:
- No duplicate nodes are created.
- No duplicate relationships are created.
- Node degree and supporting evidence counts remain correct.

---

## 3. Projection Versioning & Replay
Each projection stores metadata to allow future rollbacks and auditing:
- **Status lifecycle**: Mapped via a string attribute on nodes and edges:
  `ACTIVE` (actively queried) -> `SUPERSEDED` (reprocessed and replaced) -> `DEPRECATED` (removed by developer/admin) -> `PENDING_REVIEW` (awaiting curator action).
- **Audit Logs**: Neo4j keeps version indicators matching the PostgreSQL execution run.
- **Rollback / Replay Capability**: By selecting a specific processing run ID, we can reconstruct the active graph projection as it existed at any specific timestamp by filtering on `ProjectionVersion` timestamps.
