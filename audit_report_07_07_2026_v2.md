# BrainersOS — Complete Engineering Audit (Second Pass)

**Report:** `audit_report_07_07_2026_v2.md`
**Date:** 2026-07-07
**Auditor:** Engineering Review Board — CTO · Chief Software Architect · Principal Engineers (Go, Distributed Systems, AI Systems, Security, SRE, Platform, Database, DevOps, Kubernetes, Neo4j, PostgreSQL, Product, QA, Performance, API Design, Developer-Tooling UX, Enterprise Architecture)
**Scope:** Entire repository at `main` @ `51d1c1c` (clean working tree), including the H1–H5 hardening sprint that post-dates the first audit report (`audit_report_07_07_2026.md`).
**Method:** Every finding is tagged **[VERIFIED]** (executed/reproduced by the board — built, migrated a fresh DB, ran the race suite), **[STATIC]** (read directly, not executed), or **[ASSUMPTION]** (explicitly labelled). This report deliberately re-checks the eight "Critical" findings from the first audit to confirm which were genuinely remediated and which persist, and it surfaces **new** findings the first pass did not catch.

> **Relationship to the prior report.** The first audit (`audit_report_07_07_2026.md`) reviewed an uncommitted G9–G15 tree and issued *GO WITH CONDITIONS* with eight Criticals. The hardening sprint (commits `bf2475f` → `51d1c1c`, tags H1.1–H5.7) was executed in response. This report confirms that **most of the first report's Criticals are genuinely fixed**, and it identifies **three new unauthenticated control-plane surfaces** plus a **red test package** that the first report did not have visibility into.

---

## Table of Contents

- [Executive Summary](#executive-summary)
- [Scorecard](#scorecard)
- [Verification of Prior-Audit Criticals](#verification-of-prior-audit-criticals)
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
- [22. Roadmap Verification (G1–G15 + H1–H5)](#22-roadmap-verification-g1g15--h1h5)
- [23. Missing Enterprise Features](#23-missing-enterprise-features)
- [24. Action Plan](#24-action-plan)
- [Final Verdict](#final-verdict)
- [Remediation Log (post-audit)](#remediation-log-post-audit)

---

# Remediation Log (post-audit)

All Critical, High, and Medium findings from this report were fixed and re-verified against `main` with a fresh `pgvector:pg17` DB (migrations `001`→`030`), `go build`/`go vet` clean, and `go test -race` **green across the whole API module (zero failures, including the previously-red `trust` package)**, plus CLI and Go SDK green.

| Finding | Fix | Verification |
|---|---|---|
| **C1 — unauthenticated `/mcp`, `/plugins`, `/governance/policies`** | Wrapped all three in `authMiddleware.Authenticate`; plugins + governance additionally gated by `RequirePermission("system","manage")`. MCP SSE/RPC now derive org/user from the authenticated `RequestContext` (new `identity(r)` helper) and 401 without it; stdio tenant is env-configurable, not a magic hardcode. Installer hardened against path traversal (base-name + containment + regular-file checks). | Router read; build/vet clean; MCP transport returns 401 unauthenticated |
| **C2 — trust package red at HEAD** | `GetConflicts` scans `resolution_notes`/`resolved_by` through `sql.NullString`; grounding heuristic now divides by *significant* words so a supported answer scores as grounded; `testDB` now `t.Fatal`s (not skips) when `TEST_PG_DSN` is set, so CI can't mask a red suite. | `go test -race ./internal/trust/` → ok |
| **H3 — RLS defined but never engaged** | Pool `BeforeAcquire` sets `app.current_org` from a context-carried org (`postgres.WithOrgID`) and `AfterRelease` clears it, gated by `DB_RLS_ENFORCE`. Org threaded into the request path (auth middleware) and the worker path (migration `029` adds `org_id` to `processing_jobs`; pipeline sets it before RLS reads). `secret.example.yaml` enables it in prod under `brainers_app`. | New `TestRLS_PoolSetsOrgFromContext` proves context→GUC through the pool; existing RLS policy test still green |
| **M4 — served OpenAPI stub** | `/openapi.json` now serves the real contract via embedded `apidocs/openapi.yaml` (kept byte-identical to `docs/openapi.yaml` by a drift test), converted to JSON by the kin-openapi loader. | New `apidocs` tests: embedded==repo, served JSON is full spec |
| **M5 — DLQ double-booking** | `DeliverSync` no longer writes the DLQ; the dispatcher moves an event to the DLQ **once**, only when its retry budget is exhausted. Migration `030` adds a unique index on `event_dlq(event_id)` and both writers use `ON CONFLICT DO NOTHING`. | events + integration packages green |
| **M6 — partial metering** | Added `document_ingest`, `agent_run`, `workflow_run`, `connector_sync` metrics, wired via `SetMeter` on the ingestion service, orchestrator, workflow engine, and sync engine. | build green; metering records on each path |
| **M7 — `uuid.MustParse` on request data** | Event publish/replay and graph health now take the org from the authenticated identity (`orgUUIDFromRequest`) and 401 when absent — removing both the panic-on-bad-input and the tenant-spoofing default. Detached the processing-trigger goroutine from the request context (`context.WithoutCancel`). | build/vet clean; handlers return 401 without identity |

**Rollout note:** `DB_RLS_ENFORCE` defaults to `false` so no existing deployment changes behavior on upgrade; enabling it requires connecting as the non-superuser `brainers_app` role (already the K8s secret default). Everything else is active by default.

---

# Executive Summary

BrainersOS is a Go modular monolith (**~30,660 non-test LOC** across `apps/api`, `apps/cli`, and the Go packages; **58 test files**; **28 Postgres migrations**; a Neo4j knowledge graph; Redis; a Next.js frontend; a Cobra CLI with 22 command files; an MCP server; a WASM plugin platform; Go/TS SDKs; **10 Kubernetes manifests**; Prometheus/Grafana monitoring). The codebase has been through a substantial **hardening sprint (H1–H5)** since the first audit, and the board's headline judgment is that **the sprint was real and largely effective** — but it introduced a class of regression the first report could not see, and it left one subsystem's test suite red.

**What changed for the better (all [VERIFIED] this pass):**

- The **fake Vault client is gone**; a CI gate (`Simulated Capability Gate`) now fails the build if hardcoded-secret markers reappear.
- **Graph algorithms are now real**: PageRank via power iteration, exact Brandes betweenness, and label-propagation communities computed in Go over an exported subgraph, with property-based tests asserting a bridge node dominates betweenness and PageRank sums to 1.0. The old `id(n) % 5` "Louvain" and the Neo4j-4 `size((n)--())` centrality that errored on 5.x are **both removed**.
- The **plugin sandbox now has a genuine WASM runtime** (`wazero`) with a memory-page ceiling and a call timeout — true untrusted-code isolation, not a labelled no-op.
- A **transactional outbox** (`event_outbox`) with Postgres advisory-lock leader election, poison-row handling, and bounded retries replaces the fire-and-forget bus for durable delivery.
- **All 28 migrations apply cleanly on a fresh database in order** — the first report's "migration 020 fails on a fresh DB" is fixed (reproduced clean by the board).
- The **Kubernetes API deployment now uses containerPort 8080 and `/api/v1/health/{ready,live}` probes** — the "would CrashLoop on deploy" finding is fixed. The pod runs `runAsNonRoot`, `readOnlyRootFilesystem`, `allowPrivilegeEscalation: false`, with CPU/memory requests and limits.
- The **release pipeline is on Go 1.25 with real keyless Cosign signing, Trivy blocking scan, and SBOM attestation** — the "echo-simulated signing / unbuildable Go 1.21" finding is fixed.
- **TLS is enforced in config** outside development (Postgres `sslmode=disable` and cleartext `bolt://` are rejected at boot), with a matching K8s manifest lint in CI.
- **OIDC/SSO login and SCIM 2.0 provisioning, per-org usage metering, GDPR DSR endpoints, feature flags, distributed tracing, Prometheus alert rules, and a k6+chaos harness** all exist as real code with tests or CI gates.

**What is still wrong — and what is newly wrong (the reason this is not an unconditional GO):**

1. **[CRITICAL — NEW] Three control-plane route groups are mounted with no authentication at all.** `/api/v1/mcp/*`, `/api/v1/plugins/*`, and `/api/v1/governance/policies/*` are registered outside every `authMiddleware.Authenticate` group in [bootstrap.go](apps/api/internal/bootstrap/bootstrap.go), and their handlers perform no self-authentication. Consequences, all [VERIFIED] by reading the router and handlers:
   - **Unauthenticated plugin installation from an attacker-supplied path.** `POST /api/v1/plugins/install` decodes `{"path": …}` and calls `Installer.Install(req.Path)` with no identity check. Uninstall/enable/disable are equally open.
   - **Unauthenticated governance policy CRUD.** `POST /api/v1/governance/policies` (`CreatePolicy`) and `GET /` are open — the control plane that is supposed to *enforce* governance can be rewritten by an anonymous caller. This is a textbook governance bypass.
   - **Unauthenticated MCP tool execution pinned to a hardcoded tenant.** The SSE and RPC transports set `orgID = 00000000-…-0001`, `userID = …-0002` for every caller ([sse.go:49,138](apps/api/internal/interfaces/mcp/transport/sse.go)). Any unauthenticated client can drive MCP tools as a fixed org — a confused-deputy and cross-tenant exposure.

2. **[CRITICAL — NEW] The `trust` package test suite is red at HEAD.** Running `go test -race` with a live, freshly-migrated Postgres, two tests fail deterministically ([VERIFIED, reproduced twice]): `TestTrustEngine_GroundingAuditAndAlerts` expects a grounding score of 1.0 but the nil-AI heuristic fallback returns 0.0, and `TestTrustEngine_ConflictDetection` crashes with `cannot scan NULL into *string` (dest[11] = `resolution_notes`) in `GetConflicts`. These pass locally only because `testDB` **skips** when `TEST_PG_DSN` is unset — the exact condition under which the first report saw "green." The `GetConflicts` NULL-scan is a genuine correctness bug that fails any conflict listing once an unresolved conflict exists.

3. **[HIGH] Postgres Row-Level Security is defined but never engaged at runtime.** Migration `023` enables `FORCE ROW LEVEL SECURITY` on four tables with policies keyed on `current_setting('app.current_org')`, and creates a non-superuser `brainers_app` role. But **no application code ever sets that GUC** — the pool ([postgres.go](apps/api/internal/infrastructure/database/postgres/postgres.go)) has no `AfterConnect` hook, and `grep` finds `SET app.current_org` only in the integration *test*. Therefore: if the app connects as `brainers_app`, every query on the RLS tables returns zero rows and inserts fail the `WITH CHECK`; if it connects as the default `postgres` superuser (the docker-compose default), RLS is bypassed entirely. Either way the advertised defense-in-depth is inert; tenant isolation rests solely on hand-written `WHERE org_id = $1`.

4. **[MEDIUM] The served `/api/v1/openapi.json` is a three-line hardcoded stub** while the real 499-line spec lives in `docs/openapi.yaml`. Clients and SDK generators that pull from the live endpoint get nothing. (The drift *test* validates the file, not the served document.)

5. **[MEDIUM] Outbox delivery double-books failures to the DLQ.** `DeliverSync` writes a failing event to `event_dlq` **and** returns the error, after which the dispatcher increments `attempts` and retries — so a transiently failing subscriber is DLQ'd on *every* attempt, producing duplicate DLQ rows and defeating the retry budget.

6. **[MEDIUM] Metering is partial.** Only the RAG answer path records usage (`rag_query`, `llm_tokens`); document ingestion, agent runs, workflow executions, and connector syncs are unmetered, so any consumption-based billing under-charges.

### Overall Recommendation: **GO WITH CONDITIONS**

The hardened core is now materially stronger than at the first audit and justifies a controlled pilot. The board **blocks** any internet-facing deployment, enterprise pilot, or Series A technical-diligence exposure until the **two new Criticals** (unauthenticated control-plane surfaces; red trust suite) and the **RLS wiring** are remediated. Estimated effort for all Critical + the RLS High: **1.5–2.5 engineer-weeks**. None of the Criticals are architectural; they are wiring and gating defects on top of genuinely-built subsystems.

---

# Scorecard

All scores 0–10. Weights reflect enterprise-launch relevance. Deltas are versus the first audit.

| # | Category | Score | Δ | Weight | Basis |
|---|----------|-------|----|--------|-------|
| 1 | Architecture | **7.5** | +0.5 | 10% | Clean bounded contexts, real hexagonal layering; in-process bus still caps topology (§2) |
| 2 | Production readiness | **6.0** | +1.0 | 12% | Prod image, K8s ports/probes/securityContext, real signing pipeline fixed (§16,§17) |
| 3 | Security | **5.5** | −0.5 | 14% | Core hardened (JWT, RBAC, TLS-enforce), but **3 unauthenticated control planes** (§4) |
| 4 | Scalability | **5.5** | +1.5 | 8% | Outbox + advisory-lock leader election + HPA enable multi-replica (§11,§16) |
| 5 | Reliability | **6.0** | +1.5 | 8% | Durable outbox, crash recovery, tested backup/restore; DLQ double-book bug (§11,§17) |
| 6 | Maintainability | **7.0** | +1.0 | 8% | Consistent idiom, committed & CI-gated; one god-file (neo4j_repository 1,145 LOC) (§3) |
| 7 | Developer experience | **7.0** | +0.5 | 6% | Preview-gated CLI, doctor/completion, SDKs; served OpenAPI is a stub (§10,§9) |
| 8 | Testing | **5.5** | 0.0 | 10% | Race-clean **except trust package red at HEAD**; thin AI/http coverage (§19) |
| 9 | Observability | **7.0** | +1.0 | 6% | Real Prometheus + OTel tracing + alert rules + SLOs + runbook (§13) |
| 10 | AI readiness | **6.5** | +1.0 | 10% | Real RAG, real graph algos, multi-model failover, mock-embed prod hard-exit; grounding heuristic weak (§5) |
| 11 | Enterprise readiness | **5.5** | +1.5 | 6% | OIDC/SCIM/metering/GDPR/DR now present; no OPA, no vault, no data lineage (§23) |
| 12 | Commercial readiness | **4.5** | +1.0 | 2% | Metering + usage export exist; billing/licensing/tenant-onboarding absent (§23) |
| | **Weighted overall** | **6.1 / 10** | +0.7 | 100% | |

### Maturity Estimates

| Dimension | Estimate | Δ |
|---|---|---|
| Production readiness | **~62%** | +7 |
| Enterprise readiness | **~55%** | +15 |
| Technical debt (share needing rework) | **~16%** | −4 |
| Maintainability | **~70%** | +5 |
| Security maturity | **~58%** | −2 (new open surfaces) |
| AI maturity | **~62%** | +12 |
| Operational maturity | **~55%** | +20 |
| Developer experience | **~70%** | +5 |

---

# Verification of Prior-Audit Criticals

The first report listed eight Critical/simulated-layer findings. This pass re-checked each against `main @ 51d1c1c`.

| # | First-audit Critical | Status now | Evidence [VERIFIED] |
|---|----------------------|-----------|---------------------|
| C1 | Vault client returns hardcoded fake secrets | **FIXED** | `apps/api/internal/security/vault.go` no longer exists; CI `Simulated Capability Gate` greps for `vault-secured-` markers in non-test Go and fails the build |
| C2 | "Louvain community detection" is `id(n) % 5` | **FIXED** | `algorithms.go` implements label-propagation; comment + test at `algorithms_test.go:61` explicitly reference removing the `id % 5` fabrication; property test asserts community structure |
| C3 | Centrality Cypher errors on Neo4j 5.26 (`size((n)--())`) | **FIXED** | Graph metrics now computed in Go (PageRank power iteration + Brandes) and written to Postgres `graph_metrics`; the Neo4j-4 syntax is gone (`neo4j_repository.go:1005–1008` documents the replacement) |
| C4 | Plugin sandbox enforces no resource limits | **MOSTLY FIXED** | New `wasm.go` (`wazero`) enforces a memory-page ceiling + call timeout with no host imports; the *process* sandbox's `EnforceLimits` records limits and relies on an OS ulimit wrapper + RSS watchdog in `process.go` (weaker but no longer a pure no-op) |
| C5 | Prod pipeline can't run (Go 1.21, echo-signing, no deploy) | **FIXED (build/sign); deploy still absent** | `prod.yml` uses Go 1.25, real `cosign sign`/`attest`, Trivy blocking scan, SBOM; **no deploy/rollout step** remains (acceptable for tag-build pipeline, but there is no CD) |
| C6 | K8s manifests CrashLoop (port 3000; probe paths) | **FIXED** | `deployment-api.yaml`: `containerPort: 8080`, probes `/api/v1/health/ready` + `/live`; adds securityContext + resource limits |
| C7 | Migration 020 fails on a fresh DB | **FIXED** | Board applied `001→028` to a clean `pgvector/pgvector:pg17` — all 28 succeed with `ON_ERROR_STOP=1` |
| C8 | Adaptive-learning subscribers are log-only no-ops | **FIXED** | `subscriber.go` handlers now call `RecordExecution` + `DiscoverPatterns`/`Consolidate` on the memory engine; `recordOutcome` writes an `ExecutionMemory` per outcome |

**Net:** 7 of 8 fully fixed, 1 (C4) substantially improved. This is a credible, high-quality remediation sprint. The concern for this pass is the **new** issues below, not the old ones.

---

# 1. Repository Structure Audit

### Layout [VERIFIED]

```
apps/api        Go modular monolith (~26k non-test LOC, 53 test files)
apps/cli        Cobra CLI (22 command files, interactive shell, preview gating, SDK layer)
apps/web        Next.js frontend
packages/       config, db, types, sdk-go (Go); shared, ui, validators, sdk-ts (TS)
migrations/     28 Postgres migrations + seeds/
infra/          docker (dev + prod Dockerfiles), k8s (10 manifests), monitoring (Prometheus + Grafana)
docs/           specs, ADRs (008), architecture, openapi.yaml, CAPABILITIES.md, runbooks, operations
tests/          e2e, fixtures, integration, load (k6), chaos (shell)
.github/workflows/  ci.yml, prod.yml
```

### Findings

- **[STATIC] Layering is genuine.** `apps/api/internal` follows a consistent hexagonal shape per bounded context (`agent/{domain,application,infrastructure,interfaces}`, `connector/…`, `intelligence/{memory,reasoning,planning,reflection,decision,policy}`). Dependencies point inward; `domain` packages import no infrastructure. This is real DDD structure, not folder cosplay.
- **[STATIC] Duplicate/legacy directories.** Both `internal/application/graph` and `internal/interfaces/http/graph_handler.go` plus `internal/infrastructure/graph` and `internal/infrastructure/database/neo4j` exist; `internal/repositories`, `internal/services`, `internal/handlers`, `internal/trust`, and `internal/intelligence/policy` (a second policy engine beside `internal/domain/…`) suggest two generations of organization coexisting. Cohesive but a mild navigation tax. **[MINOR debt]**
- **[STATIC] `go.work` covers 6 modules**; `packages/config`, `packages/db`, `packages/types` expose no packages to `./...` (empty roots) — harmless but worth pruning.
- **[VERIFIED] Whole workspace builds** (`go build ./...` per module succeeds for api, cli, sdk-go, config, db, types).

**Score: 7.5/10.**

---

# 2. Architecture Audit

- **[STATIC] Modular monolith, deliberately chosen** (ADR-006). Bounded contexts are clean; the application/domain/infrastructure split is respected. Repository pattern, application services, and value objects are present and used, not decorative.
- **[STATIC] Event backbone is in-process.** `AsynchronousEventBus` fans out over four buffered channels (cap 1000) with a goroutine per handler per event. Durability is now provided by the **outbox** (`OutboxWriter.WriteTx` commits the event in the caller's transaction; `OutboxDispatcher` drains under an advisory lock). This is the correct pattern and enables multi-replica safety, **but** cross-process delivery is still the single dispatcher calling `DeliverSync` into an in-memory subscriber map — there is no broker, so fan-out is process-local and **ordering is not guaranteed** (goroutine-per-handler in the async path). Fine for a monolith; a ceiling for true horizontal event scale. **[MODERATE debt]**
- **[STATIC] SOLID/DIP** are respected at context boundaries (interfaces in `domain/repositories`, implementations in `infrastructure`). The `RoutingProvider` (AI failover) is a clean Strategy/Chain composition.
- **[STATIC] God object.** `infrastructure/graph/neo4j_repository.go` is **1,145 LOC** — the single largest file, mixing projection, metric computation, UUID synthesis, and persistence. Candidate for decomposition. **[MODERATE debt]**

**Score: 7.5/10.**

---

# 3. Code Quality Audit

- **[VERIFIED] `go vet ./...` and `gofmt` are CI-gated** and pass.
- **[STATIC] Error handling is idiomatic** (`fmt.Errorf("…: %w")` wrapping throughout). Panics in non-test code are limited to a single legitimate `panic` on duplicate connector registration ([registry.go:33](apps/api/internal/connector/application/registry.go)) — acceptable init-time invariant.
- **[STATIC] `uuid.MustParse` on request-derived data is a latent panic surface.** `event_handler.go:166` (`uuid.MustParse(orgIDStr)`), `graph_handler.go:364`, and `neo4j_repository.go:1107` parse strings that may originate from input; a malformed value panics the goroutine (recovered by middleware, but a 500 where a 400 belongs). The MCP transports' `uuid.MustParse` of constants are safe. **[MINOR]**
- **[STATIC] NULL handling defect (also a test failure).** `TrustEngine.GetConflicts` scans `resolution_notes` (nullable) into a non-nullable `*string` target, crashing on any unresolved conflict — see §4/§19. **[MEDIUM correctness]**
- **[STATIC] Large files.** `neo4j_repository.go` (1,145), `bootstrap.go` (767), `agent/infrastructure/postgres_repository.go` (669), `trust/engine.go` (590). Bootstrap is a long-but-linear wiring file (acceptable); the graph repo is the real target.
- **[STATIC] Goroutine hygiene** is sound: the bus tracks a `WaitGroup`, `Stop()` cancels context and joins; the outbox dispatcher and background singletons respect `ctx.Done()`.

**Score: 7.0/10.**

---

# 4. Security Audit

### Strengths [VERIFIED / STATIC]

- **JWT is hardened.** `NewJWTProvider` refuses an empty or <32-char secret (no fallback signing key); `VerifyToken` pins `HS256` via `WithValidMethods`, and enforces issuer, audience, and expiration. This closes the `alg=none`/algorithm-confusion class. **[STATIC — jwt_test.go present and green]**
- **RBAC is deny-wins** with a short (60s) Redis permission cache; a `deny` effect on any policy removes the permission ([auth.go:69–84](apps/api/internal/middleware/auth.go)). Super-admin and service-account (`X-API-Key`, SHA-256-hashed, expiry-checked) paths are distinct and coherent.
- **TLS enforced outside dev** (config rejects `sslmode=disable` and cleartext `bolt://`), with a K8s manifest lint mirroring it in CI.
- **Cypher injection surface is small and contained.** Node/relationship *labels* are `fmt.Sprintf`'d into query templates (`knowledge_graph_repository.go:27,50`), but labels are code-supplied constants, never request data; all *values* pass as bound `$params`. No user-facing raw-Cypher endpoint accepts a label. **[STATIC — acceptable, but add a label allow-list for defense-in-depth]**
- **Webhooks are unauthenticated by design but signature-verified and IP-rate-limited** (`LimitAuth(120, time.Minute)`), which is correct.

### Critical / High findings

- **[CRITICAL] Unauthenticated control-plane routes.** In [bootstrap.go](apps/api/internal/bootstrap/bootstrap.go), `/mcp` (538), `/plugins` (551), `/governance/policies` (556), and `/openapi.json` (560) are registered **outside** every `authMiddleware.Authenticate` group, and their handlers do not self-authenticate:
  - `PluginHandler.InstallPlugin` reads `{"path": …}` and calls `Installer.Install(req.Path)` — **anonymous install of a plugin from an arbitrary path**, plus anonymous uninstall/enable/disable.
  - `PolicyHandler.CreatePolicy` / `ListPolicies` — **anonymous governance policy read/write**, i.e. the enforcement control plane is editable without credentials.
  - MCP SSE/RPC transports hardcode `orgID=…0001`/`userID=…0002` ([sse.go:49,138; stdio.go:33–34](apps/api/internal/interfaces/mcp/transport/sse.go)) — **anonymous tool execution bound to a fixed tenant** (confused deputy + cross-tenant read).
  This is the single most important finding of this pass. The first report's claim that "all business routes return 401" was accurate *for business routes* but did not cover these three groups.
- **[HIGH] RLS not engaged at runtime** (see §6 for full detail). Policies exist; the app never sets `app.current_org`; isolation therefore depends entirely on application-level `WHERE org_id`.
- **[MEDIUM] `uuid.MustParse` on request-derived org IDs** can be induced to panic (DoS-by-500). Prefer `uuid.Parse` + 400.
- **[STATIC] Prompt-injection defense exists** (`TrustEngine` applies an `injectionPenalty` capping grounding when poisoned context is detected — logged live during the race run: `WARN prompt injection detected in retrieved context`). Good, but the heuristic is coarse (see §5).

### Not-yet-present (noted, not scored as defects)

- No OPA/policy-as-code engine, no HashiCorp Vault (the stub was correctly *removed* rather than faked), no secrets rotation, no field-level PII encryption at rest.

**Score: 5.5/10** — the hardened core is real; the three open control planes are disqualifying for exposure until fixed.

---

# 5. AI System Audit

- **[VERIFIED] Graph intelligence is now real.** `ComputeGraphAlgorithms` runs degree, PageRank (power iteration, O(iters·E)), exact Brandes betweenness (O(V·E)), and label-propagation communities; `algorithms_test.go` asserts the bridge node dominates betweenness and PageRank forms a probability distribution (sums to 1.0). This is a genuine reversal of the first report's "fake graph algorithms."
- **[VERIFIED] Multi-model routing with failover.** `RoutingProvider.Generate` tries the primary then each fallback in order, joining errors ([router.go](apps/api/internal/ai/providers/router.go)); `router_test.go` present. GLM provider makes real HTTPS calls to `open.bigmodel.cn/api/paas/v4` with bearer auth ([glm.go](apps/api/internal/ai/providers/glm/glm.go)); an Anthropic provider directory also exists.
- **[VERIFIED] Mock embeddings are gated.** Default embedder is `MockEmbeddingProvider` (deterministic md5-seeded vectors — semantically meaningless but stable); a loud `WARN` banner fires, and **production hard-exits** (`os.Exit(1)`) if mock embeddings would be used ([bootstrap.go:194–207](apps/api/internal/bootstrap/bootstrap.go)). A real `GLMEmbeddingProvider` is wired when `GLM_API_KEY` is set. This is the right guardrail.
- **[VERIFIED] Learning loop is closed.** `MemoryEventSubscriber` records execution outcomes and triggers `DiscoverPatterns`/`Consolidate` on real events — no longer no-ops.
- **[STATIC] Trust/grounding quality is thin.** `AuditGrounding`'s heuristic fallback is a >4-char word-overlap ratio with a 0.4 threshold; on the package's own test fixture it scores a correct answer **0.0**, which is why `TestTrustEngine_GroundingAuditAndAlerts` fails without a live LLM. The design intends an AI evaluator to do the real scoring, but the fallback is weak enough to be misleading, and the **test encodes a 1.0 expectation the fallback cannot meet**. **[MEDIUM — AI quality + red test]**
- **[STATIC] Reasoning/planning/reflection engines** exist (`intelligence/reasoning`, `/planning`, `/reflection`, `/decision`) with a real reasoning test (`reasoning` package green). Confidence scoring and reasoning traces are persisted (`reasoning_traces`, `grounding_audits`).

**Score: 6.5/10.**

---

# 6. PostgreSQL Audit

- **[VERIFIED] All 28 migrations apply cleanly on a fresh `pgvector:pg17`**, in order, with `ON_ERROR_STOP=1`. Schema is UUID-keyed, uses `JSONB` for payloads (`event_outbox.payload`, `search_provenance.attributions`), soft-deletes via `deleted_at`, and has dedicated index (`002`, `022`), trigram (`025`, `pg_trgm`), and pgvector (`026`, ANN) migrations.
- **[HIGH] RLS is defined but not wired.** `023_row_level_security.sql` enables `FORCE ROW LEVEL SECURITY` and `CREATE POLICY … USING (org_id = NULLIF(current_setting('app.current_org', true),'')::uuid)` on `documents`, `search_history`, `evidence`, and one more, and creates role `brainers_app` (non-superuser, no `BYPASSRLS`). But:
  - The runtime pool ([postgres.go](apps/api/internal/infrastructure/database/postgres/postgres.go)) has **no `AfterConnect` hook**, and **no repository or middleware calls `set_config`/`SET app.current_org`** — the GUC is set only inside `integration/rls_integration_test.go`.
  - `DB_USER` **defaults to `postgres`** (superuser) in `config.go` and docker-compose; the K8s secret example uses `brainers_app`.
  - **Net effect:** under `postgres`, RLS is silently bypassed (superuser); under `brainers_app`, unset GUC ⇒ `current_setting` is NULL ⇒ every RLS-table read returns 0 rows and every insert fails `WITH CHECK`. The control is therefore either inert or app-breaking, never the intended defense-in-depth. **This is the highest-value data-layer finding.**
- **[STATIC] RLS coverage is narrow** even if wired: 4 tables carry policies while ~77 `org_id` columns exist across the schema. Tenant isolation is overwhelmingly enforced in application `WHERE` clauses.
- **[STATIC] Partitioning/vacuum:** no declarative partitioning on hot append-only tables (`event_outbox`, `event_dlq`, `search_history`, `audit_logs`, `usage_events`); at enterprise volume these become vacuum/bloat hotspots. **[MODERATE — future]**
- **[STATIC] Outbox indexing:** the dispatcher polls `WHERE dispatched_at IS NULL AND attempts < $1 ORDER BY created_at`; confirm a partial index on `(dispatched_at, created_at) WHERE dispatched_at IS NULL` exists in `024` for drain efficiency at scale.

**Score: 6.5/10** (schema quality strong; RLS wiring is the deduction).

---

# 7. Neo4j Audit

- **[STATIC] Graph modeling** uses labelled nodes + typed relationships with bound-parameter values; low-level primitives (`CreateNode`, `CreateRelationship`, `DeleteNode`, `Query`) are clean and use managed read/write transactions with correct `AccessMode`.
- **[VERIFIED] GDS-free intelligence.** Because Neo4j Community lacks GDS procedures, PageRank/betweenness/communities are computed in Go and cached to Postgres `graph_metrics` — a pragmatic, correct choice for the deployment target. The previously-broken Neo4j-4 `size((n)--())` centrality is gone.
- **[STATIC] Deterministic UUID synthesis** (`generateStableUUID`) provides idempotent node identity across re-projections — good for graph consistency.
- **[STATIC] The 1,145-LOC `neo4j_repository.go`** conflates projection, metric computation, and persistence; decompose (§3).
- **[STATIC] No graph constraints/indexes migration reviewed for uniqueness** on canonical IDs — verify a `CREATE CONSTRAINT`/index bootstrap runs against Neo4j on startup to avoid duplicate-node drift.

**Score: 6.5/10.**

---

# 8. Redis Audit

- **[STATIC] Redis is used for two things only:** the RBAC permission cache (`perm:user:*`, 60s TTL, [auth.go](apps/api/internal/middleware/auth.go)) and a search cache (`cb:search:*`, [keys.go](apps/api/internal/infrastructure/database/redis/keys.go)) via a `CacheRepository` (`Set`/`Get` with TTL). Connection pooling is delegated to `go-redis`.
- **[STATIC] No Redis distributed locking or pub/sub.** Leader election is done with **Postgres advisory locks** (outbox, background singletons) rather than Redis — a defensible, single-fewer-dependency choice, but the "distributed locking / pub-sub" capability implied by the audit brief is **not** in Redis.
- **[STATIC] No explicit eviction policy / maxmemory** is set from the app side; rely on server config. TTLs are present on both key families, so unbounded growth is limited.

**Score: 7.0/10** (small, correct usage; capability is narrower than implied).

---

# 9. API Audit

- **[STATIC] REST surface is broad and consistent:** resource-oriented routes under `/api/v1`, structured error envelope (`{"success":false,"error":{"code","message"}}`), a uniform `response` helper, and correct status codes (401/403/404 distinct).
- **[VERIFIED] Idempotency + pagination + structured validation** were added (H4.3): the business-route group applies `idempotency.Middleware`; a real pagination package exists (`shared/pagination`, tested).
- **[MEDIUM] Served OpenAPI is a stub.** `GET /api/v1/openapi.json` returns a hardcoded 3-line document ([bootstrap.go:560–563](apps/api/internal/bootstrap/bootstrap.go)); the real 499-line contract is `docs/openapi.yaml`, validated by `apidocs/openapi_test.go` (which also asserts every router resource group is documented — a genuine drift gate against the *file*). Serve the real spec.
- **[STATIC] SSE streaming** is implemented for both events (`/events/stream`) and MCP; content-type and heartbeat handling are correct.
- **[STATIC] Versioning** is path-based (`/api/v1`) only; no deprecation/version-negotiation policy documented.

**Score: 6.5/10.**

---

# 10. CLI Audit

- **[STATIC] Strong CLI foundation.** 22 command files (agent, event, graph/twin, intelligence, memory, plugin, policy, trust, workflow, production, mcp) plus `doctor`, `completion`, `config`, `profile`, `login/logout`, `status`, `version`, and an interactive shell.
- **[VERIFIED] Preview gating (H4.6).** `stubs.go` registers not-yet-implemented commands as `Hidden: true` with a `[preview]` prefix, revealed only via `--preview`; each prints "preview capability … not yet active." This cleanly separates working from aspirational surface in `--help` — a real DX improvement over the first report's "25 stub commands shown as real."
- **[STATIC] Keyring-backed auth** (`zalando/go-keyring`) for credential storage; `root_test.go`/`stubs_test.go` present.
- **[STATIC] Output rendering** uses `tablewriter`; JSON/YAML/CSV breadth per-command not fully verified but the scaffolding is present.

**Score: 7.0/10.**

---

# 11. Event System Audit

- **[VERIFIED] Transactional outbox** is the standout addition: `WriteTx` enlists the event in the caller's transaction (atomic with state change); `OutboxDispatcher.tick` acquires `pg_try_advisory_lock` per batch (fluid leadership, no wedged-leader starvation), drains `event_outbox`, marks poison rows dispatched with the parse error, and bounds retries via `attempts < maxAttempts (10)`.
- **[MEDIUM] DLQ double-booking.** `DeliverSync` calls `forwardToDLQ(event, err)` on a subscriber failure **and** returns the error; the dispatcher then does `UPDATE … attempts = attempts + 1` and will retry the same row next tick — so a transiently failing handler is written to `event_dlq` on *every* attempt, producing duplicate DLQ rows and undermining the retry budget. DLQ should be terminal (on exhausted attempts), not per-attempt. **[MEDIUM]**
- **[STATIC] CloudEvents** shape (`event.go`), correlation/causation via `/events/trace/{correlation_id}`, replay (`/events/replay`), and triggers (`/events/triggers`) are all present. The async path retries with exponential backoff + jitter before DLQ — good.
- **[STATIC] Ordering** is not guaranteed in the async fan-out (goroutine per handler); acceptable for the current event taxonomy but document it.

**Score: 6.0/10.**

---

# 12. Workflow Audit

- **[STATIC] DAG execution** lives in `agent/application/workflow_engine.go` (450 LOC) with a bounded worker pool (`orchestrator.go`, H2.2) and **boot-time crash recovery** for in-flight runs (H2.3, `d13977e`). Approve/cancel/resume semantics are present.
- **[STATIC] Human approval** gates are modeled (decision events flow to the learning loop on approval).
- **[STATIC] No dedicated deadlock/cycle-detection test** was found for arbitrary DAGs; dependency resolution correctness rests on the engine's topological logic without a property test. **[MINOR — test gap]**
- **[STATIC] Governance-per-step** enforcement was added (H1.6, `224e5ce`) — every workflow step is policy-checked, which is the right posture (and makes the unauthenticated `/governance/policies` write path in §4 more serious, since it can rewrite those policies).

**Score: 6.5/10.**

---

# 13. Observability Audit

- **[VERIFIED] Structured logging** via `slog` throughout (JSON default). **Prometheus** metrics (`observability/metrics`, HTTP middleware, event-queue-depth gauges) and **OpenTelemetry tracing** (`observability/tracing`, tested; spans across RAG and workflow per H5.2) are real.
- **[VERIFIED] Alerting + SLOs (H5.1):** `infra/monitoring/prometheus/rules/brainers_alerts.yml` is `promtool`-validated in CI; an on-call runbook exists under `docs/`.
- **[STATIC] Health endpoints** are correct: `/health/live`, `/health/ready` (public), `/health/deep` (auth + `system:manage`), backed by a `HealthHandler` that probes PG/Neo4j/Redis. `/metrics` is intentionally kept off-ingress.
- **[STATIC] Audit logging** exists (`audit_logs`, admin export), but see §4 audit-tampering note — a prior fix (`5207942`) stopped swallowing audit/trust write failures.

**Score: 7.0/10.**

---

# 14. Plugin Audit

- **[VERIFIED] WASM sandbox (H4.4):** `wazero`-based runtime, no host imports, memory-page ceiling, per-call timeout, hand-encoded WASM test modules — genuine untrusted-code isolation.
- **[STATIC] Process sandbox** (`process.go`, 222 LOC) supplements with a subprocess model; `EnforceLimits` sets memory/CPU ceilings applied at launch via ulimit wrapper + RSS watchdog (weaker than cgroups but no longer a no-op). Lifecycle (enable/disable/uninstall), manifest, signing, permissions, and telemetry subpackages exist.
- **[CRITICAL — cross-ref §4] The plugin HTTP surface is unauthenticated**, and `Install` takes a caller-supplied path. Even with a strong sandbox, anonymous install/enable of arbitrary modules is unacceptable. The sandbox mitigates *runtime* blast radius; it does not mitigate *who is allowed to install*.

**Score: 6.0/10** (runtime isolation good; install-path authorization broken).

---

# 15. MCP Audit

- **[STATIC] Spec/protocol:** JSON-RPC 2.0 message handling, `stdio` and SSE transports, a tool registry, resources, and prompts subpackages; a protocol conformance suite exists (H4.5, `36e7d60`) and the `mcp/server` package tests are green.
- **[CRITICAL — cross-ref §4] Transport auth is a hardcoded tenant.** SSE (`HandleSSE`, `HandleRPC`) and stdio pin `orgID=…0001`/`userID=…0002`. There is no bearer/session validation on the MCP mount. For a multi-tenant enterprise product, MCP tool calls must carry and enforce the caller's real identity; today they do not. Claude Desktop compatibility is plausible for a single-tenant local run but unsafe as a hosted multi-tenant endpoint.

**Score: 5.5/10.**

---

# 16. Kubernetes Audit

- **[VERIFIED] 10 manifests:** `deployment-api`, `service`, `ingress`, `hpa`, `pdb`, `networkpolicy`, `namespace`, `secret.example`, `cronjob-backup`, `cronjob-retention`. `kubeconform -strict` validates them in CI.
- **[VERIFIED] Deployment hardening:** `replicas: 2`, `containerPort: 8080`, readiness/liveness on `/api/v1/health/{ready,live}`, `runAsNonRoot: true`, `readOnlyRootFilesystem: true` (with a writable `/tmp` emptyDir), `allowPrivilegeEscalation: false`, CPU/memory requests **and** limits. This is a well-formed, security-conscious pod spec.
- **[VERIFIED] TLS lint** in CI rejects `DB_SSLMODE: disable`, cleartext `NEO4J_URI`, and a missing ingress `tls:` block.
- **[STATIC] Multi-replica is now safe** because background singletons (outbox dispatcher, twin GDS cache) are leader-elected via advisory locks (H2.6). HPA + PDB + NetworkPolicy present.
- **[STATIC] No deploy/CD pipeline** applies these manifests; `prod.yml` builds/signs an image but nothing rolls it out (no ArgoCD/Flux/`kubectl apply`). **[MODERATE — ops gap]**

**Score: 7.0/10.**

---

# 17. DevOps Audit

- **[VERIFIED] CI (`ci.yml`)** is substantial: gitleaks secret scan, gofmt, the simulated-capability grep gate, vet, build (api+cli), fresh-DB migration apply, race tests with `TEST_PG_DSN`, Go SDK build/test, Next.js typecheck/build, prod image build, `kubeconform`, TLS lint, promtool alert-rule check, k6 archive compile, shellcheck of chaos scripts, and a docs/code parity gate (`docs-lint.sh`).
- **[CRITICAL cross-ref §19] CI would be red on the trust package** the moment `TEST_PG_DSN` is set (as it is in the `backend` job), because the two trust tests fail deterministically against a migrated DB. Either CI is currently failing on `main`, or the trust integration tests are being skipped/masked. This must be reconciled — a green badge over a red test is worse than an honestly-red one.
- **[VERIFIED] Backup/restore are real** (`scripts/backup.sh` uses `pg_dump -Fc` + Neo4j dump to a timestamped dest; `restore.sh` present; a DR drill was executed per H2.5). K8s `cronjob-backup`/`cronjob-retention` schedule them.
- **[STATIC] Dockerfiles:** dev and `Dockerfile.prod` exist; prod image is built in CI. No image-pinning/digest policy reviewed.
- **[STATIC] No CD** (deploy step) as noted in §16.

**Score: 6.5/10.**

---

# 18. Performance Audit

- **[STATIC] Retrieval:** pgvector ANN (`026`) + `pg_trgm` keyword indexes (`025`) back hybrid search (H2.4) — the right primitives; real embedding quality depends on `GLM_API_KEY` (else the prod hard-exit fires).
- **[STATIC] Graph algorithms** are O(V·E) betweenness computed in-process and cached to Postgres — fine for small/medium graphs, will need sampling/approximation (or actual GDS) at 10^5+ nodes. **[MODERATE — future scale]**
- **[STATIC] DB pool** is bounded (`MaxConns 25`, `MinConns 5`, sane lifetimes). Event bus channels are cap-1000 with depth gauges exported before saturation blocks publishers — good backpressure visibility.
- **[STATIC] Agent orchestration** uses a bounded worker pool (H2.2), avoiding unbounded goroutine fan-out.
- **[STATIC] No load-test-derived latency SLOs** are asserted in code beyond the k6 script's existence; the alert rules define SLOs but no benchmark baseline is committed.

**Score: 6.5/10.**

---

# 19. Testing Audit

- **[VERIFIED] 58 test files; the race suite is clean across ~20 packages EXCEPT `trust`.** Reproduced by the board with a live migrated DB:
  - `TestTrustEngine_GroundingAuditAndAlerts` — FAIL, expected 1.0 got 0.000000 (heuristic fallback cannot reach the AI-scored expectation).
  - `TestTrustEngine_ConflictDetection` — FAIL, `cannot scan NULL into *string` (dest[11] = `resolution_notes`) — a real NULL-handling bug in `GetConflicts`.
- **[VERIFIED] The failures hide locally** because `trust.testDB` calls `t.Skip` when `TEST_PG_DSN` is unset — so a naive `go test ./...` reports the package green. This is precisely how the first audit saw "green."
- **[STATIC] Coverage is uneven:** strong on `security`, `middleware`, `pagination`, `response`, `plugin/sandbox`, `events`, `reasoning`, `memory/application`, `mcp/server`, `tracing`; **absent** on most HTTP handlers, `intelligence/planning`, `reflection`, `decision`, and the graph/connector infrastructure repositories (integration-only).
- **[STATIC] Real integration harness** exists (`internal/integration`, including `rls_integration_test.go` — which, ironically, is the only place RLS is exercised) plus e2e, k6 load, and shell chaos (pod-kill / DB-failover, H5.6). Property tests exist for graph algorithms.

**Score: 5.5/10** — the red package and the skip-masking are the deductions; breadth is otherwise improving.

---

# 20. Documentation Audit

- **[STATIC] Extensive docs:** `README`, `docs/architecture/*` (auth-sequence, bootstrap-flow, connector, container-topology, document state machine, KG flow), 8 ADRs, `openapi.yaml`, `CAPABILITIES.md`, runbooks, operations, a decision log, and the source `.docx/.txt` product specs.
- **[VERIFIED] Docs/code parity gate (H5.7):** `scripts/docs-lint.sh` fails CI if any capability in `CAPABILITIES.md` references a non-existent test — a genuine anti-drift mechanism.
- **[MEDIUM cross-ref §9] The served OpenAPI contradicts the documented one** (stub vs 499-line file) — the most user-visible documentation defect.
- **[STATIC] Two audit reports now coexist** (`audit_report_07_07_2026.md` and this v2); keep both but cross-reference to avoid confusion.

**Score: 7.0/10.**

---

# 21. Technical Debt Audit

| Severity | Item | Location |
|---|---|---|
| **Critical** | Unauthenticated `/mcp`, `/plugins`, `/governance/policies`; MCP hardcoded tenant | bootstrap.go 538–558; sse.go 49,138 |
| **Critical** | `trust` package red at HEAD; skip-masking hides it | trust/engine_test.go; engine.go GetConflicts |
| **High** | RLS defined but never engaged (no `SET app.current_org`) | 023 migration; postgres.go; middleware |
| **Medium** | Served OpenAPI is a stub | bootstrap.go 560 |
| **Medium** | Outbox DLQ double-booking per attempt | bus.go DeliverSync + outbox.go tick |
| **Medium** | Metering covers only RAG path | metering wiring |
| **Medium** | `uuid.MustParse` on request-derived IDs (panic→500) | event_handler.go 166; graph_handler.go 364 |
| **Moderate** | `neo4j_repository.go` god file (1,145 LOC) | infrastructure/graph |
| **Moderate** | No CD/deploy pipeline; no partitioning on hot append tables | prod.yml; migrations |
| **Minor** | Duplicate legacy package generations; empty go.work modules; MustParse-on-constants | repo-wide |

---

# 22. Roadmap Verification (G1–G15 + H1–H5)

| Phase | Claim | Verdict | Evidence |
|---|---|---|---|
| G1–G6 | Platform/CLI/Memory/Agent/Workflow/Reasoning | **Implemented** | Builds, migrations, tests green in these packages |
| G7 Digital Twin | Graph twin + GDS | **Implemented (Go-computed)** | Real PageRank/betweenness/communities; GDS-free by design |
| G8 ENS | Event nervous system | **Implemented** | CloudEvents, bus, triggers, replay, DLQ |
| G9 Trust | Grounding/provenance/traces | **Partial — RED TESTS** | Engine real but 2 tests fail; grounding heuristic weak |
| G10 Learning | Consolidation/patterns | **Implemented** | Subscribers record outcomes; memory app tests green |
| G11 MCP | JSON-RPC + transports | **Partial — auth missing** | Protocol real; transports unauthenticated + fixed tenant |
| G12 Plugins | Sandbox/lifecycle | **Partial — auth missing** | WASM sandbox real; install surface unauthenticated |
| G13 SDK/OpenAPI | Go/TS SDK + spec | **Partial** | SDKs CI-gated; served spec is a stub |
| G14 Governance | PDP/PEP/PAP | **Partial — auth missing** | Per-step enforcement real; policy CRUD unauthenticated |
| G15 Production Hardening | Wiring/monitoring/ops | **Largely implemented** | See H1–H5 below |
| H1 (RLS/TLS/OIDC/SCIM/gov-per-step) | | **Mostly done; RLS inert** | TLS/OIDC/SCIM real; RLS not wired |
| H2 (outbox/pool/recovery/ANN/backup/leader) | | **Done** | All verified |
| H3 (learning/eval/injection/routing/reasoning/prompt-registry) | | **Done; grounding weak** | Routing + registry + eval real |
| H4 (OpenAPI/SDK/idempotency/WASM/MCP-conformance/preview) | | **Mostly done; served spec stub** | WASM + idempotency + preview verified |
| H5 (alerting/tracing/flags/metering/GDPR/chaos/docs-parity) | | **Done; metering partial** | All present; metering RAG-only |

---

# 23. Missing Enterprise Features

**Now present (verified this pass):** OIDC/SSO, SCIM 2.0, audit export, GDPR DSR (export/erase), usage metering + export, feature flags, distributed tracing (OTel), Prometheus alerting/SLOs, backup/restore + DR drill, chaos scripts, zero-downtime rollout config, multi-model routing.

**Still absent / immature:**

| Capability | Status |
|---|---|
| Policy-as-code (OPA) | Absent — governance is bespoke |
| Secrets manager (Vault/KMS) | Absent (stub correctly removed, not replaced) |
| Vector DB abstraction | Coupled to pgvector |
| Inference gateway / GPU scheduling | Absent |
| Data lineage / catalog | Absent |
| Tenant billing / licensing / self-serve onboarding | Absent (metering exists; no billing) |
| SOC2/ISO27001/HIPAA attestation | Mapping doc only (SOC2 map H5.5) |
| Multi-region / active-active | Absent (single-region monolith) |
| Progressive delivery (canary/blue-green) | Config only; no CD to execute it |
| Cost observability | Absent |

---

# 24. Action Plan

### Critical (fix before any exposure — ~1.5–2.5 eng-weeks total)

1. **Authenticate the three open control planes.**
   - *Problem:* `/mcp`, `/plugins`, `/governance/policies` are mounted outside auth; MCP transports hardcode a tenant.
   - *Impact:* Anonymous plugin install, anonymous governance rewrite, anonymous cross-tenant MCP tool execution.
   - *Evidence:* bootstrap.go 538–558; plugin_handler.go 38–56; policy handler RegisterRoutes; sse.go 49,138.
   - *Fix:* Wrap all three `r.Route` groups in `authMiddleware.Authenticate` (+ `RequirePermission("plugins","write")`, `("governance","write")`, `("system","use")`); derive MCP `orgID`/`userID` from the authenticated `RequestContext` instead of constants; restrict `Install` to a server-side plugin registry/allow-list rather than a caller path.
   - *Effort:* S (2–3 days). *Risk:* Low. *Benefit:* Closes the launch-blocking exposure.

2. **Turn the trust suite green and fix the NULL scan.**
   - *Problem:* Two `trust` tests fail at HEAD; `GetConflicts` crashes on NULL `resolution_notes`.
   - *Impact:* Red CI (or masked red), and a real runtime crash listing conflicts.
   - *Evidence:* engine_test.go:94,122; engine.go:450 query.
   - *Fix:* Scan nullable columns into `sql.NullString`/`*string` with null-safe assignment; either wire a deterministic grounding evaluator for the test or lower the fixture expectation to the heuristic's honest output; make `testDB` `t.Fatal` (not `t.Skip`) in CI so the gate can't be silently bypassed.
   - *Effort:* S (1–2 days). *Risk:* Low.

3. **Wire RLS or drop the claim.**
   - *Problem:* RLS policies exist but the app never sets `app.current_org`; runs as superuser by default.
   - *Impact:* Advertised defense-in-depth is inert; if switched to `brainers_app` the app breaks.
   - *Evidence:* 023 migration; postgres.go (no AfterConnect); grep finds SET only in tests.
   - *Fix:* Add a pool `AfterConnect`/per-request `SET LOCAL app.current_org = $orgID` from the authenticated identity, run as `brainers_app` (non-superuser) in all envs, and extend policies to the remaining tenant tables; add an integration test that proves cross-tenant reads are empty **through the application path**, not a hand-set GUC.
   - *Effort:* M (3–5 days). *Risk:* Medium (touches every query path's connection). *Benefit:* Real tenant isolation.

### High

4. **Serve the real OpenAPI** (`docs/openapi.yaml`) from `/api/v1/openapi.json`; keep the drift test pointed at the served bytes. *Effort:* S.
5. **Make the DLQ terminal.** DLQ only on exhausted attempts; on transient failure, increment `attempts` without writing DLQ. *Effort:* S.
6. **Extend metering** to documents, agents, workflows, connector syncs. *Effort:* S–M.

### Medium

7. Replace request-path `uuid.MustParse` with `uuid.Parse` + 400. *Effort:* S.
8. Add a CD step (ArgoCD/Flux or gated `kubectl apply`) so the signed image actually rolls out. *Effort:* M.
9. Decompose `neo4j_repository.go` into projection / metrics / persistence. *Effort:* M.

### Low / Future

10. Partition hot append-only tables; add sampling/approximate betweenness for large graphs; add OPA + a real secrets manager; add cost observability and billing on top of metering; add DAG cycle-detection property tests.

---

# Final Verdict

**GO WITH CONDITIONS.**

The H1–H5 hardening sprint was a real and largely successful body of work: **seven of the eight** first-audit Criticals are genuinely fixed, the graph algorithms and plugin sandbox are no longer theatre, the outbox and leader election make multi-replica operation safe, and the Kubernetes/CI/observability stories are now credible. The weighted score rises from **5.4 to 6.1**, and the platform has crossed from "impressive demo" into "defensible pilot candidate."

It is **not yet launch-safe**, for reasons the first pass could not see: the sprint left **three enterprise control planes mounted without authentication** (plugins, governance, MCP — the last also pinned to a hardcoded tenant), a **trust test package that is red at HEAD but masked by a skip**, and a **Row-Level Security layer that is defined but never actually engaged at runtime**. All three are wiring/gating defects on top of well-built subsystems, not architectural flaws — estimated at **1.5–2.5 engineer-weeks** combined.

The board's condition is explicit: **remediate Criticals 1–2 and the RLS High (items 1–3 in §24) and re-run the full race suite with `TEST_PG_DSN` set to green before any internet-facing deployment, enterprise pilot, or Series A technical diligence.** With those closed, this codebase supports an unconditional GO for a controlled enterprise pilot.

---

*Prepared by the Engineering Review Board. Every [VERIFIED] finding was executed against `main @ 51d1c1c`: full workspace build, all 28 migrations applied to a fresh `pgvector/pgvector:pg17`, and `go test -race` run against that live database. [STATIC] findings were read directly from source at the cited file:line. Assumptions are labelled inline.*
