# Connector Architecture

## Sequence Diagram: Full Sync Lifecycle

```
Web Client
    │
    ├─── POST /api/v1/connectors/{id}/sync
    │
    ▼
ConnectorHandler (HTTP)
    │  Creates SyncJob (Queued)
    │
    ▼
SyncEngine.TriggerSync()
    │  Publishes: ConnectorStarted
    │
    ▼ (goroutine)
Provider.Initialize() + Authenticate()
    │
    ▼
resolveObjectTypes() → [documents, messages, issues, attachments]
    │
    ├─── For each ObjectType:
    │       ├─── Load Checkpoint
    │       ├─── Provider.SyncDocuments() (with retry + backoff)
    │       ├─── Normalizer.DocumentToSource()
    │       ├─── DocumentIngestionService.Ingest()  ← AI Pipeline
    │       └─── SaveCheckpoint (CheckpointUpdated event)
    │
    ▼
Job → Completed
ConnectorHealth updated
Publishes: SyncCompleted
```

## Connector State Machine

```
Disconnected → Connecting → Authenticating → Connected → Syncing → Healthy
                                                                   ↓
                                                              RateLimited
                                                                   ↓
                                                               Expired → Error → Disabled
```

## Data Ingestion Flow

```
External Provider API
        ↓
Provider Adapter (isolated SDK wrapper)
        ↓
Canonical Model (CanonicalDocument / CanonicalMessage / CanonicalIssue)
        ↓
Normalization Layer → AcquisitionRequest
        ↓
DocumentIngestionService (validation, dedup, storage)
        ↓
AI Processing Pipeline (NLP extraction)
        ↓
Knowledge Graph (Neo4j projection)
        ↓
Vector Search (semantic indexing)
```
