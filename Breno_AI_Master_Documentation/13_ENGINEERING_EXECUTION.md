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

---

## 10. Reconciliation — what was actually built

*Added 2026-10-08. This section records the difference between the plan above and the
repository as it stands. It does not revise the direction; §1–§9 remain the intent. Where the
build diverged, the divergence is named here rather than silently edited into the plan above.*

**The vision is unchanged.** Breno is an Intelligence Layer / Organizational Memory Layer.
The MVP promise (owner's decision, 2026-10-06) is narrower than the full vision — Knowledge
Preservation & Portability, "Your knowledge stays with you" — and capabilities beyond it are
**built, tested and hidden**, not cancelled. See
[`../docs/mvp/feature-inventory-and-milestones.md`](../docs/mvp/feature-inventory-and-milestones.md).

### Structure (§1)

The recommended tree is not what was built. The Go API is **one modular monolith**
(`apps/api`), not five services (`api`, `context`, `workflow`, `voice`, `workers`). There is
no `ai/` top-level directory, and `packages/` holds SDKs (`sdk-go`, `sdk-ts`) plus shared
`db`, `types`, `config`, `shared`, `ui` and `validators` rather than `contracts`, `proto`
and `ui-spec`.

This follows §9's own principle — *"do not prematurely split every capability into a
microservice"* — rather than contradicting it. The recommendation in §1 was the aspiration;
§9 was the rule that governed.

Actual layout: `apps/{api,web,ios,android,cli,extension,mobile}`,
`packages/{sdk-go,sdk-ts,db,types,config,shared,ui,validators}`, `migrations/postgres`,
`infra/`, `docs/`.

### Conventions (§2–§3) — honoured

REST, SSE/streaming and async events are all in use; OpenAPI is the external contract and is
kept byte-identical in two copies (guarded by a test). Schema changes go through versioned
migrations only.

### Testing and evaluation (§4–§5) — partially honoured

Unit, integration and contract tests are real and extensive. **The evaluation layer is the
gap:** §5 asks that every important AI capability have a dataset, and today the eval suite is
six guard cases plus a nine-question hand-run baseline (hit@3 66%) that is not gated in CI.
Retrieval quality and the CI eval gate are Phase 8.

End-to-end coverage is also thin: 23 of 24 Playwright specs are mocked. A real-backend flow
is Phase 10.

### Observability and cost (§6–§7) — partial

A tracing package exists but end-to-end OpenTelemetry across the ask pipeline is not wired
(Phase 10). Prometheus/Grafana metrics, the coin wallet and metering are built and running;
per-task model routing is not yet systematic.

### Developer standards (§8) — honoured

No secrets in source (gitleaks in CI), migrations reviewed, an ADR for major architecture
changes, and feature flags for risky surfaces.

### The one product-level difference worth stating plainly

Parts of this plan's scope — agents, workflows, voice, routines, skills — are shipped code
that is currently **hidden from the product** by the MVP decision. They are not vapourware and
not deleted; they are switched off at the routing layer and remain under test. Surfacing them
again is a product decision, not a rebuild.
