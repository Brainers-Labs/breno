# Breno Engineering Execution Plan

## 1. Monorepo

Recommended structure:

```text
breno/
├── apps/
│   ├── web/
│   └── ios/
├── services/
│   ├── api/
│   ├── context/
│   ├── workflow/
│   ├── voice/
│   └── workers/
├── packages/
│   ├── contracts/
│   ├── proto/
│   ├── sdk/
│   └── ui-spec/
├── ai/
│   ├── extraction/
│   ├── evaluation/
│   └── research/
├── infra/
│   ├── docker/
│   ├── terraform/
│   └── policies/
├── docs/
└── scripts/
```

## 2. API conventions

Use:

- REST for stable resource APIs
- WebSocket/SSE where realtime streaming is required
- async events for durable state changes
- OpenAPI for external API contracts

Avoid exposing internal database schemas as public APIs.

## 3. Database migrations

All schema changes must use versioned migrations.

Never manually change production schemas.

## 4. Testing pyramid

### Unit

Domain logic, policy rules, ranking and transformations.

### Integration

Database, connectors, tool broker, workflow workers.

### Contract

API and connector contracts.

### Evaluation

LLM and retrieval evaluations.

### End-to-end

Critical user journeys.

## 5. AI evaluation

Every important AI capability should have a dataset.

Examples:

- memory extraction
- entity resolution
- retrieval
- context compilation
- answer grounding
- tool selection
- approval classification

Track regressions over time.

## 6. Observability

Every request should carry a trace ID.

Instrument:

- API
- context retrieval
- model calls
- tool calls
- workflow steps
- approvals
- connector syncs

Use OpenTelemetry.

## 7. Cost controls

Track:

- model tokens
- embedding volume
- connector calls
- workflow duration
- storage
- voice minutes

Route models by task complexity.

Do not use the largest model for every operation.

## 8. Developer standards

- small services
- explicit interfaces
- typed contracts
- secure defaults
- no secrets in source
- no production credentials locally
- migrations reviewed
- ADR for major architecture changes
- feature flags for risky features

## 9. Engineering principle

Build the simplest architecture that preserves the strategic boundaries.

Do not prematurely split every capability into a microservice.

A modular Go backend can remain a well-structured monolith until operational evidence requires separation.
