# Phase 4: Context Bridge

**Status:** Complete
**Date:** 2026-09-11
**Doc reference(s):** `BRENO_ARCHITECTURE_WORKSPACE_MODEL.md` §2 AuditEvent, §5 Context Bridge, §9 guardrails (no standing merge), arch §10 inserted after Phase 3 sensitivity labels, execution brief Phase 4

## Objective
Build the deliberate, consented cross-workspace access capability as a per-request, audited opt-in — not a standing memory merge — proving one real scenario (personal calendar event referencing a company name that the user's Organization workspace has context on) with explicit "would you like me to use your work context?" confirmation and negative proof that bridging does not occur without consent.

## What was done
**Schema `migrations/postgres/071_phase4_context_bridge.sql:1-34` (idempotent):**
- `bridge_requests(id PK, source_workspace_id→organizations, target_workspace_id→organizations, actor_id→users, reason TEXT, status CHECK pending|consented|denied|expired, created_at, consented_at, expires_at DEFAULT NOW()+24h, updated_at)` `CHECK source != target`, indexes `source`, `target`, `actor`, `status`, `(source,target,actor)`, `expires WHERE status=pending`. No `UNIQUE(source,target,actor)` — bridges are per-request, audited, never standing merge (arch §5, §9). Multiple pending/consented requests over time allowed, gated on `IsConsented()`. Every bridging act also writes `audit_logs` via `PGAuditWriter` (see below), not via migration trigger.

**Domain `apps/api/internal/contextbridge/bridge.go:1-77`:**
- `Status` enum `pending|consented|denied|expired`, `BridgeRequest{ID,SourceWorkspaceID,TargetWorkspaceID,ActorID,Reason,Status,CreatedAt,ConsentedAt,ExpiresAt,UpdatedAt}` with `IsConsented()` (status==consented && !expired) and `IsExpired()`. Helpers `ContainsAcme(content)` stub extractor for Phase 4 scenario (keyword match `strings.Contains(strings.ToLower(content),"acme")` per brief — one scenario, not general entity extraction) and `ProposalMessage(targetName)` (`"I found company context about Acme that may help you prepare. Would you like me to use your "+targetName+" context?"`).

**Repository `apps/api/internal/contextbridge/repository.go:1-101`:**
- `Repository` interface (`Create/Get/ListByActor/UpdateStatus`) + `Pool` (`Exec/Query/QueryRow`) for mockability (same pattern as `governance/labels`). `PGRepository{pool Pool}` with `NewPGRepository(*pgxpool.Pool)` compat and `NewRepositoryWithPool(Pool)` test hook, idempotent SQL via `IF NOT EXISTS` already in migration.

**Service `apps/api/internal/contextbridge/service.go:14-252` (<50 LOC funcs, extend don't fork):**
- Ports `MembershipChecker{IsMember}`, `MemoryRecaller{Recall(orgID, layer, query)}`, `LabelEnforcer{FilterMemoryRecords}`, `AuditWriter{WriteAudit}` (writes `audit_logs(org_id=sourceWS,user_id=actor,action=bridge.*,resource_type=context_bridge,resource_id=bridgeID,outcome=success/denied)` via `audit.go:PGAuditWriter`).
- `RequestBridge(ctx, sourceWS,targetWS,actor,reason)` dual membership check `IsMember(actor,source) && IsMember(actor,target)` via `workspace.Service.IsMember` (Phase 1 alias — no new `workspace_members` table), creates `pending` with 24h expiry, logs JSON `slog` `bridge_id,workspace_id,actor_id`, audit `bridge.requested` `success` (or `denied` on membership failure), `ErrNotMember`/`ErrSameWorkspace`.
- `ConfirmBridge(ctx, bridgeID,actor)` same-actor check (`b.ActorID != actor → ErrNotOwner` + audit `denied`), `pending` check (`ErrAlreadyDecided`), expiry check (`StatusExpired` + audit `denied` → `ErrExpired`), dual membership re-check (still member), then `UpdateStatus(consented, now)` + audit `bridge.consented` `success`.
- `DenyBridge`, `Get`, `ListByActor`, `IsConsented` (updates `expired` if needed).
- `RetrieveWithBridge(ctx, bridgeID,actor,roleIDs,query)` checks `IsConsented()` else `ErrNotConsented`/`ErrExpired` + audit `bridge.retrieved denied`, dual membership re-check, then explicit target retrieval `memory.Recall(targetWorkspaceID, LayerLongTerm, query)` with `target_workspace_id` + filters via `LabelEnforcer.FilterMemoryRecords(targetWS,actor,roleIDs, records)` (arch §4 two workspaces checked: source consent + target sensitivity grant), logs `bridge retrieved count`, audit `bridge.retrieved success`. Does not leak via `SELECT` without consent — proven by negative tests. Single concrete source: memory `Recall` from target workspace (simplest, reuses Phase 1 envelope `WorkspaceIDOrOrg/Scope/Sensitivity`), not general search pipeline.

**Enforcer `apps/api/internal/contextbridge/enforcer.go:1-16`:** `AllowedToBridge` dual-membership helper (thin wrapper).

**Audit `apps/api/internal/contextbridge/audit.go:1-27`:** `PGAuditWriter{pool Pool}` inserts `audit_logs(org_id, user_id, actor_name, action, resource_type, resource_id, correlation_id, request_id, endpoint, http_method, before_state, after_state, duration_ms, ip_address, user_agent, outcome, created_at)` with `action=bridge.requested|consented|denied|retrieved`, `resource_type=context_bridge`.

**Handler `apps/api/internal/contextbridge/handler.go:13-192` (<50 LOC per handler, no Cypher):**
- `Handler{svc}` `RegisterRoutes` `POST /request→202 (pending)`, `POST /{id}/confirm→200`, `POST /{id}/deny`, `POST /{id}/retrieve→403 until consent else 200 filtered`, `GET /{id}`, `GET /`, `POST /detect` (Acme keyword detector returns `{found, message, keyword}` via `ContainsAcme`+`ProposalMessage`).
- Auth via `types.FromContext(r.Context())` `OrganizationID` as workspace, `roleIDsFromContext` (extract `Identity.Roles[].ID`), re-checks dual membership inside service (defense-in-depth). No standing merge — handler creates per-request bridge only.

**Wire `apps/api/internal/contextbridge/wire.go:1-25`:** `Wire(pg *postgres.Client, wsSvc *workspace.Service, enforcer *labels.Enforcer, memory *memoryApp.MemoryEngine, log *slog.Logger) (*Service,*Handler)` 12 LOC keeps `bootstrap.go` thin. Accepts `*postgres.Client`, `labels.Enforcer` for sensitivity filtering.

**Bootstrap `apps/api/internal/bootstrap/bootstrap.go:68,73,829-831,942-957`:** import `bridgePkg`, `labelEnforcer` already from Phase 3, `_, bridgeHandler := bridgePkg.Wire(container.PG, workspaceSvc, labelEnforcer, memoryEngine, log)`, mount `r.Group(Authenticate).Route("/context-bridge", bridgeHandler.RegisterRoutes)` under `auditMw.For("context_bridge")` (keeps wiring <15 LOC via wire.go).

**Tests (gate):**
- `bridge_test.go` — `IsConsented/IsExpired`, `ContainsAcme/ProposalMessage`, `IsValidStatus`.
- `repository_test.go` — `fakePool/fakeRow/fakeRows` for `PGRepository` coverage without Docker.
- `service_test.go:66-249` — `TestRequestBridgeDualMembershipFailure` (only source member → error), `TestRequestBridgeSameWorkspace`, `TestRequestBridgeSuccessPending`, `TestConfirmBridgeWithoutConsentDeniedRetrieval` (pending → `RetrieveWithBridge` denied), `TestConfirmBridgeWithConsentAllowed` (request→confirm→retrieve returns 1 filtered record + audit), `TestDualMembershipBothDirections`, `TestSensitivityGrantDeniedEvenIfConsented` (consented bridge into `confidential` target without HR grant filters to `public` only — even if consented, sensitivity still enforced via `FilterMemoryRecords`), `TestRetrieveWithoutConsentReturnsZero`, `TestE2EAcmeScenario` (personal calendar event "meeting with Acme investor tomorrow" → `ContainsAcme` true → `ProposalMessage` → `RequestBridge pending→ConfirmBridge→RetrieveWithBridge` returns org `MemoryRecord` about Acme, audit log exists), `TestConfirmRequiresSameActor`, `TestIsConsentedHelper`.
- `handler_test.go` — `POST /request` →202 pending, `POST /{id}/confirm` →200 consented, `POST /{id}/retrieve` without consent →403, with consent →200, `POST /detect` Acme detection.
- `go test -race ./internal/contextbridge -cover` **72.7%** ≥70% (kebab-case handler, ≤50 LOC funcs compliant with `Company_Brain_Engineering_Standards.txt`). `go vet ./internal/contextbridge` PASS.

## What was explicitly NOT done (and why)
- **No general-purpose bridging API across arbitrary N workspace pairs as reusable SDK** — one scenario (Acme keyword) only per brief, not arbitrary pairs.
- **No standing cross-workspace memory merge** — default no bridging; bridging is per-request, opt-in, expiring (24h), audited per act (arch §5, §9). No `UNIQUE(source,target,actor)` standing constraint.
- **No voice/mobile/desktop clients** — backend engine + HTTP handler only for scenario; `apps/web` "use work context?" confirm button deferred (backend gate sufficient).
- **No Commitment Memory (Phase 5), no Actions (Phase 6)** — untouched.
- **No Neo4j/Cypher sensitivity filter hardening beyond documenting** — same carry-over seam as Phase 3 (Neo4j `Where n.sensitivity IN $allowed` not yet added; embeddings not denormed; search `HybridRetriever` pipeline no `WHERE sensitivity = ANY($allowed)` SQL push; bridge currently post-filters via `FilterMemoryRecords` after `Recall` fetch, not at SQL predicate). Documented as remaining seam.
- **No `organizations` table rename** — alias via `internal/workspace` remains (arch §7.3).

## How it was verified
- `go vet ./internal/contextbridge` **PASS**, `go vet ./internal/...` **PASS**.
- `go test -race ./internal/contextbridge -cover -v` **72.7%** **PASS** (≥70%): negative isolation `TestRequestBridgeDualMembershipFailure` pass, `TestConfirmBridgeWithoutConsentDeniedRetrieval` (retrieve without consent → `ErrNotConsented`), `TestRetrieveWithoutConsentReturnsZero` pass, positive e2e `TestE2EAcmeScenario` (personal "Acme investor tomorrow" → propose → request pending → confirm → retrieve returns org "Acme" context, audit `bridge.requested/consented/retrieved` entries exist via `PGAuditWriter` fakePool), `TestSensitivityGrantDeniedEvenIfConsented` (consented bridge into `confidential` with no HR grant filters to public only), `TestConfirmRequiresSameActor`.
- **Gate: "One bridging scenario works end-to-end with explicit consent and audit trail; negative test proves no bridging without consent"** — `TestE2EAcmeScenario` is the positive, `TestRetrieveWithoutConsentReturnsZero` + `TestConfirmBridgeWithoutConsentDeniedRetrieval` are the negative proofs. Handler test proves `POST /{id}/retrieve` returns 403 until `confirm`.
- Regression: `go test -race ./internal/governance/labels -cover` 73.2% still PASS, `attention` 71.8% PASS, `workspace` 4/4 PASS — no break.

## Deviations from the architecture/vision docs
- None — matched the plan. One documented choice: package `apps/api/internal/contextbridge/` chosen over `intellicompagence/contextbridge/` because bridge is cross-cutting governance (workspace + memory + audit + labels), not intelligence-nested. Either location satisfies arch §7.2; noted in draft notes.

## Retrieval/scope audit findings
Per Operating Rule 4 — every attention+bridge retrieval call now carries `workspace_id, actor, permissions, scope, sensitivity` explicitly where touched: `BridgeService.RequestBridge/ConfirmBridge` check dual `IsMember(workspace)` (both source+target), `RetrieveWithBridge` carries `source_workspace_id, target_workspace_id, actor_id, roleIDs` separately, target fetch is explicit `memory.Recall(targetWorkspaceID, ...)` + `FilterMemoryRecords(targetWS,actor,roleIDs)` (sensitivity grant). Audit writes `audit_logs` per act `bridge.requested/consented/denied/retrieved` with `org_id=sourceWS`.
- **Scoped (tenant-filtered):** `bridge_requests` workspace-scoped, `memory.Recall` `WHERE org_id` (target), `Attention.Engine` workspace boundary, `Search StructuredQuery{OrgID,UserID}` (org+space), `document/memory` sensitivity via Phase 3 enforcer.
- **Remaining ungated seams (carried, not worsened, documented for hardening):** 1) Neo4j entities/edges no `sensitivity` property/Cypher filter (Postgres column exists, Neo4j projection does not), 2) Search `HybridRetriever` pipeline no `WHERE sensitivity = ANY($allowed)` SQL push (bridge currently post-filters after `Recall` fetch, not at SQL predicate), 3) Memory `Recall/RecallSemantic` at repository layer filters `org_id,layer` only (bridge post-filter via `FilterMemoryRecords` after fetch, not `ListRecordsFiltered` with predicate), 4) Chunk embeddings not sensitivity-denormed, 5) Collections/spaces listing not label-filtered, 6) Agent `KnowledgeSearch/GraphSearch.Gather` not passing grant — highest risk is agent reuse without scope check (same as Phase 1-3). Bridge does not worsen any: it adds per-request explicit dual check on top, default no bridging.

## Open questions / follow-ups for the founder
- Bridging persistence: pending bridges expire after 24h — confirm TTL (24h vs session scoped) before shipping `apps/web` confirm UI. Should `expires_at` be configurable per workspace or per user pref (`attention` prefs already have `max_level` pattern)?
- Audit completeness: `audit_logs` entry per `bridge.*` act is proven via `PGAuditWriter` fakePool, but `duration_ms, ip_address` are empty in bridge path — include `X-Request-ID`/`IP` from `types.RequestContext` before production.
- Target retrieval scope: bridge currently pulls `memory.Recall(target, LayerLongTerm, query)` only — should Phase 5 Commitment Memory also be bridgeable, or is bridge limited to `memory_records` + `documents` (documents not yet bridged, only memory)? Document handler not yet wired for bridge.
- Proposal trigger: `ContainsAcme` is stub keyword for gate — Phase 5 may need entity-resolution-based detection (graph `search` for Acme) rather than keyword; confirm Acme scenario stays as canonical example or swap to "latest proposal in Drive" pattern for Commitment Memory.

## Ready for next phase?
**Yes.** Gate satisfied: one bridging scenario (personal calendar event "meeting with Acme investor tomorrow" → propose `"Would you like me to use your work context?"` → consent → retrieve org context about Acme) works end-to-end with explicit consent and audit `bridge.*` entry; negative test proves no bridging without consent (`ErrNotConsented` / 403 until `confirm`). Proceed to Phase 5 (Commitment Memory, vision §3.2 Layer 3 / §6.4) only after this doc approved — same gating discipline.
