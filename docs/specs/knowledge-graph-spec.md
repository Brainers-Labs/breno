# Knowledge Graph Architecture Specification

## Company Brain — Phase 2.8

---

## 1. Introduction
The Knowledge Graph is the core intelligence model of Company Brain. It acts as a projected canonical index of the organizational knowledge base. 
Unlike the PostgreSQL database which stores raw, independent extractions (evidence links), the Neo4j database groups identical real-world concepts into canonical nodes and links, providing a single consolidated graph structure.

---

## 2. Structural Topology

```
                  [:SUPPORTED_BY]
  (CanonicalNode) --------------> (DocumentNode)
         |
         | [CanonicalRelation]
         v
  (CanonicalNode)
```

### Constraints
1. **Source of Truth**: PostgreSQL remains the source of truth. All graph elements must link back to a valid PostgreSQL primary key.
2. **Deterministic Canonical IDs**: Node IDs in Neo4j are deterministic UUIDs calculated via hashing of the canonical properties `(org_id, entity_type, canonical_name)` to prevent duplicate nodes.
3. **Idempotent Upserts**: Running synchronization multiple times for the same document/job must result in the identical graph state.

---

## 3. Node & Edge Definitions

### Node: `:Entity`
- `id` (UUID - primary key, deterministic)
- `org_id` (string - multi-tenancy partition key)
- `type` (string - PERSON, ORGANIZATION, etc.)
- `name` (string - display name)
- `canonical_name` (string - capitalized, normalized string)
- `description` (string)
- `confidence` (float - average confidence score derived from supporting evidence)
- `doc_count` (int - distinct document count supporting the entity)
- `evidence_count` (int - total extraction instances backing the entity)
- `status` (string - ACTIVE, SUPERSEDED, DEPRECATED, PENDING_REVIEW)
- `created_at` (datetime)
- `updated_at` (datetime)
- `processing_version` (string - version of prompt used to generate)

### Edge: `[RELATION_TYPE]` (dynamic edge types matching relation name)
- `id` (UUID - stable connection identifier)
- `confidence` (float - computed as the aggregate of all supporting evidence edge confidences)
- `supporting_evidence` (array of strings - raw Postgres `ai_relationships` IDs)
- `doc_ids` (array of strings - raw Postgres `documents` IDs)
- `doc_count` (int - unique document count)
- `status` (string - ACTIVE, etc.)
- `created_at` (datetime)
- `updated_at` (datetime)

---

## 4. Multi-Tenant Graph Isolation
Although this MVP operates in a shared Neo4j community instance:
- Every Cypher read/write contains a `WHERE e.org_id = $org_id` constraint.
- Nodes are merged incorporating `org_id` in their unique constraints and canonical hash.
- This ensures full logical multi-tenancy.
