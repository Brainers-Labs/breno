# Architecture Index

Start here, then follow the document for the area you are changing.

| Area | Document |
|---|---|
| Runtime composition and startup | [`runtime.md`](runtime.md) |
| Bootstrap order and dependency wiring | [`bootstrap-flow.md`](bootstrap-flow.md) |
| Container topology | [`container-topology.md`](container-topology.md) |
| Tenant isolation and RLS | [`tenant-isolation.md`](tenant-isolation.md) |
| Authentication and OAuth | [`auth-sequence.md`](auth-sequence.md) |
| Security model | [`security-architecture.md`](security-architecture.md) |
| Input validation | [`input-validation.md`](input-validation.md) |
| Knowledge ingestion and state | [`document-state-machine.md`](document-state-machine.md) |
| Knowledge graph flow | [`knowledge-graph-flow.md`](knowledge-graph-flow.md) |
| RAG / answer path | [`rag-sequence.md`](rag-sequence.md) |
| Connectors | [`connector-architecture.md`](connector-architecture.md) |
| Product scope and decisions | [`../product/COMPANY_OS_SCOPE.md`](../product/COMPANY_OS_SCOPE.md) |

## The invariants

1. **One read rule.** Every retrieval seam (SQL, graph, memory, MCP, export)
   composes `governance/access.DocReadPredicate`.
2. **One write rule.** Every mutation goes through `spaces.WriteRule` and
   `RequireDocAccess`.
3. **Tenant isolation is enforced twice.** The application filters by `org_id`;
   Postgres RLS enforces `app.current_org` underneath. CI runs the suite as a
   non-superuser with `DB_RLS_ENFORCE=true`.
4. **Authorization is deterministic.** An LLM may propose; policy decides.
5. **The API is a modular monolith.** Domain, application, infrastructure and
   interfaces are separate packages; no cross-package SQL.
6. **The runtime is replaceable.** Employee sessions speak to a `harness.Adapter`;
   OpenCode (coding) and DSH (documents) are implementations, not the control
   plane.
7. **Durable state lives in Postgres.** Runtime-local JSONL is a cache; the
   session/event/job rows are the source of truth.

## Request path

```text
Browser / SDK / MCP
        |
        v
Next.js BFF or public API (chi)
        |
        v
Auth + tenant middleware -> handler -> application service
        |
        +--> Postgres (RLS)      documents, memory, approvals, sessions
        +--> Neo4j               entities, relationships
        +--> Redis               limits, sessions, queues
        +--> S3/MinIO            files and artifacts
        +--> model providers     generation, embeddings, vision
```

## Employee path

```text
Breno control plane (sessions, approvals, budgets)
        |
        v
harness.Adapter -> OpenCode / DSH process (container)
        |
        +--> Breno MCP (company, memory, actions, approvals, artifacts)
```

The control plane owns identity, policy, audit and durability; the runtime owns
the loop, tools and local context.
