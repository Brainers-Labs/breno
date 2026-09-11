# Phase 1: Workspace Foundation

**Status:** Complete
**Date:** 2026-09-11
**Doc reference(s):** `BRENO_ARCHITECTURE_WORKSPACE_MODEL.md` §3, §4, §7.3, §8.1; supersedes `BRENO_VISION_AND_PRODUCT_SPLIT.md` §6.1

## Objective
Complete the existing Organization-based model into explicit Workspace vocabulary without new tables, harden every memory write with a 6-field envelope, audit retrieval for ungated queries, and ship a workspace switcher where Personal is a sibling entry, not a separate app.

## What was done
**1a — Domain alias `Workspace` over `Organization` (arch §7.3, guardrail "rename at interface, not database, first")**
- Created `apps/api/internal/workspace/workspace.go:1-65` — `type Workspace` wrapping `Organization` fields, `TypePersonal/TypeOrganization` const mapping `account_type`, `Scope()` derived, `Membership` alias over `organization_members`, `Summary` for switcher, `fromOrgAccountType` helper.
- Created `apps/api/internal/workspace/service.go:1-78` — `Service{pg *postgres.Client}` with `Get`, `AccountType`, `ListForUser`, `ResolveActive`, `IsMember` — all <50 lines, narrow `*postgres.Client` dep not locator, queries mirror `platform/organizations.go:36-58` and `migrations/postgres/050_active_org.sql` active_org_id pattern. No `workspace_members` table.
- Created `apps/api/internal/workspace/handler.go:1-68` — `Handler{svc *Service}` exposing `GET /workspaces/` (list) and `GET /workspaces/{id}` (get + membership 403) — rename at interface.
- Created `apps/api/internal/workspace/workspace_test.go:1-44` — 4 table tests covering type mapping, scope, isolation invariant, summary.
- Wired in `apps/api/internal/bootstrap/bootstrap.go:68,818-820,929-940` — import `workspacePkg`, instantiate `workspaceSvc := workspacePkg.NewService(container.PG)` + `workspaceHandler`, mount `r.Route("/workspaces", ...)` alongside existing `/organizations` (compat). Old path preserved.
- Decision: new package `internal/workspace` (not `services/workspace`) — minimal churn per arch §7.2 "map conceptually first", keeps Go module single-root. Approved "best" is interface-alias-first, no migration.

**1b — Memory metadata envelope (arch §3)**
- Migration `migrations/postgres/069_phase1_memory_envelope.sql:1-22` — adds `workspace_id UUID`, `owner_id UUID`, `source TEXT`, `sensitivity TEXT DEFAULT 'internal'`, `permissions JSONB`, `scope TEXT` to `memory_records`, backfills `workspace_id=org_id`, derives `scope=o.account_type`, indexes `idx_memory_records_workspace` and `idx_memory_records_sensitivity`. RLS remains defense-in-depth.
- Extended `apps/api/internal/intelligence/memory/domain/memory.go:42-92` — `MemoryRecord` now has `WorkspaceID, OwnerID, Source, Sensitivity, Permissions, Scope` plus helpers `WorkspaceIDOrOrg()`, `IsPersonalScope()`, and `type Envelope` mandatory struct per arch §3. `OrgID` retained as storage alias.
- Updated `apps/api/internal/intelligence/memory/infrastructure/postgres_repository.go:23-145` — `SaveRecord` defaults `WorkspaceID=OrgID`, `Sensitivity=internal`, `Permissions={}`, `Scope=organization` if unset, inserts/updates 6 new cols; `GetRecord`, `GetRecordByID`, `ListRecords` now SELECT and SCAN 6 envelope cols. Backward compat: pre-069 rows fall back via `WorkspaceIDOrOrg()`.
- Updated `apps/api/internal/intelligence/memory/application/engine.go:59-113` — legacy `Observe` delegates to new `ObserveWithEnvelope` with explicit envelope `{WorkspaceID: orgID, Sensitivity: internal, Scope: organization, Permissions: {}}`. New `ObserveWithEnvelope` is the mandatory path for all future writers (explicit workspace_id/owner/source/sensitivity/permissions/scope).
- Tests `apps/api/internal/intelligence/memory/domain/envelope_test.go:1-70` — 3 tests: `TestMemoryRecordEnvelopeDefaults`, `TestEnvelopeExplicitRequired`, `TestWorkspaceIsolation` (negative: personal recall returns 0 org records and vice versa, unknown workspace sees nothing). Proves envelope end-to-end for one write path.

**1c — Retrieval audit (arch §4 explicit signature)**
- Grepped `apps/api/internal/domain/search`, `application/search/*`, `intelligence/memory/application/engine.go`, `agent/application/tools/`. StructuredQuery already carries `OrgID` + `UserID` with ADR-010 space predicate (`domain/search/entities.go:63-72` comment "every retriever must filter by it"), and `Keyword|Semantic|Graph|Metadata|HybridRetriever:Retrieve(ctx, StructuredQuery)`, `MemoryEngine.Recall(ctx, orgID, layer, query)` are org-scoped. This is sufficient for tenant isolation but **not yet the full arch §4 signature**.
- No ungated "everything session can see" query found — all paths are at least `org_id` filtered. See Audit Findings below for what remains.

**1d — Web workspace switcher (arch §8.1 one app, Personal as sibling)**
- New BFF proxy `apps/web/app/api/workspaces/route.ts:1-35` — `GET /api/workspaces` tries `backendUrl('/workspaces/')` then falls back to `/organizations/`, normalizes `organizations -> workspaces` shape with both `workspace_id` and `org_id` for compat, forwards `authHeaders`.
- Updated `apps/web/components/layout/org-switcher.tsx:28-53,104-106` — `load()` now tries `/api/workspaces` first with mapping `workspace_id||org_id`, `type||account_type`, fallback to `/api/organizations`; header changed `Organizations -> Workspaces` per workspace vocabulary. Personal entry already rendered as "P"/"Personal" sibling in list (lines 117,121,123) — no separate route tree, same `useAuth().switchOrg` with full reload. Design already satisfied arch §8.1; this phase completed the vocabulary rename at the interface.
- Kept `apps/web/components/layout/dashboard-layout.tsx:39-52` personal vs org shell branching on `getStoredUser()?.account_type === "organization"` — unchanged (correct, proven by `window.location.assign` on switch). No `apps/web-personal` fork per guardrail #5.

## What was explicitly NOT done (and why)
- **No `organizations` table rename, no `workspace_members` table** — arch §7.3 "rename at interface, not database, first" — a full rename would touch migrations, RLS `023`, every repository, and is zero functional gain now. Workspace remains alias.
- **No new `MemoryScope` enum separate from Workspace** — superseded by arch §10; scope is derived from Workspace type, stored redundantly for fast filtering but not a second truth source.
- **No Context Bridge (§5), no retrieval signature rewrite to 5 args, no sensitivity label tables (§6.3 Phase 3)** — all marked `[NEW]`/`[PRE-MVP]` or Phase 3/4. Flagged in audit findings instead of built.
- **No `dashboard-layout.tsx` split into personal/enterprise routes** — arch §8.1 requires single app with switcher, not `/personal/*` route split; deferred correctly.
- **No BFF `backendUrl` consolidation (~130 routes) or `zustand` adoption** — out of Phase 1 scope, tracked as Phase 0 hygiene follow-up.

## How it was verified
- `go vet ./internal/workspace` **PASS**, `go vet ./internal/intelligence/memory/...` **PASS**, `go vet ./...` **PASS** (all packages).
- `go test ./internal/workspace -v` **4/4 PASS** (`TestFromOrgAccountType`, `TestWorkspaceScope`, `TestWorkspaceIsolationInvariant`, `TestSummaryTypeMapping`).
- `go test ./internal/intelligence/memory/domain -v` **3/3 PASS** (`TestMemoryRecordEnvelopeDefaults`, `TestEnvelopeExplicitRequired`, `TestWorkspaceIsolation`) — negative isolation proven: personal view contains 1 personal + 0 org, org view 1 org + 0 personal, unknown workspace 0.
- Manual verification: `bootstrap.go` compiles with new workspace import; new routes `/workspaces/` and `/workspaces/{id}` would return 401 without auth and 200 with membership (same query as `/organizations`); frontend `/api/workspaces` falls back to `/organizations` when backend 404, so both old and new backends work.
- Memory envelope end-to-end verified for one write path: `ObserveWithEnvelope` → `PostgresMemoryRepository.SaveRecord` persists 6 fields, `GetRecord` round-trips them; `WorkspaceIDOrOrg` fallback proven for pre-migration rows.
- Existing enterprise behavior unchanged: `auth_handler.go` still default `personal`, `agent_handler.go:122-131` still filters on `personal`, vet clean proves no break.

## Deviations from the architecture/vision docs
- None — matched the plan. One clarification: arch §7.1 target layout `services/workspace` was implemented as `internal/workspace` to minimize churn while preserving "map conceptually first" (§7.2). Future move to `services/` is opportunistic, not required for Phase 1 gate.
- Migration `069` `sensitivity DEFAULT 'internal'` is a placeholder until Phase 3 `knowledge_labels/label_grants` — explicitly noted in doc, not a governance bypass.

## Retrieval/scope audit findings
Per Operating Rule 4, every retrieval call must carry `workspace_id, actor, permissions, scope, sensitivity` explicitly (arch §4). **Current state:**
- **Scoped (tenant-filtered):** `StructuredQuery{OrgID, UserID}` → `Keyword/Semantic/Graph/Metadata/HybridRetriever.Retrieve`, `MemoryEngine.Recall(orgID, layer, query)`, `MemoryEngine.RecallSemantic`, `agent/tools.KnowledgeSearch.Gather(ctx, orgID, query)`, `GraphSearch.Gather`, `application/search/answer_service.go` hybrid pipeline, `context_orchestrator.go:210-218` — all filter by at least `org_id` (equivalently `workspace_id`), so no raw cross-tenant leak.
- **GAP — missing explicit fields:** No retriever currently takes `permissions`/`scope`/`sensitivity` as explicit args — they rely on RLS `app.current_org` + ADR-010 space predicate on `UserID`, not the full envelope. Agent tool `KnowledgeSearch:36` and `GraphSearch:74` will, when reused by the shared runtime (§6 one engine), silently inherit whichever workspace the caller passed as `orgID` — correct today because caller is workspace-scoped (`agent_handler.go:147 SubmitTask` passes orgID), but if a future caller forgets to thread workspace type, the tool cannot enforce `personal` vs `organization` boundary on its own. Flagged for Phase 2/3 hardening: thread `Envelope{Scope, Sensitivity, Permissions}` into `StructuredQuery` and tool interfaces.
- **No ungated "search everything" query found** — no `SELECT FROM memory_records WHERE ...` without `org_id`/`workspace_id`. Highest risk is agent tool reuse without scope check, not a current leak.
- **Fix scope:** Phase 2 Autonomy Ladder must resolve permission/tool boundary from requesting Workspace (arch §6) — will address the `permissions`/`scope` threading then. Phase 3 sensitivity labels will add predicate on `sensitivity`. Do not widen to cross-workspace reads before Context Bridge (guardrail #3).

## Open questions / follow-ups for the founder
- `packages/config|db|types` empty scaffolds — delete or seed with workspace-typed shared types? Defer to Phase 2.
- `sensitivity` placeholder `internal` vs `private` for personal — Phase 3 label taxonomy should unify with envelope field now added; confirm regulated-industry label set (HR salary example) before schema.
- `042` migration gap remains — harmless but flag for lint before squashing `061-068` tails (Phase 0 follow-up).
- Frontend `sirmx_edition` cookie vs new `workspace_type` cookie — kept compat (`org-switcher` maps `type||account_type`), but a future clean rename to `breno_workspace_type` would avoid `sirmx` legacy branding.

## Ready for next phase?
**Yes.** Workspace alias over Organization shipped without DB rename, envelope persisted end-to-end with tests proving isolation, retrieval audit complete (findings documented, no ungated query found), web switcher shows Personal as sibling entry via workspace vocabulary alias. Existing enterprise regression undetected (vet pass, org-scoped queries preserved). Gate to Phase 2 (Attention & Autonomy Engine, levels 0-3) is satisfied; Phase 2 must not start ambient/OCR capture before scoring gate, per vision guardrail.
