# Event Catalog — P1.6 (Gate G1)

Authoritative list of event types the platform emits. Two buses exist:

1. **Platform ENS** (`internal/events`) — CNCF CloudEvent envelope
   (`specversion`, `id`, `source`, `type`, `subject`, `time`, `data`),
   delivered through the transactional outbox (H2.1) and surfaced on the
   Events admin screen / SSE stream.
2. **Connector bus** (`internal/connector/application.EventBus`) — in-process
   events scoped to sync orchestration.

## Platform ENS events (`internal/events/event.go`)

| Type | Emitted when |
|---|---|
| `System.Booted` | API gateway finishes boot |
| `System.Error` | unhandled subsystem error is captured |
| `Memory.RecordCreated` | a memory record is stored |
| `Memory.Decayed` | decay pass lowers a record's strength |
| `Memory.Reinforced` | access/feedback strengthens a record |
| `Memory.Forgotten` | a record falls below retention threshold |
| `Graph.NodeCreated` / `Graph.NodeUpdated` | entity node written to the graph |
| `Graph.RelationshipCreated` / `Graph.RelationshipUpdated` | edge written to the graph |
| `Workflow.Created` / `Workflow.Started` / `Workflow.Completed` / `Workflow.Failed` | workflow lifecycle |
| `Document.Uploaded` | upload accepted (pre-pipeline) |
| `Document.Ingested` | ingestion completed (evidence + job queued) |
| `Document.Deleted` | document removed |
| `Connector.Added` | connector provisioned |
| `Connector.SyncStarted` / `Connector.SyncCompleted` | sync lifecycle (ENS mirror) |
| `Policy.Created` / `Policy.Updated` | governance policy change |
| `Decision.Logged` / `Decision.Approved` | decision lifecycle |
| `Reasoning.Started` / `Reasoning.Finished` | reasoning engine run |
| `Learning.Applied` | feedback incorporated by the learning loop |
| `User.Active` | user activity heartbeat |

## Connector bus events (`internal/connector/application/event_bus.go`)

| Type | Emitted when |
|---|---|
| `ConnectorStarted` | sync job accepted (payload: `job_id`) |
| `ConnectorCompleted` | sync job finished successfully |
| `ConnectorFailed` | sync job failed (payload: error) |
| `WebhookReceived` | provider webhook accepted (HMAC-verified) |
| `SyncCompleted` | all object types for a run finished (payload: `items_processed`) |
| `CheckpointUpdated` | incremental cursor advanced (payload: `object_type`, `checkpoint`) |
| `CredentialExpired` | provider auth needs refresh |
| `RateLimitHit` | provider throttled the sync |

## Conventions

- ENS names are `Domain.PastTenseVerb`; connector-bus names are bare
  `PascalCase` (in-process only, not tenant-visible).
- New event types must be added to the table above in the same PR that
  introduces them (docs-lint parity).
