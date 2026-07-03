# Knowledge Graph Flow Architecture

## Company Brain — Phase 2.8

---

## 1. Synchronization Flow Diagram

```mermaid
sequenceDiagram
    participant Worker as Background AI Worker
    participant Pipeline as AIPipelineService
    participant Postgres as PostgreSQL DB
    participant Projection as ProjectionService
    participant Sync as SyncService
    participant Neo4j as Neo4j Graph DB

    Worker->>Pipeline: Polls & triggers job processing
    Pipeline->>Postgres: Load Raw Job Details
    Pipeline->>Pipeline: Chunks & executes AI completions
    Pipeline->>Postgres: Write AI Raw Entities & Relationships
    Pipeline->>Projection: Trigger project job execution
    activate Projection
    Projection->>Postgres: Load raw document extractions (evidence)
    Projection->>Sync: Sync document node & entity instances
    activate Sync
    Sync->>Neo4j: Merge canonical :Entity (md5 uuid)
    Sync->>Neo4j: Merge :SUPPORTED_BY evidence links
    Sync->>Neo4j: Recalculate metrics (degree, confidence)
    deactivate Sync
    Projection->>Sync: Sync relationship instances
    activate Sync
    Sync->>Neo4j: Merge relationship types & evidence arrays
    deactivate Sync
    deactivate Projection
    Pipeline->>Postgres: Update Job Status (COMPLETED)
```

---

## 2. Explanation of Stages
1. **AI Processing Completed**: The background worker saves the structured extractions directly to PostgreSQL. This acts as the un-mutated history of raw AI extractions.
2. **Projection Trigger**: The pipeline triggers `ProjectionService.ProjectJob` as a transactional follow-up. Failures in graph projection do not rollback the Postgres AI results.
3. **Canonical Resolution**: The sync service runs MD5-based version 3 UUID mappings to consolidate names into canonical concepts.
4. **Traceable Evidence Mapping**: The sync service attaches `SUPPORTED_BY` relationships connecting the canonical concepts to the source documents. This forms the basis of the "Why does this exist?" audit trail.
