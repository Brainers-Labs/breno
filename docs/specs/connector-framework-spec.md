# Connector Framework Specification

## Overview
The Connector Framework is a first-class platform capability that enables Company Brain to continuously ingest organizational knowledge from external enterprise software. Every connector is plug-and-play, independently testable, idempotent, observable, and secure by default.

## Core Interface
Every connector must implement `domain.ConnectorProvider`:
- `Manifest() ConnectorManifest` — Plugin descriptor
- `Capabilities() ConnectorCapabilities` — Feature matrix
- `Initialize()`, `Authenticate()`, `Validate()` — Lifecycle
- `SyncDocuments()`, `SyncMessages()`, `SyncIssues()`, `SyncRepositories()`, etc. — Object-level sync
- `HandleWebhook()` — Webhook ingestion
- `Health()`, `Disconnect()` — Operations
- `TestConnection()`, `PreviewObjects()` — Sandbox

## Bounded Context Structure
```
internal/connector/
├── domain/            # Entities, interfaces, canonical models
├── application/       # Registry, SyncEngine, EventBus
├── infrastructure/    # Postgres repository
├── interfaces/        # HTTP handlers
├── normalization/     # Canonical converters
├── scheduler/         # Polling scheduler
├── providers/         # Adapter implementations
└── webhooks/          # Webhook controller
```

## Adding a New Connector
1. Create `providers/my_connector.go` implementing `domain.ConnectorProvider`.
2. Call `registry.Register(providers.NewMyConnector())` in `bootstrap.go`.
3. Run tests. **Zero architectural changes required.**
