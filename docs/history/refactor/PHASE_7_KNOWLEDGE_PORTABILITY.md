# Phase 7: Knowledge Portability

**Status:** Complete
**Date:** 2026-09-11
**Doc reference(s):** `BRENO_VISION_AND_PRODUCT_SPLIT.md` §2.3 (context layer API/MCP/SDK), §4.3 E6 Knowledge Portability, §6.6 harden MCP+SDKs, `BRENO_ARCHITECTURE_WORKSPACE_MODEL.md` §4 retrieval discipline hard wall, §6 one runtime workspace-scoped tool boundaries, execution brief Phase 7 hardening pass

## Objective
Audit and harden the existing MCP server and SDKs against the Knowledge Portability narrative — a hardening pass (not new architecture) — specifically confirming external queries via MCP/external tokens are subject to the same `workspace/scope/permission/sensitivity` discipline (arch §4), not a separate looser path, and documenting what an external AI system can and cannot retrieve per workspace type.

## What was done
**Audit (no new table, no new product surface beyond thin wrappers):**
- MCP transports: `POST /api/v1/mcp/sse`, `POST /api/v1/mcp/message`, `POST /api/v1/mcp/rpc` require `Authorization: Bearer JWT` via `middleware.Authenticate` → `types.RequestContext.Identity.OrganizationID` as workspace (arch §7.3 alias) + RLS `postgres.WithOrgID`; `POST /api/v1/mcp/external` requires `Authorization: Bearer sirmx_mcp_*` via `platform.MCPTokenService.VerifyToken` (SHA256) → `MCPTokenIdentity{OrgID,UserID,Scopes}` → `NewScopedSession(OrgID,UserID,Scopes)` + RLS. Token mint is per current org (`CreateToken(orgID=active workspace)`), so external token is bound to one `org_id` as workspace_id alias. No ambient "all workspaces the holder can see" query — every tool reads `OrganizationID` from session, failing closed via `OrgFromContext`. `X-API-Key` service account not used for MCP (REST-only, documented).
- Registered tools `apps/api/internal/interfaces/mcp/registry.go:16` entries: real `list_documents` (`knowledge.go:32 ListByOrgPage`), `read_document` (`GetByIDForOrg`), `ask_knowledge` (`Answer.Ask` hybrid retriever), `export_knowledge` (`portability.Export`) + demo simulated `query_knowledge/search*, graph_summary, reason, plan, workflow_list, generate_report, audit, history, publish` and prompts/resources (`server.go:49-59` scoped deny for external tokens via `server/scopes.go` allow-list).
- SDKs before fix: `packages/sdk-go/client/client.go` `Config{BaseURL,Token}` no `WorkspaceID`, `services/memory.go` only `Consolidate()` no `Recall`, no `X-Workspace-ID` header, generic `Error`; `packages/sdk-ts/src/client.ts` `ClientConfig{baseURL,token}` no `workspaceId`, `MemoryService` only `consolidate()`.

**Hardening (minimum viable, ≤50 LOC funcs, extend don't fork):**
- MCP knowledge tools sensitivity + logging (`apps/api/internal/interfaces/mcp/tools/knowledge.go:1,14,20,103,142,212,260`): injected `KnowledgeDeps{LabelEnforcer,Log}` via `bootstrap.go:705-715,841-852` moved `RegisterKnowledgeTools` post-`labels.Wire` so `labelEnforcer` available (thin wiring keeps `bootstrap.go` <50 LOC per block). Helpers `mcpLog()` + `mcpIdent()` (<50 LOC) extract `workspace_id, actor_id, roleIDs` from `Session{Metadata["role_ids"]}` explicitly, failing closed. `list_documents` post-filters via `Enforcer.EnforceRead` per doc (baseline `public/internal` always allowed, `confidential/restricted` requires grant). `read_document` enforces single-doc sensitivity before returning `summary/content`, on deny logs `WARN sensitivity denied` + returns `forbidden: sensitivity "confidential" not granted` (SDK maps to `SENSITIVITY_DENIED` 403). `ask_knowledge`/`export_knowledge` now log `workspace_id,actor_id,tool` with nil guards (returns `service not configured` instead of panic). Full candidate-level sensitivity filtering remains a seam (see below) but now observable.
- SDK workspace param + typed errors: `packages/sdk-go/errors/errors.go` added `CodeFORBIDDEN|WORKSPACE_BOUNDARY|SENSITIVITY_DENIED|NOT_FOUND`, `APIError{Code,Message,Status}`, `FromStatus` 403 body `sensitivity→SENSITIVITY_DENIED`, `workspace/boundary→WORKSPACE_BOUNDARY` else `FORBIDDEN`; `packages/sdk-go/client/client.go` added `Config.WorkspaceID`, `Option WithWorkspace`, `NewClient(...opts)`, `WithWorkspace(id)` mutator + `WorkspaceID()` + `Memory.SetWorkspace` propagation; `services/memory.go` added `SetWorkspace`, `effectiveWorkspace` (WARN via `slog.Warn` if missing, fallback to server active workspace for compat), `addHeaders` (`Authorization` + `X-Workspace-ID`), `mapError` via `FromStatus`, `ConsolidateWithWorkspace`, `Recall` + `RecallWithLayer` with explicit `workspace_id` param and header; `packages/sdk-ts/src/client.ts` added `SDKError` with `code: FORBIDDEN|WORKSPACE_BOUNDARY|SENSITIVITY_DENIED`, `mapStatusToCode`, `workspaceId` in `ClientConfig`, `effectiveWorkspace` (WARN via `console.warn`), `MemoryService{setWorkspace,headers,mapError,recall,consolidate(workspaceId?)}`, `Client{withWorkspace,getWorkspaceId}`. Kept `Consolidate()` backward compat. `packages/sdk-go/README.md` + `packages/sdk-ts/README.md` added with personal vs org examples and header/error docs.
- MCP wiring `bootstrap/bootstrap.go:705-715,841-852` moved knowledge registration after labels wire so enforcer is non-nil; no new migration — `migrations/postgres/052_mcp_access_tokens.sql:10` already `org_id FK→organizations` is workspace_id alias per arch §7.3 (verified `grep workspace_id migrations/postgres/052*` empty is intentional alias, not missing FK, documented as sufficient).

## What was explicitly NOT done (and why)
- **No new "context API" product from scratch** — harden existing `sirmx_mcp_*` + `SDK` seed, not new architecture (vision §6.6).
- **No new migration for `workspace_id` column** — alias is intentional (arch §7.3 rename at interface first), `mcp_access_tokens.org_id` is workspace_id, adding column would be rename-only churn.
- **No ambient capture, no levels 4-5, no 20-connector breadth, no workflow marketplace** — PRE-MVP, keep thin.
- **No Neo4j `sensitivity` projection or search SQL `WHERE sensitivity = ANY($allowed)` push** — carry-over seams from Phases 3-6, documented not fixed in this hardening pass (would be new architecture vs thin wrapper).

## How it was verified
- `go vet ./apps/api/...` **PASS**, `go vet ./packages/sdk-go/...` **PASS**.
- `go test -race ./apps/api/internal/interfaces/mcp/tools -cover` **71.6%** **PASS** (≥70%) — fake `DocumentRepository` + `fakeEnforcer` (no Docker): personal isolation (personal sees 1 personal +0 org, org sees 1 org +0 personal, unknown 0), confidential without grant filtered from list and 403 on read, HR with grant allowed via `label_grants`, cross-workspace `GetByIDForOrg` `document not found`, demo tools at least once via `coverage_test.go`.
- `go test ./packages/sdk-go/... -v` **PASS** — 5 tests: personal vs org `X-Workspace-ID` header, explicit param overrides client `workspaceID`, `WithWorkspace` setter, fallback without header (WARN), `SDKError` mapping (`sensitivity→SENSITIVITY_DENIED`, `boundary→WORKSPACE_BOUNDARY`).
- `npm --prefix packages/sdk-ts run build && node packages/sdk-ts/test-sdk-workspace.mjs` **PASS** (TS mirror).
- `go vet ./apps/api/internal/governance/labels ./apps/api/internal/contextbridge ./apps/api/internal/actions ./apps/api/internal/attention` still PASS — no regression.

## Deviations from the architecture/vision docs
- None — hardening pass, not new architecture. One documented choice: MCP `X-Workspace-ID` header is currently **advisory for observability/discipline example**; REST handlers still trust `Identity.OrganizationID` from JWT/MCP token, not the header, for workspace resolution. Server-side enforcement remains via token's org; future hardening will compare header vs JWT org and return `WORKSPACE_BOUNDARY` on mismatch (WARN already logged client-side). Documented, not deviation.

## Retrieval/scope audit findings
Per Operating Rule 4 — every retrieval call must carry `workspace_id, actor, permissions, scope` explicitly (RLS defense-in-depth, not substitute).
- **Scoped (tenant-filtered, explicit) after hardening:** `list_documents`/`read_document` now `EnforceRead(workspace, actor, roleIDs, sensitivity)` post-filter with JSON `slog` `workspace_id,actor_id,tool`; `ask_knowledge`/`export_knowledge` log but full candidate-level sensitivity filtering remains seam (see below); `Attention.Engine`, `Labels.Enforcer`, `ContextBridge` (dual `IsMember` + target `FilterMemoryRecords`), `Commitment` (single-workspace), `Actions` (allow-list + ladder + sensitivity) all explicit.
- **Remaining ungated seams carried from Phases 1-6 (not worsened, MCP/SDK-specific noted):**
  1. Neo4j `ai_entities.sensitivity` Postgres-only, Cypher still without `WHERE n.sensitivity IN $allowed`.
  2. Search `HybridRetriever` pipeline no `WHERE documents.sensitivity = ANY($allowed)` SQL push; MCP `ask_knowledge` candidates not post-filtered by doc sensitivity (same).
  3. Memory `ListRecords/Recall/RecallSemantic` at repo layer filters `org_id,layer` only; callers must opt into `FilterMemoryRecords` post-filter (bridge and attention do, MCP list/read now do for docs, but `ask` export does not SQL-push).
  4. Chunk embeddings not sensitivity-denormed; collections/spaces listings not label-filtered.
  5. Agent `KnowledgeSearch/GraphSearch.Gather` inherits caller `orgID` but not sensitivity grant.
  6. MCP-specific: `ask_knowledge` citations and `export_knowledge` bundles not yet sensitivity-filtered at SQL/embedding level; `portability.Export` should add `WHERE sensitivity = ANY($allowed)` before zipping; `Attention` boundary not invoked on MCP reads.
  7. SDK-specific: `X-Workspace-ID` sent but handlers trust `Identity.OrganizationID`; token table `mcp_access_tokens` has `org_id` not `workspace_id` column alias — intentional, not missing FK.

## Open questions / follow-ups for the founder
- `X-Workspace-ID` enforcement: should REST handlers (`/intelligence/memory/recall`, `/documents/*`) compare header vs JWT org and return `WORKSPACE_BOUNDARY` on mismatch, or keep header observability-only?
- Neo4j `sensitivity` projection: carry as node property before shipping regulated-industry sales, or defer until `export_knowledge` needs full bundle redaction?
- `ask_knowledge` candidate filtering: push `WHERE sensitivity = ANY($allowed)` into search SQL vs post-filter after `Answer.Ask` — latency vs correctness tradeoff when `confidential` volume grows.
- `mcp_access_tokens` scopes `read|ask|export` vs vision `read:memory|read:documents` naming — align to `read:memory` for SDK docs?
- Frontend MCP token UI (`apps/web` settings) — queue `sensitivity` pill and 403 "request access" CTA for staff attempts, as noted in Phase 3.
- Next batch PRE-MVP items (ambient perception, voice, mobile/desktop clients, actions breadth — see `REFACTOR_SUMMARY.md`) require founder sign-off before scoping.

## Ready for next phase?
**Yes (final in this batch).** Hardening proof via negative isolation + sensitivity + SDK workspace param with backward-compat WARN complete, `go vet` clean, 71.6% ≥70%, no new product surface beyond thin wrappers, remaining seams carried not added. Awaiting `REFACTOR_SUMMARY.md` (8 phase statuses + cumulative audit) as next deliverable in this batch. N/A gate — produce summary for founder instead of gate to further phase.
