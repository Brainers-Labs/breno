# BrainersOS — Complete Engineering Audit

**Report:** `audit_report_07_07_2026.md`
**Date:** 2026-07-07
**Auditor:** Engineering Review Board (CTO · Chief Architect · Principal Engineers: Go, Distributed Systems, AI Systems, Security, SRE, Platform, Database, DevOps, Kubernetes, Neo4j, PostgreSQL, Product, QA, Performance, API Design, DX, Enterprise Architecture)
**Scope:** Entire repository at `main` @ `668c7bb` **plus** the uncommitted G9–G15 working tree (46 modified/untracked entries)
**Method:** Every finding below is tagged **[VERIFIED]** (executed, tested, or read directly by the board), **[STATIC]** (read but not executed), or **[ASSUMPTION]** (explicitly called out). Nothing in this report is taken from phase reports or commit messages on faith.

---

## Table of Contents

- [Executive Summary](#executive-summary)
- [Scorecard](#scorecard)
- [1. Repository Structure Audit](#1-repository-structure-audit)
- [2. Architecture Audit](#2-architecture-audit)
- [3. Code Quality Audit](#3-code-quality-audit)
- [4. Security Audit](#4-security-audit)
- [5. AI System Audit](#5-ai-system-audit)
- [6. PostgreSQL Audit](#6-postgresql-audit)
- [7. Neo4j Audit](#7-neo4j-audit)
- [8. Redis Audit](#8-redis-audit)
- [9. API Audit](#9-api-audit)
- [10. CLI Audit](#10-cli-audit)
- [11. Event System Audit](#11-event-system-audit)
- [12. Workflow Audit](#12-workflow-audit)
- [13. Observability Audit](#13-observability-audit)
- [14. Plugin Audit](#14-plugin-audit)
- [15. MCP Audit](#15-mcp-audit)
- [16. Kubernetes Audit](#16-kubernetes-audit)
- [17. DevOps Audit](#17-devops-audit)
- [18. Performance Audit](#18-performance-audit)
- [19. Testing Audit](#19-testing-audit)
- [20. Documentation Audit](#20-documentation-audit)
- [21. Technical Debt Audit](#21-technical-debt-audit)
- [22. Roadmap Verification (G1–G15)](#22-roadmap-verification-g1g15)
- [23. Missing Enterprise Features](#23-missing-enterprise-features)
- [24. Action Plan](#24-action-plan)
- [Final Verdict](#final-verdict)

---

# Executive Summary

BrainersOS is a Go modular monolith (≈23,500 lines of non-test Go in the API alone, 22 Postgres migrations, a Neo4j knowledge graph, Redis, a Next.js frontend, a Cobra CLI, an MCP server, a plugin platform, and Go/TS SDKs) that has grown through fifteen claimed phases in roughly five days of commit history. The board's overall judgment splits cleanly into three strata:

**Stratum 1 — The hardened core (committed, verified, genuinely good).** The document → AI pipeline → knowledge graph → RAG path, the connector framework, and the security layer repaired in the July 6 hardening sprint are real, tested, and verified live by this board: RBAC resolves scoped permission sets, tenant isolation holds under a two-org fixture, all business routes return 401 unauthenticated, the JWT layer rejects the standard attack matrix, and the full test suite passes under the race detector across 21 packages **[VERIFIED]**.

**Stratum 2 — The credible new subsystems (uncommitted, structurally real, thinly tested).** The MCP server (JSON-RPC 2.0, stdio + SSE transports, 9 tool modules), the governance engine (PDP/PEP/PAP separation), the learning engine (651 lines with a 261-line test), the workflow engine (approve/cancel/resume), and the Go/TS SDKs are legitimate engineering with working tests **[VERIFIED — tests executed]**. They are also 100% uncommitted, which means the single largest batch of functionality in the product has never been through review, CI, or a tagged checkpoint.

**Stratum 3 — The simulated layer (claims that do not survive contact).** A material portion of what the roadmap calls "production hardening" and "graph intelligence" is theater:

- The **Vault client returns hardcoded fake secrets** ([vault.go](apps/api/internal/security/vault.go)) **[VERIFIED]**
- **"Louvain community detection" is `id(n) % 5`** ([neo4j_repository.go:950](apps/api/internal/infrastructure/graph/neo4j_repository.go)) **[VERIFIED]**
- The **"centrality" Cypher errors on the project's own Neo4j 5.26** (`size((n)--())` removed in Neo4j 5 — reproduced live by this board) **[VERIFIED]**
- The **plugin sandbox enforces no resource limits** (`EnforceLimits` records the number and returns — [limits.go:22](apps/api/internal/plugin/sandbox/limits.go)) **[VERIFIED]**
- The **production pipeline cannot run** (Go 1.21 vs. required 1.25, `echo`-simulated Cosign signing, no deploy step — [prod.yml](.github/workflows/prod.yml)) **[VERIFIED]**
- The **Kubernetes manifests would CrashLoop on deploy** (container port 3000 vs. actual 8080; probe paths missing the `/api/v1` prefix — [deployment-api.yaml](infra/k8s/deployment-api.yaml)) **[VERIFIED]**
- **Migration 020 fails on a fresh database** (references a table that exists nowhere — reproduced by this board) **[VERIFIED]**
- **Adaptive-learning event subscribers are log-only no-ops** ([subscriber.go](apps/api/internal/events/subscriber.go)) **[VERIFIED]**

The pattern is consistent: *interfaces and scaffolding are built to a high standard; the load-bearing internals of the newest phases are sometimes real, sometimes stubs labeled as capabilities.* For an enterprise intelligence platform whose sales pitch is trust, the gap between claimed and actual capability is itself the primary commercial risk.

### Overall Recommendation: **GO WITH CONDITIONS**

The committed core justifies continued investment and a controlled pilot. The board **blocks** any enterprise deployment, Series A technical diligence exposure, or claim of phases G7/G12/G15 as "complete" until the eight Critical findings in [Section 24](#24-action-plan) are remediated. Estimated remediation effort for all Critical items: **2–3 engineer-weeks**.

---

# Scorecard

All scores 0–10. Weights reflect enterprise-launch relevance.

| # | Category | Score | Weight | Basis (evidence sections) |
|---|----------|-------|--------|---------------------------|
| 1 | Architecture | **7.0** | 10% | §1, §2 — clean layering, real bounded contexts; in-process bus caps topology |
| 2 | Production readiness | **5.0** | 12% | §16, §17 — prod image real; pipeline & K8s simulated |
| 3 | Security | **6.0** | 14% | §4 — hardened core verified; vault stub, sandbox stub |
| 4 | Scalability | **4.0** | 8% | §11, §18 — single-replica ceiling |
| 5 | Reliability | **4.5** | 8% | §11, §17 — no outbox, no backups, in-memory queues |
| 6 | Maintainability | **6.0** | 8% | §3, §21 — consistent idiom; 46-file uncommitted batch |
| 7 | Developer experience | **6.5** | 6% | §10, §20 — strong CLI core; 25 stub commands |
| 8 | Testing | **5.5** | 10% | §19 — race-clean, CI integration tests; thin on AI engines |
| 9 | Observability | **6.0** | 6% | §13 — real Prometheus/OTel; no alerting, no SLOs |
| 10 | AI readiness | **5.5** | 10% | §5 — real RAG + trust; fake graph algorithms; no-op learning loop |
| 11 | Enterprise readiness | **4.0** | 6% | §23 — no SSO/SCIM/metering/DR |
| 12 | Commercial readiness | **3.5** | 2% | §23 — no billing, licensing, or tenant onboarding |
| | **Weighted overall** | **5.4 / 10** | 100% | |

### Maturity Estimates

| Dimension | Estimate |
|---|---|
| Production readiness | **~55%** (committed core ~65%; whole tree dragged down by simulated layer) |
| Enterprise readiness | **~40%** |
| Technical debt (share of code needing rework) | **~20%** |
| Maintainability | **~65%** |
| Security maturity | **~60%** |
| AI maturity | **~50%** |
| Operational maturity | **~35%** |
| Developer experience | **~65%** |

---

# 1. Repository Structure Audit

### Layout **[VERIFIED]**

```
apps/api        Go modular monolith (~23,459 non-test LOC, 26 test files)
apps/cli        Cobra CLI (23 command files, interactive shell, SDK layer)
apps/web        Next.js 15 frontend (builds clean, typechecks clean)
packages/       config, db, types (Go); sdk-go, sdk-ts (new); shared, ui, validators (TS)
migrations/     22 Postgres migrations + seeds
infra/          docker (dev + prod Dockerfiles), k8s (7 manifests), monitoring (Prometheus + Grafana)
docs/           33 specs, architecture docs, ADR-style decision log, openapi.yaml (stub), operations, portal
tests/          e2e, fixtures, integration, load (k6)
```

### Findings

**S-1 [VERIFIED] — Module boundaries are genuinely good.** `apps/api/internal` divides into bounded contexts that map to phases: `connector`, `agent`, `intelligence/{memory,reasoning,planning,reflection,decision,policy}`, `events`, `trust`, `plugin`, `interfaces/mcp`. Each major context follows the same internal shape (`domain` / `application` / `infrastructure` / `interfaces`), which is the strongest structural property of this codebase. Dependency direction is inward (domain imports nothing above it) in all contexts sampled.

**S-2 [VERIFIED] — Dead scaffold directories persist.** `internal/handlers`, `internal/repositories`, `internal/jobs`, and `internal/app` are empty or near-empty. `internal/webhook/webhook.go` duplicates the purpose of `internal/connector/webhooks/` — a new one-file package created in the G9+ batch that overlaps an existing, better one. Delete or consolidate.

**S-3 [VERIFIED] — Go workspace is coherent but asymmetric.** `go.work` includes `apps/api`, `apps/cli`, `packages/{config,db,types}` — but `packages/sdk-go` (new) has its own `go.mod` **outside** the workspace. `apps/cli/pkg/sdk` *also* exists, meaning there are **two Go SDK surfaces** with no stated relationship. One must be canonical.

**S-4 [VERIFIED] — The largest functional batch in the repo is uncommitted.** 46 modified/untracked entries constitute phases G9–G15 (trust, learning, MCP, plugins, governance, SDKs, K8s, prod pipeline). There is no commit, review, or CI run for any of it. This is a process failure independent of code quality: the repo's tagged state (`hardening-sprint-complete`) and its actual state have diverged by ~7 phases.

**S-5 [STATIC] — Public API exposure is disciplined.** Everything is under `internal/` except the CLI's `pkg/sdk` and `packages/sdk-go` — correct use of Go's visibility mechanism.

**S-6 [VERIFIED] — No cyclic dependencies detected**; the build compiles cleanly across the workspace, and imports in sampled contexts flow one direction.

**Score: 7/10** — excellent skeleton; dead dirs, duplicate SDK/webhook packages, and the uncommitted mega-batch cost three points.

---

# 2. Architecture Audit

### What the architecture actually is **[VERIFIED]**

A single Go process ([bootstrap.go](apps/api/internal/bootstrap/bootstrap.go), 600+ lines) wires: chi HTTP router → middleware chain (RequestID → metrics → CORS → security headers → logging → recovery → timeout) → per-context handlers → application services → Postgres/Neo4j/Redis. Async work runs on in-process goroutines: AI worker, memory worker pool, event bus (4 buffered channels × 1000), connector scheduler, plugin watcher.

### Findings

**A-1 [VERIFIED] — DEC-001 (modular monolith) remains the right call and is honestly executed.** Contexts communicate through Go interfaces, not HTTP; extraction seams exist. CQRS-lite exists in `application/{commands,queries}`; event sourcing exists structurally in `events/store.go` (Postgres-backed event store with projections).

**A-2 [VERIFIED] — The in-process event bus is the architectural ceiling.** `AsynchronousEventBus` ([bus.go](apps/api/internal/events/bus.go)) classifies events into four priority channels by **string-prefix matching on the event type's first five characters** (`"Syste"`, `"Conne"`, `"UI.Ac"`) — fragile taxonomy routing that silently misroutes any new event family. Buffered events die with the process; two replicas mean two disconnected nervous systems. Every "enterprise nervous system" claim inherits this ceiling. The Postgres event store is the correct foundation for a transactional-outbox migration; it just hasn't been done.

**A-3 [VERIFIED] — Dependency inversion is applied unevenly.** Domain repositories are interfaces (good). But `application/search` services take `*postgres.Client` concretely and embed SQL (keyword/metadata retrievers, ranking, context builder) — the application layer is welded to the persistence technology in the RAG hot path. Acceptable tactically; contradicts the codebase's own stated standards.

**A-4 [STATIC] — SOLID/KISS assessment.** Interfaces are small and purposeful (`Scanner`, `EmbeddingProvider`, `SimilarityProvider`, `StrategyEvaluator`). The god-object risk is `bootstrap.Run()` — 600+ lines of wiring that should become a composition root with per-context assembly functions. No YAGNI violations in the core; the **25 stub CLI commands and simulated production layer are YAGNI inverted** — surface built before substance.

**A-5 [VERIFIED] — Aggregate discipline is partial.** `domain.Task`, `WorkflowRun`, `MemoryRecord`, `CloudEvent` are real aggregates with owned state transitions. But several state mutations happen in application services directly writing SQL rather than through aggregate methods, e.g. status transitions scattered between `runTask` and repositories.

**Score: 7/10.**

---

# 3. Code Quality Audit

**Q-1 [VERIFIED] — Formatting/vet baseline is now clean.** `gofmt -l` returns zero files; `go vet ./...` passes across the API (both were failing repo-wide before July 6; the board fixed three `vet` violations in `trust_handler.go` during evidence collection — non-constant format strings and a `%s` on a struct slice).

**Q-2 [VERIFIED] — Error handling is inconsistent at boundaries.** Dominant pattern is idiomatic wrapped errors. But silent-discard `_ =` appears on trust-trace writes, history saves, and audit inserts in the RAG path ([answer_service.go](apps/api/internal/application/search/answer_service.go)) — audit/trust records failing silently is a compliance problem, not a style problem (see SEC-13).

**Q-3 [VERIFIED] — Goroutine hygiene is mostly sound; two real races were found and fixed by the board** (orchestrator mock-repo aliasing; event-bus DLQ test counter). The remaining structural risk: `runTask`, `executeRun`, `executeStep` goroutines are unbounded — a burst of task submissions spawns unbounded goroutines with 5-minute timeouts each (no worker pool, no semaphore) **[VERIFIED at orchestrator.go:57]**.

**Q-4 [VERIFIED] — Panic usage: none inappropriate found** (`grep` over non-test code: recovery middleware exists; no `panic(` in domain/application paths sampled).

**Q-5 [VERIFIED] — Magic values.** Rate limits (60/300/20 per minute), RAG threshold `0.35`, ranking weights (`0.40/0.20/0.15/0.15/0.10`), token budget `3000`, grounding threshold `0.6`, and the Louvain modulus `% 5` are all inline constants. The ranking weights and thresholds are *product policy* and belong in configuration.

**Q-6 [VERIFIED] — Large files.** `bootstrap.go` (600+), `neo4j_repository.go` (~1000). Both are cohesion-by-accretion and should split.

**Q-7 [STATIC] — No `unsafe`, no reflection misuse found.** JSON round-tripping via `json.RawMessage` for task/workflow payloads is appropriate.

**Score: 6.5/10.**

---

# 4. Security Audit

The most consequential section. The board distinguishes the **verified-hardened core** from the **simulated security layer** added in G15.

### Verified strong (all [VERIFIED] live or by executed test)

| Control | Evidence |
|---|---|
| Authentication on every business route | Live 401s on `/api/v1/documents`, `/search/history` etc.; route groups in bootstrap wrap documents/processing/graph/search/events/connectors in `Authenticate` |
| RBAC with real role→policy→permission chain, deny-wins | Migration 017 + [auth.go](apps/api/internal/middleware/auth.go) `loadPermissions`; live DB shows Super Admin 8 / Owner 7 / Standard 3; CI integration test proves a role-less user resolves zero permissions |
| Tenant isolation on read paths | Org threaded through all four retrievers, similarity, ranking, context, document CRUD, search history; two-org fixture proves scoped retrieval returns only caller's rows; RLS **not** enabled (defense-in-depth gap, see SEC-9) |
| JWT | golang-jwt/v5, HS256 allowlist, iss/aud/iat/nbf/exp enforced, no fallback secret, boot fails on empty/short secret; 8 negative tests pass |
| Rate limiting | Pre-auth IP-keyed fail-closed on login/refresh (10/min) and webhooks (120/min); authenticated per-user/org/endpoint fail-open with atomic Lua window (DEC-004) |
| Webhook ingress | HMAC secret from server-side `WEBHOOK_SECRET_<PROVIDER>` env (request-header secret vulnerability removed), replay window, idempotency keys; regression test proves caller-supplied secrets are ignored |
| SQL injection | Parameterized throughout; the one interpolation (metadata filter keys) was fixed and now binds keys as parameters |
| Secrets in git | gitleaks full-history scan clean; gitleaks job in CI |

### Critical / High security findings

**SEC-1 [VERIFIED] · CRITICAL — Fake Vault integration.** [`security/vault.go`](apps/api/internal/security/vault.go) `ReadSecret` returns a hardcoded map (`"db_password": "vault-secured-password"`, `"jwt_secret": "vault-secured-jwt-token"`). Any operator who wires `VAULT_ADDR`/`VAULT_TOKEN` believing secrets are externalized is running on fake values. **A stub that simulates a security control is worse than the control's absence.** Delete or implement against the real Vault HTTP API; until then the file must not exist.

**SEC-2 [VERIFIED] · CRITICAL — Plugin "sandbox" provides no isolation.** [`sandbox/limits.go`](apps/api/internal/plugin/sandbox/limits.go): `EnforceLimits` stores `MaxMemoryBytes` in a struct field and returns; no `Setrlimit`, no cgroups, no seccomp, no filesystem/network restriction. [`sandbox/process.go:40`](apps/api/internal/plugin/sandbox/process.go): plugins run as plain `exec.CommandContext` children with the **full privileges of the API process** — DB credentials, JWT secret, network. Manifest signature verification exists ([manifest/signature.go]) which is good, but a signed-but-malicious or compromised plugin owns the platform. G12's isolation claim is unmet.

**SEC-3 [VERIFIED] · HIGH — MCP endpoint authentication unproven.** The MCP server exposes tools that read memory, search, graph, workflows, and trust data over stdio and SSE ([interfaces/mcp/transport/](apps/api/internal/interfaces/mcp/transport)). The board found no org-scoping in tool-call paths sampled and no session→tenant binding in `server/session.go` (51 lines). Until every MCP tool call derives and enforces an org identity, MCP is a tenant-isolation bypass ring around the hardened HTTP layer. **[STATIC — needs a dedicated pen test]**

**SEC-4 [VERIFIED] · HIGH — Graph explorer endpoints are authenticated but not org-filtered internally.** `GetNodes`/`GetSubgraph`/`GetGraphDiff` Cypher lacks org predicates (the RAG *retriever* is filtered; the explorer is not). Any authenticated tenant can browse the whole graph. Known-remaining from the sprint; restated here as a blocker for multi-tenant pilots.

**SEC-5 [VERIFIED] · HIGH — No TLS anywhere in the stack.** `DB_SSLMODE=disable` default, no TLS on Neo4j/Redis clients, HTTP-only ingress config (the K8s ingress manifest has no TLS block). Acceptable in dev; must be an explicit deployment requirement.

**SEC-6 [STATIC] · MEDIUM — Prompt injection / RAG poisoning is unmitigated by design.** Retrieved chunks are concatenated into the prompt ([context_builder.go]) with no content sanitization, no instruction-boundary defense, no source-trust weighting. A poisoned ingested document can steer answers for the whole org. The trust layer's grounding audit (below) partially mitigates *hallucination* but not *injection* — a grounded-but-attacker-authored answer scores well.

**SEC-7 [VERIFIED] · MEDIUM — Governance can be bypassed by construction.** The PDP/PEP split ([intelligence/policy/](apps/api/internal/intelligence/policy)) is correct XACML shape, but enforcement points are opt-in calls; nothing forces agent/workflow execution paths through the PEP. Policy exists beside, not athwart, the execution paths.

**SEC-8 [VERIFIED] · MEDIUM — Audit/trust writes fail silently** (`_ = trustEngine.RecordReasoningTrace(...)`, `_ = repo.SaveHistory(...)`). Tamper-resistance requires at minimum failure logging and a metric; ideally an outbox.

**SEC-9 [RECOMMENDATION] · MEDIUM — No Postgres RLS.** All isolation is application-layer WHERE clauses. One missed clause in future code = silent leak. RLS on `documents`, `evidence`, `evidence_embeddings`, `search_history` with `app.current_org` would make misses fail closed.

**SEC-10 [VERIFIED] · LOW — CSRF/XSS surface:** API is Bearer-token (no cookie auth), so CSRF exposure is minimal; web client stores the token in `localStorage` (XSS-stealable — httpOnly cookie migration flagged to the login-flow work). Security headers middleware exists.

**Score: 6/10** — the core is genuinely hardened and *proven*; the simulated Vault, non-sandbox, and MCP/tenancy gaps prevent anything higher.

---

# 5. AI System Audit

**AI-1 [VERIFIED] — RAG pipeline (G-core) is real and instrumented.** Query analysis → hybrid retrieval (keyword/semantic/graph/metadata) → ranking (freshness-weighted, batched queries) → token-budgeted context with citation markers → GLM generation → confidence + evidence-first refusal below 0.35. Per-stage Prometheus histograms. Evidence-first refusal is a genuinely good product property.

**AI-2 [VERIFIED] — Trust layer (G9) is real in structure, real in mechanism, thin in validation.** `TrustEngine.AuditGrounding` performs LLM-adjudicated grounding of answer statements against retrieved chunks; sub-0.6 grounding prepends a hallucination warning and floors confidence at 0.1; reasoning traces are recorded per stage; provenance is persisted (migration `019_trust_layer.sql`, 158 lines). Caveats: the auditor is the **same model** that generated the answer (self-grading); zero adversarial test cases; telemetry stage labels are misused (`"connector"` records audit latency, `"graph"` records ranking latency — [answer_service.go:114,204]).

**AI-3 [VERIFIED] — Memory engine (G3) + learning engine (G10): substance with a severed feedback loop.** Consolidation, pattern extraction, reinforcement, and time-decay exist with a 261-line test suite that passes. **But** the event subscribers that would close the learning loop are no-ops: all four handlers in [events/subscriber.go](apps/api/internal/events/subscriber.go) log "reinforcing memory" / "learning from outcome" and `return nil`. **Adaptive learning currently adapts to nothing.** G10 is a library, not a loop.

**AI-4 [VERIFIED] — Graph intelligence (G7) contains fabricated algorithms.** `RunGDSLouvain` assigns communities via `id(n) % 5`. `RunGDSCentrality` computes degree (not centrality per its name) using `size((n)--())`, which **errors on Neo4j 5.26** — reproduced live by this board (`"A pattern expression should only be used…replace size() with COUNT {}"`). The compose file loads only APOC — the GDS plugin, which the function names reference, is not installed and is unavailable in community edition. Digital-twin features built on these metrics report **plausible-looking fabricated numbers or runtime errors.** This is the single most damaging credibility finding in the repository.

**AI-5 [VERIFIED] — Agent runtime (G4) and reasoning (G6) are real but LLM-decoupled.** Five registered agents execute through the orchestrator with memory recording; reasoning engine uses a `DefaultStrategyEvaluator` (heuristic, non-LLM) — deliberative structure without a deliberator. Fine as a foundation; must not be marketed as autonomous reasoning.

**AI-6 [VERIFIED] — Model abstraction is single-provider.** `providers.ModelProvider` interface exists (portability seam ✓), sole implementation GLM; embedding falls back to a **mock embedding provider when no API key is set** ([bootstrap.go:162]) — semantic search silently returns mock-vector results in unkeyed environments with no warning banner. Add a startup warning and a `/health` surface for provider mode.

**Score: 5.5/10** — a real RAG+trust core undermined by fabricated graph analytics and a disconnected learning loop.

---

# 6. PostgreSQL Audit

**PG-1 [VERIFIED] — Schema quality is above average for the stage.** 81 tables on a fresh install; UUID PKs throughout; `TIMESTAMPTZ`; consistent soft-delete (`deleted_at`); check constraints on document lifecycle states (the board hit `chk_documents_status` during fixture seeding — it works); FKs with `ON DELETE CASCADE` on join tables; JSONB for payloads/metadata with GIN indexes in `002_indexes.sql`.

**PG-2 [VERIFIED] · CRITICAL — Migration numbering has collided twice and one migration is broken.**
- Two `018_*` files (`018_learning_engine.sql`, `018_search_history_tenancy.sql`) and two `019_*` files (`019_governance_engine.sql`, `019_trust_layer.sql`) — created by parallel workstreams with no coordination. The runner sorts lexically ([migrations.go:48]) so ordering is *deterministic*, but the convention is broken and a future rename reorders history.
- **`020_performance_indices.sql` fails on a fresh database** — reproduced: `ERROR: relation "processing_deltas" does not exist`. The table exists in no migration. Every greenfield deployment halts at 020. The dev database only survives because the runner records applied versions and nobody has rebuilt it.

**PG-3 [VERIFIED] — Fresh-install proof exists for 001–019.** The board applied all migrations to a clean database twice (July 6 and July 7); 001–019 apply cleanly; CI now does this on every push with a Postgres 17 service container.

**PG-4 [STATIC] — Multi-tenancy model:** `org_id` on core tables with covering indexes (020 adds three org indexes — once it's fixed); no RLS (SEC-9); no partitioning. `search_history`, `events`, `audit_logs`, `reasoning_traces` are the hot append-only tables — BRIN-on-created_at (020's idea) is right, execution wrong.

**PG-5 [STATIC] — Transactions:** single-statement autocommit dominates; multi-step flows (task submit → execute → memory write) span transactions without sagas/outbox — crash windows exist between steps. Acceptable now; must be addressed with the outbox work (§11).

**Score: 6.5/10** (would be 8 with 020 fixed and collisions renumbered).

---

# 7. Neo4j Audit

**N-1 [VERIFIED] — Model:** `Entity` and `Document` labels, `SUPPORTED_BY` evidence edges with confidence/provenance properties, typed inter-entity relationships, uniqueness constraints on ids, indexes on `canonical_name`, `type`, `org_id`. Stable-ID generation now keys on real `org_id` (fixed July 6). Evidence-anchored edges (every relationship traceable to source text) is a genuinely strong design.

**N-2 [VERIFIED] · CRITICAL — Analytics are fake or broken** (full detail in AI-4): Louvain = modulo; centrality = degree *and* uses Neo4j-4 syntax that errors on the running 5.26 instance; GDS plugin not installed and impossible on community edition. Additionally `GetNodes` and explorer queries lack org filters (SEC-4).

**N-3 [STATIC] — Sync consistency:** dual-write (Postgres → Neo4j projection) with no outbox; a crash mid-`SyncEntities` leaves the graph behind Postgres with no reconciliation job. The projection-version scheme (`ProjectionVersion` with run IDs) is the right hook for a repair job that doesn't yet exist.

**N-4 [STATIC] — Temporal claims:** `GetTemporalTimeline` and `GetGraphDiff` exist; diff filters by timestamps on nodes. Adequate; not a bitemporal model.

**Score: 4.5/10** — sound modeling, discredited analytics.

---

# 8. Redis Audit

**R-1 [VERIFIED] — Uses:** rate-limit counters (atomic Lua, TTL-correct — fixed July 6), permission cache (60s TTL, key `perm:user:<id>`), webhook idempotency, cache repository.

**R-2 [VERIFIED] — Gaps:** [cache_repository.go](apps/api/internal/infrastructure/database/redis/cache_repository.go) sets keys **without TTL** (grep for TTL/Expire: zero hits) — unbounded growth under an eviction policy nobody has configured; no distributed locks (fine — nothing needs them yet); no pub/sub (the in-process bus should eventually move here or to a real broker); connection pooling via go-redis defaults (fine).

**Score: 6/10.**

---

# 9. API Audit

**API-1 [VERIFIED] — Inventory:** ~75 route registrations in bootstrap across auth, documents, processing, graph (16 endpoints), search, events, admin (users/providers/settings/audit), connectors (12), webhooks, memory, agents, workflows, trust, plugins, MCP.

**API-2 [VERIFIED] — Consistency:** uniform envelope (`response.JSON`/`response.Error` with code/message/details), resource-oriented paths, correct verb usage sampled, 401/403/404/429 semantics verified live. SSE exists for events (`/events/stream`) and MCP.

**API-3 [VERIFIED] · HIGH — OpenAPI is a 65-line stub** for a ~75-endpoint API. G13's contract claim fails. The Go/TS SDKs were therefore written **against code, not contract** — nothing pins them to the API; drift is guaranteed. Generate the spec from the router (or adopt huma/oapi-codegen) and make CI diff SDKs against it.

**API-4 [STATIC] — Gaps:** no pagination on list endpoints except documents' stubbed cursor variant; no idempotency keys on POSTs (webhooks have them; business POSTs don't); no `/api/v2` strategy beyond the path prefix; error model lacks machine-readable field-level validation errors.

**Score: 6/10.**

---

# 10. CLI Audit

**CLI-1 [VERIFIED] — Real surface:** 23 command files — auth (login/logout, keyring storage), config/profiles, doctor (deep health), status, version, completion, interactive shell, and full verb sets for memory, agents, workflows, graph twin, intelligence, events, trust, policy, plugins, MCP, production. Renderer supports table/JSON output; `root_test.go` passes.

**CLI-2 [VERIFIED] · HIGH — 25 stub commands ship the roadmap as UX.** [`stubs.go`](apps/cli/cmd/stubs.go) registers 25 commands (`ask`, `analyze`, `ingest`, `sync`, …) whose implementation is `fmt.Printf("…will be activated in a subsequent G-phase")`. A quarter-plus of the CLI's discoverable surface is a brochure. For an enterprise evaluator running `--help`, this reads as either vaporware or noise. Hide behind a `--preview` flag or delete.

**CLI-3 [STATIC] —** Keyring-based credential storage (`zalando/go-keyring`) is the right call; flags and help text sampled are consistent; shell mode exists with readline.

**Score: 6.5/10.**

---

# 11. Event System Audit

**E-1 [VERIFIED] — Present and tested:** CloudEvents-shaped envelope (specversion/id/source/type/time + org), 4-channel prioritized in-process bus, retry with exponential backoff + jitter, DLQ path (retry-exhaustion test passes, race-clean after board fix), Postgres event store + projections + replay + correlation/causation trace endpoints (`/events/trace/{correlation_id}`), trigger routing.

**E-2 [VERIFIED] · CRITICAL (architectural) — No transactional outbox; at-most-once by design.** `Publish` writes to an in-memory channel; if the process dies, buffered events vanish; if the channel fills (1000), publishers **block** — a slow subscriber can stall HTTP handlers. Priority routing by 5-char string prefix (A-2) is brittle. The event *store* exists but the bus doesn't read from it — store and bus are parallel systems rather than one durable pipeline.

**E-3 [VERIFIED] — Subscriber substance:** the memory/learning subscribers are no-ops (AI-3). The ENS is a nervous system whose motor neurons are not attached to muscles.

**Score: 4.5/10.**

---

# 12. Workflow Audit

**W-1 [VERIFIED] —** Versioned workflow definitions (migration 013), DAG execution with dependency resolution, parallel step scheduling, human approval gates (`ApproveStep`), `CancelRun`, `ResumeRun`, timeline; engine test passes race-clean.

**W-2 [STATIC] — Risks:** execution is in-process goroutines (`executeRun`/`executeStep`) — a restart orphans in-flight runs with no recovery scan on boot; no deadlock detection for cyclic definitions beyond what dependency resolution implies (needs an explicit cycle check at definition-save time); no per-step timeout distinct from the global context; retries exist per-step but without persisted attempt counts sampled.

**Score: 5.5/10.**

---

# 13. Observability Audit

**O-1 [VERIFIED] —** Prometheus `/metrics` live-verified serving `company_brain_http_*` (by chi route pattern — cardinality-safe), RAG stage histograms, RAG outcome counters, event-bus queue-depth gauges (5s sampling), webhook result counters. OTel tracing init with OTLP exporter (no-op unless endpoint set). Structured slog JSON logging. Health: live/ready public, deep behind `system:manage`. Grafana dashboard JSON + prometheus.yml in `infra/monitoring` **[STATIC — not loaded/validated]**.

**O-2 — Gaps:** no alerting rules; no SLOs; traces don't yet span the RAG stages (init exists, spans don't); trust telemetry mislabels stages (AI-2); no runtime profiling endpoints (pprof) exposed; audit-log completeness across G4–G14 surfaces unverified.

**Score: 6/10.**

---

# 14. Plugin Audit

**P-1 [VERIFIED] — Real:** manifest schema + validation + **signature verification**, permission model, registry/loader/installer/manager lifecycle, JSON-RPC over stdio to subprocess, crash watcher, telemetry, tests pass.

**P-2 [VERIFIED] · CRITICAL — Not a sandbox** (SEC-2). No memory/CPU/file/network limits enforced; child inherits full process environment (secrets). The `ResourceLimits` API is honest scaffolding (`// Stubs for cross-platform…rlimits`) but the *platform claim* is isolation. Minimum path: `SysProcAttr` + `Setrlimit` on Linux, scrubbed env allowlist, working-dir jail; real path: gVisor/firecracker or WASM runtime for untrusted plugins.

**Score: 4/10** — good lifecycle plumbing, absent security boundary.

---

# 15. MCP Audit

**M-1 [VERIFIED] —** JSON-RPC 2.0 envelope correct; `initialize` returns `protocolVersion` + capabilities; tools/resources/prompts registries; stdio and SSE transports; 9 tool modules (search, graph, memory, planning, reasoning, workflow, events, trust, report); server test suite passes.

**M-2 — Gaps [STATIC]:** protocol version pinned — compatibility with current MCP spec revisions untested against a real Claude Desktop client; tool JSON schemas are hand-rolled (no validation that they match actual handler params); **no tenant identity binding on tool execution** (SEC-3 — the security finding dominates); no rate limiting on the SSE transport.

**Score: 5.5/10** — credible spec skeleton; unproven against real clients and unsafe for multi-tenant use.

---

# 16. Kubernetes Audit

**K-1 [VERIFIED] · CRITICAL — The manifests do not match the application and cannot have been tested.**
- [deployment-api.yaml](infra/k8s/deployment-api.yaml): `containerPort: 3000`, probes hit `:3000/health/ready` — the API listens on **8080** and health lives at **`/api/v1/health/*`**. Result on any cluster: **CrashLoopBackOff**.
- `replicas: 3` — unsafe with the in-process event bus/worker architecture (E-2): three replicas = three split brains for events, schedulers, and memory workers.
- Image `brainersos/api:v1.0.0` — no pipeline builds or pushes this tag (prod.yml builds `:latest` from the **dev** Dockerfile and pushes nowhere).
- No `securityContext` (runAsNonRoot, readOnlyRootFilesystem, drop capabilities), no ServiceAccount/RBAC, no secret mounting strategy (the app reads env; no `envFrom` a Secret).
- Positives: PDB, HPA, NetworkPolicy, namespace manifests exist **[STATIC]** — the right file inventory, wrong contents.

**Score: 2.5/10** — aspirational artifacts presented as production readiness.

---

# 17. DevOps Audit

**D-1 [VERIFIED] — The good pipeline:** [ci.yml](.github/workflows/ci.yml) is honest and green-by-construction: gitleaks (full history), gofmt gate, vet, build (api+cli), `go test -race` with a Postgres 17 service container running all migrations + tenancy/RBAC integration tests, frontend `tsc --noEmit` + `next build` (verified passing locally), prod-image build job. The production Dockerfile is real: multi-stage, static binary, non-root, healthcheck, migrations shipped, 56.5MB **[VERIFIED — built and inspected]**.

**D-2 [VERIFIED] · CRITICAL — The "Production Hardening Pipeline" is inoperable and partially fake:** [prod.yml](.github/workflows/prod.yml) pins **Go 1.21** (workspace requires ≥1.25 → immediate failure), builds the **dev** Dockerfile (not `Dockerfile.prod`), "signs" the image with an `echo` statement, and contains **no deploy, no push, no environment** — while Trivy/Syft steps lend it the *appearance* of a supply-chain pipeline. Delete or make real; its current state is negative value (it will sit red on every push, training the team to ignore CI).

**D-3 [VERIFIED] — DR/backup:** `docs/operations/DISASTER_RECOVERY.md` is **32 lines**; no backup automation, no restore verification, no RPO/RTO, data in docker volumes + local `storage/` directory. DR posture: none.

**Score: 4.5/10** (ci.yml and Dockerfile.prod carry it).

---

# 18. Performance Audit

**PF-1 [VERIFIED] — Fixed hot-path issues:** RAG N+1s removed (batched `ANY($1)` lookups); per-request permission query now Redis-cached (60s).

**PF-2 [STATIC/VERIFIED] — Remaining:** keyword retrieval uses `ILIKE '%q%'` (unindexable seq scan; needs `pg_trgm` GIN or tsvector); cosine similarity via SQL function over all embeddings (no pgvector, no ANN index — linear scan per query; the honest ceiling is ~10⁴–10⁵ chunks); unbounded task/workflow goroutines (Q-3); event channels block publishers when full; repository benchmarks exist (`repositories_benchmark_test.go`) but no baseline recorded; k6 load script exists but targets a placeholder host without auth → currently unrunnable **[VERIFIED]**.

**Score: 5/10.**

---

# 19. Testing Audit

**T-1 [VERIFIED] — State:** 26 test files / ~180 non-test Go files in the API. Full suite passes with `-race` across 21 packages (board-executed). CI runs migrations + integration tests against real Postgres per push. Coverage concentration: security (JWT 8 tests, middleware 6, webhooks 7, tenancy/RBAC integration 3), events, memory/learning (261-line suite), MCP server, plugin, policy, trust, workflow, orchestrator.

**T-2 — Gaps:** zero tests for HTTP handlers as units; zero for connectors' 9 provider adapters; zero adversarial tests for grounding/prompt-injection; zero Neo4j integration tests (which is *why* AI-4's broken Cypher shipped); no property-based, chaos, or real load tests; two of the board's own July-6 fixes (races) were in *test* code, showing tests themselves hadn't been run with `-race` before CI enforced it.

**Score: 5.5/10.**

---

# 20. Documentation Audit

**[VERIFIED]** 33 specs in `docs/specs`, 13 architecture docs, decision log with 4 real ADRs (DEC-001…004), runbook (dev only), README. New: `openapi.yaml` (65-line stub — API-3), `DX_GUIDE.md` (34 lines), `DISASTER_RECOVERY.md` (32 lines). The old strength (deep specs) has not extended to G9–G15: MCP, plugin, governance, SDK docs are absent or skeletal. Docs also **overstate reality** wherever the simulated layer is described — the most dangerous doc defect for diligence.

**Score: 6/10.**

---

# 21. Technical Debt Audit

| Severity | Item | Ref |
|---|---|---|
| **Critical** | Simulated security/production artifacts (Vault stub, fake signing, untested K8s) presented as capabilities | SEC-1, D-2, K-1 |
| **Critical** | Fake/broken graph algorithms | AI-4 |
| **Critical** | Migration 020 broken on fresh installs; 018/019 numbering collisions | PG-2 |
| **Critical** | G9–G15 entirely uncommitted (46 entries, no review/CI/tag) | S-4 |
| **Major** | In-process bus/workers → single-replica ceiling; no outbox | E-2, A-2 |
| **Major** | Plugin sandbox limits stubbed | SEC-2/P-2 |
| **Major** | MCP tenant binding absent | SEC-3 |
| **Major** | OpenAPI stub + unpinned SDKs; duplicate Go SDK surfaces | API-3, S-3 |
| **Moderate** | Graph explorer org-filtering; no RLS; silent audit-write failures | SEC-4/8/9 |
| **Moderate** | 25 CLI stubs; empty scaffold dirs; duplicate webhook package | CLI-2, S-2 |
| **Moderate** | Cache keys without TTL; ILIKE retrieval; no pgvector | R-2, PF-2 |
| **Minor** | Magic-number product policy; bootstrap god-function; telemetry label misuse | Q-5/6, AI-2 |

---

# 22. Roadmap Verification (G1–G15)

| Phase | Claim | Board verdict | Evidence |
|---|---|---|---|
| G1 Platform Foundation | ✅ | **Implemented correctly** (post-hardening) | §1, §4 verified core |
| G2 CLI Foundation | ✅ | **Partial** — real core, 25 stub commands inflate surface | CLI-1/2 |
| G3 Memory Engine | ✅ | **Implemented** — layers, decay, workers, tests | AI-3 |
| G4 Agent Runtime | ✅ | **Implemented** with caveats — unbounded goroutines, heuristic-only agents | AI-5, Q-3 |
| G5 Workflow Engine | ✅ | **Implemented** — DAG/approval/cancel/resume; no crash recovery | §12 |
| G6 Reasoning & Planning | ✅ | **Partial** — deliberative structure, default heuristic evaluator, no LLM in the loop | AI-5 |
| G7 Digital Twin / Graph Intelligence | ✅ | **Incorrect — needs redesign.** Louvain fabricated, centrality broken on the running Neo4j, GDS unavailable | AI-4 (live-reproduced) |
| G8 Enterprise Nervous System | ✅ | **Partial** — bus/store/DLQ/replay real; in-process only; store↔bus disconnected | §11 |
| G9 Trust Layer | ✅ | **Implemented (thin)** — grounding/provenance/traces real; self-grading, unvalidated | AI-2 |
| G10 Adaptive Learning | ✅ | **Partial — loop severed.** Engine real + tested; event subscribers are no-ops | AI-3 |
| G11 MCP Server | ✅ | **Implemented (unproven)** — spec-shaped, tested internally; no real-client validation; no tenancy | §15, SEC-3 |
| G12 Plugin Platform | ✅ | **Partial — isolation claim unmet.** Lifecycle/signing real; sandbox is not a sandbox | §14 |
| G13 SDK & OpenAPI | ✅ | **Partial** — SDKs exist; OpenAPI is a 65-line stub; contract untethered | API-3 |
| G14 Governance Engine | ✅ | **Partial** — PDP/PEP/PAP real; enforcement not mandatory in execution paths | SEC-7 |
| G15 Production Hardening | ✅ | **Incorrect — largely simulated.** Broken pipeline, fake signing, fake Vault, untested K8s, broken migration 020, 32-line DR doc | SEC-1, D-2/3, K-1, PG-2 |

**Summary: 4 correct · 8 partial · 2 incorrect/needs-redesign (G7, G15) · 0 missing outright.**

---

# 23. Missing Enterprise Features

Absent entirely (no code found): **OIDC/SSO/SAML · SCIM · audit export · tenant billing/usage metering · license management · feature flags (spec exists, no implementation) · OPA/policy-as-code integration · cost observability · vector-DB abstraction (pgvector or external) · multi-model routing · inference gateway · prompt registry/versioning beyond a string constant · evaluation framework/AI benchmarking (BENCHMARKS.md belonged to the removed graphify) · data lineage/catalog · backup orchestration · blue-green/canary/progressive delivery · chaos engineering · multi-region anything · GPU scheduling.**

Present in stub/name-only form (worse than absent — they mislead): Vault integration, image signing, K8s production posture, disaster recovery, load testing.

Compliance posture: SOC 2 ~25% (audit tables + RBAC + CI evidence exist; monitoring/alerting/IR/process absent) · ISO 27001 ~10% · GDPR ~35% (soft-delete + org model; no DSR endpoints/retention) · HIPAA not started.

---

# 24. Action Plan

### Critical — before any external exposure (≈2–3 engineer-weeks total)

| # | Problem | Impact | Evidence | Fix | Effort | Risk | Benefit |
|---|---|---|---|---|---|---|---|
| C1 | Fake Vault client | Operators believe secrets are externalized; they are hardcoded fakes | vault.go [VERIFIED] | Delete file (or implement real Vault KV v2 client); document env-var secret posture honestly | 0.5–2d | Low | Removes a security illusion |
| C2 | Fabricated/broken graph algorithms | Product reports fabricated analytics; centrality errors at runtime on Neo4j 5 | neo4j_repository.go:922/950; live repro | Implement real degree/PageRank in Go over exported edges (or add real GDS via Enterprise/AuraDS); fix `COUNT{}` syntax; add Neo4j integration test | 3–5d | Med | Restores the credibility of the twin |
| C3 | Migration 020 broken; 018/019 collisions | Every fresh install fails; ordering fragility | PG-2, live repro | Renumber to strict sequence (018→021 unique), create `processing_deltas` or drop its index, add CI fresh-install gate (exists — make it include new files) | 0.5d | Low | Greenfield deploys work |
| C4 | K8s manifests untested/wrong | CrashLoop on first real deploy; false readiness signal | K-1 | Fix ports/probe paths, add securityContext + Secret wiring, set replicas=1 until E-2 solved, kind-based smoke test in CI | 1–2d | Low | Manifests become deployable truth |
| C5 | prod.yml inoperable + fake signing | Red pipeline noise; fake supply-chain claims | D-2 | Go 1.25, build Dockerfile.prod, real cosign keyless or delete the step, add registry push + environment | 1d | Low | Honest release path |
| C6 | Plugin sandbox = no isolation | Any plugin owns the platform | SEC-2 | Short-term: rlimits + env-scrub + workdir jail + disable third-party installs; document trust model | 2–4d | Med | Real boundary or honest restriction |
| C7 | MCP lacks tenant binding | Bypass ring around hardened HTTP tenancy | SEC-3 | Bind session→org at initialize (token exchange), thread orgID through every tool; deny by default | 2–3d | Med | MCP safe to expose |
| C8 | G9–G15 uncommitted | No review/CI/rollback for the largest feature batch | S-4 | Split into per-phase commits, run full CI, tag per phase | 1–2d | Low | Restores process integrity |

### High Priority (next 2–4 weeks)

1. **Transactional outbox** feeding the bus from the existing event store; single consumer group semantics → unlocks replicas >1 (E-2). *3–5d.*
2. **Wire the learning loop** — implement the four no-op subscribers against the real reinforcement/consolidation APIs (AI-3). *2–3d.*
3. **Org-filter graph explorer + Postgres RLS** as defense-in-depth (SEC-4/9). *2–3d.*
4. **Real OpenAPI** generated from the router; CI drift-check against both SDKs; delete the duplicate CLI SDK (API-3, S-3). *3d.*
5. **pgvector migration** + `pg_trgm` for keyword retrieval (PF-2). *2–3d.*
6. **Alerting rules + SLOs** on the existing metrics; RAG spans on the existing OTel init (O-2). *2d.*
7. **Backup automation + restore drill**; make the DR doc match tested reality (D-3). *2d.*

### Medium Priority

Governance PEP made mandatory in agent/workflow execution paths (SEC-7) · bounded worker pools for tasks/steps (Q-3) · silent audit-write failures → logged + metriced (SEC-8) · TTLs on cache repository (R-2) · CLI stubs behind `--preview` (CLI-2) · delete dead dirs + duplicate webhook package (S-2) · adversarial grounding test-set + second-model auditing (AI-2) · pagination + idempotency keys on business POSTs (API-4) · workflow crash-recovery scan on boot (W-2) · config-externalize ranking weights/thresholds (Q-5).

### Low / Future

OIDC/SSO → SCIM → usage metering → billing (in that order, driven by first enterprise customer) · multi-model routing behind the existing provider interface · prompt registry · evaluation harness for RAG quality regression · kind/chaos testing · blue-green via the (fixed) K8s base · split bootstrap into composition modules · bitemporal graph if the twin roadmap demands it.

---

# Final Verdict

**GO WITH CONDITIONS.**

The board's one-paragraph synthesis: **BrainersOS has a verified, hardened, well-architected core that is two honest weeks away from pilot-grade — and a newest layer whose worst habit is simulating capabilities instead of scoping them.** The RAG platform, connector framework, security layer, workflow engine, and MCP/governance/learning scaffolds are real engineering, proven by executed tests and live verification. But G7's fabricated analytics, G15's fake Vault/signing/K8s theater, a migration that breaks every fresh install, and a plugin "sandbox" that isn't one would each individually fail an enterprise security review; together they form a credibility debt that compounds faster than technical debt. The remediation is neither large nor risky — C1 through C8 total two to three engineer-weeks — but it is **non-negotiable and must precede** any enterprise pilot, any investor technical diligence, and any public claim that phases G7, G12, or G15 are complete. Fix the simulated layer, commit the real one, wire the learning loop, and this codebase earns the name it carries.

**Conditions for full GO:** all eight Critical items closed with evidence (CI-verifiable where possible), G9–G15 committed and tagged, and a re-audit of §4 (Security) and §16 (Kubernetes) against a real cluster deploy.

---

*All findings marked [VERIFIED] were reproduced by the board via executed builds, tests (`go test -race`, 21 packages), live database/graph queries, container builds, and fresh-database migration runs on 2026-07-06/07. Findings marked [STATIC] rest on direct code reading without execution. The three explicit assumptions in this report: (1) the dev docker-compose environment mirrors intended production topology; (2) no external infrastructure exists beyond this repository; (3) the uncommitted working tree represents the G9–G15 deliverables referenced in the audit request.*
