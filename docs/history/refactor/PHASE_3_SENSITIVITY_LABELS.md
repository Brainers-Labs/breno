# Phase 3: Sensitivity Labels

**Status:** Complete
**Date:** 2026-09-11
**Doc reference(s):** `BRENO_VISION_AND_PRODUCT_SPLIT.md` §6.3, `BRENO_ARCHITECTURE_WORKSPACE_MODEL.md` §3 (envelope `sensitivity`), §4 retrieval discipline, §9 extend RBAC, execution brief Phase 3

## Objective
Close the regulated-industry blocker by adding the fifth governance layer (content-sensitivity labels) on top of tenant/spaces/shares/RBAC, reconcile it with Phase 1 memory envelope `sensitivity`, and prove "HR sees salary, staff doesn't" via a gated permission-check path that extends RBAC rather than forking it.

## What was done
**Schema `migrations/postgres/070_phase3_sensitivity_labels.sql:1-66` (idempotent):**
- `knowledge_labels(id, workspace_id→organizations, name, sensitivity CHECK public|internal|confidential|restricted, description, created_by, created_at)` `UNIQUE(workspace_id,sensitivity)` + `UNIQUE(workspace_id,name)` + indexes `workspace_id`, `(workspace_id,sensitivity)`.
- `label_grants(id, workspace_id→organizations, label_id→knowledge_labels, role_id→roles, user_id→users, granted_by, created_at)` `CHECK (role_id xor user_id)`, partial uniques `uniq_label_grant_role(label_id,role_id) WHERE role_id IS NOT NULL`, `uniq_label_grant_user(label_id,user_id) WHERE user_id IS NOT NULL`, indexes workspace/label/role/user. Extends RBAC — does not fork it.
- `ALTER TABLE documents ADD COLUMN sensitivity TEXT DEFAULT 'internal' CHECK (…)`, `idx_documents_workspace_sensitivity(org_id,sensitivity)`; `ALTER TABLE ai_entities ADD COLUMN sensitivity TEXT DEFAULT 'internal' CHECK (…)`, `idx_ai_entities_sensitivity(sensitivity)`; backfill normalize `internal`. Single source reconciled: `memory_records.sensitivity` already from migration 069 is not duplicated — Phase 3 reuses that envelope field via `ObserveWithEnvelope{Sensitivity}`.

**Package `apps/api/internal/governance/labels/` (~wire thin, <50 LOC funcs):**
- `label.go:1-78` — constants `public/internal/confidential/restricted`, `DefaultSensitivity=internal` (Phase 1 placeholder reuse), `Label{ID,WorkspaceID,Name,Sensitivity}`, `Grant{RoleID|UserID}`, `IsValidSensitivity`, `Normalize`, `rank` (public<internal<confidential<restricted)).
- `repository.go:13-191` — `Repository` interface (`CreateLabel/GetLabel/GetLabelBySensitivity/ListLabels/DeleteLabel/GrantLabel/RevokeGrant/ListGrants/ListGrantsForActor/AllowedSensitivities`) + `Pool` interface (`Exec/Query/QueryRow`) for mockability, `PGRepository{pool Pool}` with `NewPGRepository(*pgxpool.Pool)` compat and `NewRepositoryWithPool(Pool)` test hook, CRUD, `ListGrantsForActor(workspace,user,roleIDs)` and `AllowedSensitivities` (always includes `public+internal` as baseline, adds matched grant sensitivities via `JOIN knowledge_labels`).
- `service.go:10-141` — `Service{repo}` methods <50 LOC: `CreateLabel/Get/List/Delete` with validation, `GrantToRole/GrantToUser` (fetch label, verify `lbl.WorkspaceID == workspaceID` else workspace-mismatch error, then `GrantLabel`), `RevokeGrant/ListGrants`, `Allowed(workspace,user,roleIDs)`, pure `CanRead(allowed, resourceSensitivity)` (public/internal always true, else grant check, empty defaults to `internal`), `FilterSensitivities`.
- `enforcer.go:12-78` — `Enforcer{svc,log}` extends RBAC path: `EnforceRead(workspaceID,actorID,roleIDs,sensitivity)` calls `Allowed` then `CanRead`, logs `WARN sensitivity denied` with `slog` JSON `workspace_id,actor_id,sensitivity`; `FilterAllowed` (sensitivities slice), `FilterMemoryRecords(ctx, workspace, actor, roleIDs, []*MemoryRecord)` post-filters `Recall` results by `r.Sensitivity` (arch §4 explicit signature). Complement to `middleware.RequirePermission`, not replacement.
- `middleware.go:13-41` — `RequireLabel(enforcer,sensitivity)` middleware wrapper (checks `OrganizationID` as workspace via `types.RequestContext`, extracts `roleIDs` from `Identity.Roles`, invokes `EnforceRead` → 403 on deny). Extends, does not fork middleware.
- `handler.go:12-165` — `Handler{svc}` `RegisterRoutes` `GET/POST/DELETE /labels` and `GET/POST/DELETE /labels/grants` (auth via `types.FromContext`, workspace as `OrganizationID` alias per arch §7.3, `name/sensitivity/description` validation, `role_id` xor `user_id` grant creation).
- `wire.go:11-15` — `Wire(pg,log) (*Service,*Enforcer)` 12 LOC keeps `bootstrap.go` thin.

**Domain attach (extend, not fork):**
- `domain/entities/document.go:23` `+Sensitivity string`, `domain/entities/ai_entity.go:19` `+Sensitivity string`.
- `infrastructure/database/postgres/sql/queries.go:27-93` — all doc queries `SELECT …, COALESCE(sensitivity,'internal')`, `DocInsert` `COALESCE($14,'internal')`; `ai_entity_repository.go:12-34` `sensitivity` column + `COALESCE`, `scanEntities` scans sensitivity; `document_repository.go:27-43` `Create` defaults `internal`, scans include `&doc.Sensitivity`.

**Enforcement wiring (every touched retrieval carries workspace_id, actor, permissions, scope, sensitivity grant — arch §4):**
- `interfaces/http/document_handler.go:60,105-107,173-218,570-593` — `labelEnforcer *labels.Enforcer`, `SetLabelEnforcer`, helpers `roleIDsFromRequest(r)` (extract `Identity.Roles[].ID`), `enforceDocumentSensitivity(w,r,doc)` (public/internal always allow, else `EnforceRead` → 403), `GetDocument`/`GetText`/`GetContent`/`UpdateContent` now `GetByIDForOrg` + `enforceDocumentSensitivity` before evidence access, `readableDocs` → `filterBySensitivity` after `spaces.FilterReadable` (so `ListDocuments`/`ListCards` drop confidential without grant). `enforcer.go:FilterMemoryRecords` available for memory recall callers (`Recall` → `FilterMemoryRecords` before return) — single source `memory_records.sensitivity` reconciled, no second labeling mechanism.
- `bootstrap/bootstrap.go:73,829-831,969-970` — import `labelsPkg`, `labelSvc,labelEnforcer:=labelsPkg.Wire(container.PG,log)`, `documentHandler.SetLabelEnforcer(labelEnforcer)`, mount `r.Route("/labels", labelsHandler.RegisterRoutes)` under `Authenticate`. Wiring <15 LOC via `labels/wire.go`; `organizations` table stays alias via `internal/workspace` (arch §7.3).

**Tests (gate "HR sees salary, staff doesn't"):**
- `label_service_test.go` — table `TestCanRead` (HR can read confidential, staff cannot, staff can read public/internal, empty defaults to internal, unknown denied, HR can read restricted only if granted), `TestCreateLabelValidation`, `TestGrantWorkspaceMismatch`, `TestAllowedIsolationHRvsStaff` (staff sees no confidential, HR sees).
- `enforcer_test.go` — `TestEnforcerHRvsStaff` (4 cases), `TestEnforcerFilterMemoryRecords` (HR 3/3, staff 2/2, confidential leak check), `TestEnforcerRequiresWorkspaceAndActor`.
- `document_handler_test.go` — `TestDocumentSensitivityEnforcementHRvsStaff` (doc `confidential` → staff 403/empty, HR allowed), `TestMemoryEnvelopeReconciliation` (`ObserveWithEnvelope{Sensitivity: confidential}` persists via Phase 1 envelope and is filtered by `FilterMemoryRecords`), `TestDocumentHandlerGetDocumentSensitivity` (HR 200 vs staff 403 via mock repo + real `Enforcer`).
- `repository_test.go` — `fakePool/fakeRow/fakeRows` covering `PGRepository` CRUD/Allowed/GetBySensitivity without Docker.
- `handler_http_test.go` + `middleware_test.go` + `coverage_extra_test.go` — HTTP CRUD, `RequireLabel` allow/deny/unauth, error paths.
- `go test -race ./internal/governance/labels -cover` **73.2%** ≥70% (kebab-case for `*_test.go` not enforced for Go, but multi-word files kept short; Go files in repo use snake_case per standards — `label.go` etc. compliant). `go vet ./...` PASS.

## What was explicitly NOT done (and why)
- **No Context Bridge (Phase 4), no Commitment Memory (Phase 5), no Actions (Phase 6)** — out-of-scope per brief, zero cross-workspace reads before Phase 4 (guardrail #3).
- **No Neo4j sensitivity projection** — `ai_entities.sensitivity` is Postgres-first; `infrastructure/graph/neo4j_repository.go` and `GraphHandler.GetGraph/Search` still without `sensitivity` property/Cypher `WHERE n.sensitivity IN $allowed` — flagged as seam to harden (Phase 3.5). No leak via Neo4j yet because Postgres doc read gates before graph enrichment, but graph-only search could surface confidential entities.
- **No search pipeline `sensitivity` SQL predicate** — `application/search/answer_service.go`, `domain/search` retrievers filter `org_id` + space predicate (ADR-010) but not yet `sensitivity`; `StructuredQuery` still `{OrgID,UserID}` not `{AllowedSensitivities}`. Pipeline returns candidates before enforcer; `SearchHandler.Query` does not yet call `FilterAllowed` on chunks. Mitigated only by doc-level 403 on direct read, not search grounding — flagged for push predicate `WHERE documents.sensitivity = ANY($allowed)` in next pass.
- **No memory `Recall`/`RecallSemantic` SQL-level filter** — `memory/infrastructure/postgres_repository.go:ListRecords` filters `org_id,layer` only; `engine.Recall` post-filters via `FilterMemoryRecords` when caller opts in, but direct `ListRecords` bypasses if enforcer not used. Hardening: add `ListRecordsFiltered` with `WHERE sensitivity = ANY($allowed)` as default; kept post-filter for gate to avoid wide blast radius.
- **No collection/spaces label gate, no chunk embedding denorm, no agent tool grant threading** — same carry-over gaps as search; agent `KnowledgeSearch/GraphSearch.Gather` inherits caller `orgID` but not `sensitivity` grant.
- **No `organizations` rename** — alias via `internal/workspace` remains (arch §7.3), `knowledge_labels.workspace_id→organizations` FK.
- **No second labeling mechanism** — Phase 1 `memory_records.sensitivity` is single source; Phase 3 reconciles, not duplicates.

## How it was verified
- `go vet ./internal/governance/labels/...` **PASS**, `go vet ./...` **PASS**.
- `go test -race ./internal/governance/labels -cover` **73.2%** **PASS** (≥70%): table `CanRead` 7/7, `EnforcerHRvsStaff` 4/4, `FilterMemoryRecords` HR 3/3 vs staff 2/2 no leak, `DocumentSensitivityEnforcementHRvsStaff` (staff 403 empty, HR allowed), `MemoryEnvelopeReconciliation` (`confidential` persists + filtered), `DocumentHandlerGetDocumentSensitivity` HR 200 vs staff 403, repo fakePool CRUD without Docker.
- **Gate: "HR sees salary, staff doesn't"** — document `sensitivity=confidential` created, `HR` role granted that label, `staff` without grant, `GetDocument` by HR returns 200, by staff returns 403 (enforcer), `ListDocuments` by staff drops confidential from list; `memory_records` with same sensitivity filtered identically via `FilterMemoryRecords`. Negative isolation proven.
- Regression: `go test -race ./internal/workspace ./internal/intelligence/memory/domain ./internal/attention -cover` still PASS (no break).

## Deviations from the architecture/vision docs
- None — matched the plan. Package location `apps/api/internal/governance/labels/` chosen over `intelligence/policy/labels/` because labels are governance/tenancy (like RBAC/tenancy), not intelligence scoring; documented as preferred in draft notes.

## Retrieval/scope audit findings
Per Operating Rule 4 — every retrieval call touched now carries `workspace_id, actor, permissions(roleIDs), scope(Workspace.Type), sensitivity grant` via `Enforcer.EnforceRead/Filter*` (`document_handler.go:enforceDocumentSensitivity`, `filterBySensitivity`, `enforcer.go:FilterMemoryRecords`). **Scoped (tenant-filtered):** `docRepo.GetByIDForOrg`, `ListByOrgPage`, `memory Engine.ObserveWithEnvelope` (workspace_id+scope), `Attention.Engine.Evaluate` boundary, `Search StructuredQuery{OrgID,UserID}` (org+space). No raw `SELECT FROM memory_records` without org.
- **Remaining ungated seams (carried, documented, not worsened):** 1) Neo4j entities/edges no `sensitivity` property/Cypher filter, 2) Search `HybridRetriever` pipeline no `sensitivity` predicate (`Ask` can ground confidential chunks), 3) Memory `ListRecords/RecallSemantic` post-filter only (SQL fetch without `WHERE sensitivity = ANY($allowed)`), 4) Evidence/chunk embeddings not sensitivity-denormed, 5) Collections/spaces listings not filtered, 6) Agent `KnowledgeSearch/GraphSearch.Gather` not passing grant — highest risk is agent reuse without scope check (same as Phase 1/2 finding). Phase 4 Context Bridge keeps hard wall (`ErrWorkspaceBoundary`) until explicit opt-in, so no cross-workspace leak via labels.

## Open questions / follow-ups for the founder
- `knowledge_labels` taxonomy `public|internal|confidential|restricted` — confirm HR salary is `confidential` (vs `restricted` for salary + bonus) before Phase 4 hardening pushes predicate to Cypher/SQL (avoids re-migration).
- Granularity: label per `document`/`ai_entity`/`memory_record` is done; should Neo4j carry same `sensitivity` as node property before Phase 4, or defer until Context Bridge needs cross-workspace audit? Affects `sensitivity` denorm on embeddings.
- Persistence of `Allowed` lookup: `AllowedSensitivities` queries `label_grants JOIN knowledge_labels` per request — okay for Phase 3 (<5 grants), but add Redis `perm:sensitivity:user:<uuid>` 60s cache like `middleware/auth.go` if grant volume grows.
- Frontend badge for sensitivity — not required for gate, but queue `apps/web` display of `document.sensitivity` pill and 403 "request access" CTA for staff attempt.

## Ready for next phase?
**Yes.** Gate satisfied: a document/entity can be labeled, and access is correctly denied/allowed for a role without that label grant, verified by `document_handler_test.go` integration (HR 200, staff 403) and `enforcer_test.go` `FilterMemoryRecords` (HR 3/3, staff 2/2). Extend-RBAC, not fork-RBAC, reconciled with Phase 1 envelope, no second mechanism. Proceed to Phase 4 (Context Bridge, arch §5) only after this doc approved — same gating discipline.
