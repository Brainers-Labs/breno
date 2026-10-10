# Breno AI Technology Selection

## Decision summary

This is a deliberate polyglot architecture. There is no single language that is optimal for every Breno subsystem.

| Area | Choice | Why |
|---|---|---|
| Core backend | Go 1.27.x | concurrency, reliability, performance, simple deployment |
| Web | TypeScript + Next.js | strong product UI ecosystem and full-stack React support |
| iOS | Swift + SwiftUI | best native voice, audio, notification and Apple platform integration |
| AI/data workers | Python | strongest ecosystem for extraction, evaluation and GraphRAG research |
| Database | PostgreSQL 18 | durable relational source of truth |
| Vector | pgvector | keep vectors beside governed relational data |
| Graph | Neo4j optional | strong graph traversal and GraphRAG tooling |
| Workflow | Temporal | durable execution, retries, timers and long-running workflows |
| Integrations | Nango + MCP + native | broad coverage without connector lock-in |
| Realtime voice | LiveKit Agents | open realtime infrastructure and provider flexibility |
| Policy | OPA | policy-as-code and centralized authorization decisions |
| Observability | OpenTelemetry | vendor-neutral traces, metrics and logs |
| Containers | Docker | reproducible local and deployment environments |
| CI | GitHub Actions | standard CI/CD |
| IaC | Terraform or OpenTofu | repeatable infrastructure |
| Secrets | cloud KMS + secret manager | avoid application-owned plaintext credentials |

## Why Go for the core

Go should own the durable product backend, not the experimental AI layer.

Use Go for:

- APIs
- identity
- tenancy
- permissions
- memory APIs
- context orchestration
- tool broker
- workflow control
- audit
- streaming
- integration control plane

Go 1.27.1 is the current patch release on the date of this document.

## Why Python remains

Python should be used selectively:

- document extraction
- entity extraction
- relationship extraction
- evaluation
- offline experiments
- GraphRAG experiments
- model benchmarking
- research pipelines

Do not turn the entire backend into Python merely because AI libraries are Python-first.

## Why SwiftUI for iOS

Breno's mobile strategy is voice-first. Native SwiftUI gives direct access to Apple audio, background execution, notifications, biometrics and platform UX.

The iOS application should communicate with the same Breno APIs and realtime infrastructure as web.

## Why Next.js

The web control plane benefits from:

- React ecosystem
- TypeScript
- server components
- routing
- strong UI tooling
- good developer productivity

## Database strategy

Start with:

`PostgreSQL 18 + pgvector`

Do not start with:

`PostgreSQL + Neo4j + Qdrant + Elasticsearch + Kafka`

That is too much operational surface for an early company.

Add a separate graph or search engine only when measured workloads justify it.

## Connector strategy

Use a layered approach:

### Tier 1

Nango for broad OAuth and API coverage.

### Tier 2

MCP for external tool servers and agent interoperability.

### Tier 3

Native Breno connectors for strategic systems where deep sync, permission mapping or richer semantics matter.

Examples:

- Google Workspace
- Microsoft 365
- Slack
- GitHub
- Jira
- Linear
- CRM
- internal APIs

## Workflow strategy

Temporal should own durable workflows.

Do not implement critical long-running workflows using ad hoc goroutines, cron jobs and database flags.

## Voice strategy

Use LiveKit for realtime transport and agent sessions.

Keep speech providers replaceable.

## Security strategy

Use OPA where centralized policy decisions are valuable. Enforce authorization again at the data and tool boundaries.

## Open source policy

Prefer open standards and open-source infrastructure where it reduces lock-in.

High-priority open-source resources:

- PostgreSQL
- pgvector
- Neo4j community tooling
- Model Context Protocol SDKs
- LiveKit
- Temporal
- OpenTelemetry
- OPA
- Nango
- Docker
- OpenTofu
- Prometheus/Grafana where appropriate

Vendor services are acceptable for managed infrastructure, but Breno's canonical context should remain portable.
