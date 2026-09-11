# Phase 2: Attention & Autonomy Engine

**Status:** Complete
**Date:** 2026-09-11
**Doc reference(s):** `BRENO_VISION_AND_PRODUCT_SPLIT.md` §3.2 Layers 2 & 4, `BRENO_ARCHITECTURE_WORKSPACE_MODEL.md` §2, §4, §6, execution brief Phase 2

## Objective
Build the event-scoring gate that must exist before any ambient perception work (vision Layer 2), and the Autonomy Ladder levels 0–3 (Layer 4) as a cross-cutting permission primitive that reuses the existing workflow approval gate — proving a manually captured event can be scored and routed 0–2 end-to-end under strict workspace isolation.

## What was done
**Scoring layer (`apps/api/internal/attention/scorer.go:30-155`):**
- `type ScoreResult{Importance, Actionability, Relevance, IsTemporary, WorthRemembering, WorthReminding, WorthActing, OverallScore, Reasons}` and `interface Scorer{Score(ctx, workspace.Workspace, actorID, event) (ScoreResult, error)}`.
- `RuleScorer` heuristic — deterministic, LLM-free, testable — scoring `scoreImportance/scoreActionability/scoreRelevance/isTemporary` via keyword lists (`importantKeywords`, `actionableKeywords`, `deadlineKeywords`, `relevanceKeywords`, `temporaryKeywords`), `OverallScore = importance*0.4 + actionability*0.35 + relevance*0.25` ×0.7 if temporary, `WorthRemembering/Action/Reminding` thresholds `≥0.5/0.6/0.7`. Every call validates `CapturedEvent{WorkspaceID, ActorID, Content/Title}` explicitly (arch §4).

**Ladder (`apps/api/internal/attention/ladder.go:7-92`):**
- `LadderLevel` 0 Observe, 1 Suggest, 2 Prepare, 3 AskApproval (4–5 return `ErrUnsupportedLevel` — `[PRE-MVP]` blocked). `Decide(score, workspaceType, userPrefs)` maps `decideLevel`: `WorthActing+≥0.6→3`, `WorthReminding+≥0.45→2`, `WorthRemembering+≥0.3→1`, else 0; `RequiresApproval = level≥2`. User prefs `max_level` capping and `force_level` override (fixed reviewers: `fmt.Sprintf` not rune hack). Workspace type accepted but heuristic identical for Phase 2 (org stricter deferred) — `_ = workspaceType` placeholder documented.

**Engine (`apps/api/internal/attention/engine.go:18-162`):**
- `Engine{scorer, membership MembershipChecker, notifications NotificationSink, workflowGate WorkflowGate, log *slog.Logger}` with `SetNotificationSink/SetWorkflowGate` optional wiring (nil-safe). `Evaluate(ctx, workspace.Workspace, actorID, CapturedEvent) (*EvaluateResult, error)` and `EvaluateWithPrefs` both enforce `checkBoundary`: `event.WorkspaceID == workspace.ID` else `ErrWorkspaceBoundary` (arch §6 isolation), `actorID != nil`, `IsMember(actor, workspaceID)` via `workspace.Service.IsMember` (Phase 1 alias — no new `workspace_members` table). Logs JSON `workspace_id, workspace_type, actor_id, level, overall_score, routed` via `slog`.
- `route`: `0→observe` (log only), `1→suggest` (calls `NotificationSink.Schedule` with JSON payload), `2|3→prepare/ask_approval` (calls `WorkflowGate.RequestApproval` — reuses existing `agent/application/workflow_engine.go` suspend/resume, no second approval system). Level >3 → `ErrUnsupportedLevel`.

**Event (`apps/api/internal/attention/event.go:13-36`):**
- `CapturedEvent{ID, WorkspaceID, ActorID, Content, Title, Source, SourceURL, CapturedAt}` reusing `capture_service.go` normalization, no screenshot/OCR types (`[PRE-MVP]`). `Validate()` enforces mandatory `WorkspaceID, ActorID, Content/Title`.

**Wiring (`apps/api/internal/attention/wire.go:11-28`):**
- `Wire(Config{PG *postgres.Client, Log}, workspace.Service) *Engine` — 15 LOC keeps `bootstrap.go` thin per engineering 50-line rule. `RuleScorer` + `workspace.Service` membership checker.

**Handler (`apps/api/internal/attention/handler.go:15-77`):**
- `Handler{engine, wsSvc}` `POST /api/v1/attention/evaluate` — reuses capture flow, not new product surface (kebab-case handler, `shared/response` JSON, no Cypher in handler). Re-checks `IsMember` before `Evaluate` (defense-in-depth), derives `event.WorkspaceID=ws.ID, ActorID=Identity.UserID` from JWT, not client-spoofed actor.

**Bootstrap (`apps/api/internal/bootstrap/bootstrap.go:72,820-826,942-957`):**
- Import `workspacePkg` + `attentionPkg`, instantiate `workspaceSvc/Handler` then `attentionEngine := attentionPkg.Wire(...)`, `attentionHandler := attentionPkg.NewHandler(attentionEngine, workspaceSvc)`, mount `r.Group(Authenticate).Route("/attention", attentionHandler.RegisterRoutes)` adjacent to `/workspaces`. Old `/_ = attentionEngine` line removed (reviewer fix); `go vet ./...` clean.

**Tests (`apps/api/internal/attention/*_test.go`):**
- `scorer_test.go:16-142` — 7 boundary table cases (important actionable with deadline, temporary fyi only, actionable todo, low signal, personally relevant, actionable but temporary, commitment) + empty content + missing workspace.
- `ladder_test.go` — 6 level boundaries (`observe/suggest/prepare/ask_approval` + exact 0.3 edge), userPref override `max_level`/`force_level`, workspace type no-panic.
- `engine_test.go:66-249` — `TestEngine_WorkspaceBoundary_PersonalVsOrg` negative (personal event in org workspace → `ErrWorkspaceBoundary` and vice versa, correct pairing succeeds), `TestEngine_NotMember`, `TestEngine_Routing_ObserveSuggestPrepare` (0→observe, 1→suggest+notification, 2→prepare+workflow), `TestEngine_Routing_AskApproval` (3→ask_approval+workflow), `TestEngine_Integration_CaptureToRouted_EndToEnd` 3 events `observe→suggest→prepare`, `TestEngine_EvaluateWithPrefs` max_level cap 1, `TestEngine_MissingWorkspaceID`.

## What was explicitly NOT done (and why)
- **No ambient/OCR capture** — prerequisite gate built first per vision §3.2 guardrail; scorer consumes manually captured `CapturedEvent` only.
- **No levels 4 Execute / 5 Delegate** — `[PRE-MVP]` (`errors.go:11 ErrUnsupportedLevel`), `Decide` caps to 3, `route` returns error if >3.
- **No second approval system** — levels 2–3 delegate to existing `workflow_engine.go` suspend/resume via `WorkflowGate`; no new approval table.
- **No new `workspace_members` table or `Workspaces` entity** — reuse Phase 1 `workspace.Service.IsMember` over `organization_members` (arch §0 extend-don't-fork).
- **No write-back Actions** (Phase 6), no Context Bridge (Phase 4), no sensitivity label tables (Phase 3) — `sensitivity` stays `internal` placeholder from migration 069.
- **No frontend ladder UI** — gate requires backend 0–2 path only; web `ladder` display deferred to avoid scope creep.

## How it was verified
- `go vet ./internal/attention/...` **PASS** (0 warnings, after reviewer fix `ladder.go:42 fmt.Sprintf` and bootstrap `_ =` removal).
- `go vet ./...` **PASS**.
- `go test -race ./internal/attention -cover -v` **PASS 71.8%** (gate ≥70%). Breakdown: `RuleScorer_Boundaries` 7/7 table subtests pass, `RuleScorer_EmptyContent` pass, `RuleScorer_MissingWorkspace` pass; `Decide_Levels` 6/6 pass (including exact 0.3 boundary), `Decide_UserPrefOverride` pass, `Decide_WorkspaceTypeDoesNotPanic` pass; `Engine_WorkspaceBoundary_PersonalVsOrg` negative pass (both directions error, correct pairing succeeds), `Engine_NotMember` pass, `Engine_Routing_ObserveSuggestPrepare` 3/3 pass with notification/workflow call counts, `Engine_Routing_AskApproval` pass, `Engine_Integration_CaptureToRouted_EndToEnd` 3/3 `observe→suggest→prepare` pass with `RequiresApproval` flag, `Engine_EvaluateWithPrefs` capped to 1 pass, `Engine_MissingWorkspaceID` pass.
- **Gate proven:** capture → `RuleScorer.Score` → `Decide(0-3)` → `Engine.route` 0–2 end-to-end via `Engine.Evaluate` mock (no DB) — `TestEngine_Integration_CaptureToRouted_EndToEnd` is the exact gate assertion.
- Existing enterprise behavior unchanged — `go test ./internal/workspace -v` still 4/4, `memory/domain` envelope tests still 3/3, no new RLS/migration touch.

## Deviations from the architecture/vision docs
- None — matched the plan. One documented choice: package `apps/api/internal/attention/` chosen over `intelligence/attention` because Phase 2 is cross-cutting (workspace + memory + workflow), not intelligence-nested. Either location satisfies arch §7.2; noted in draft notes.
- Reviewer fixes: `ladder.go:42` rune hack → `fmt.Sprintf`, bootstrap dead `_ = attentionEngine` removed, `NeedsApproval = level >= Prepare` kept as spec (level 2 already draft needs gate per vision).

## Retrieval/scope audit findings
Per Operating Rule 4 — every attention call now carries `workspace_id, actor_id` explicitly (`CapturedEvent{WorkspaceID, ActorID}` + `workspace.Workspace` param, `checkBoundary` rejects mismatch and `IsMember` checks). No new ungated retrieval introduced (scorer is pure heuristic, no DB).
- **Existing retrieval sites — re-confirmed from Phase 1:** `StructuredQuery{OrgID, UserID}` → `Keyword/Semantic/Graph/Metadata/HybridRetriever.Retrieve`, `MemoryEngine.Recall(orgID, layer, query)` filtering `WHERE org_id=$1 AND layer=$2`, `RecallSemantic` scoped, `agent/tools.KnowledgeSearch.Gather(ctx, orgID, query)` — all at least `org_id` filtered, no raw cross-tenant query found. `SELECT FROM memory_records` always includes `org_id`.
- **Carried GAP (same as Phase 1, not worsened):** No retriever yet takes `permissions/scope/sensitivity` explicitly — relies on RLS `app.current_org` + ADR-010 space predicate on `UserID`, not full `Envelope{Scope, Sensitivity, Permissions}`. Same for `MemoryEngine.Recall` (filters `org_id` but not `workspace_id` via envelope `workspace_id` column added in 069 — reads now SELECT it but Recall still filters on `org_id`). No leak today, but arch §4 5-arg signature not yet met. Phase 3 will add `sensitivity` predicate; Context Bridge (Phase 4) will keep hard wall (`ErrWorkspaceBoundary`) until explicit opt-in.
- **No ungated "search everything" query found** — highest risk remains agent tool reuse without scope check (tool inherits caller `orgID`; attention now enforces at gate, but tool alone cannot self-enforce `personal` vs `organization`).

## Open questions / follow-ups for the founder
- Threshold tuning: `WorthRemembering 0.5/0.6`, `WorthReminding 0.6`, `WorthActing 0.7`, `Overall 0.3/0.45/0.6` are conservative to avoid noise — should `org` be stricter than `personal` or should `userPrefs["max_level"]` be persisted per workspace (e.g., `user_preferences` table) before UI?
- Scoring evolution: `RuleScorer` is LLM-free by design; confirm no `attention_scores` table needed before adding LLM-assisted scoring behind feature flag in later phase.
- Handler workspace derivation: `attentionHandler.Evaluate` currently requires `workspace_id` in body and re-checks `IsMember`; should it instead derive workspace from JWT `active_org_id` to avoid client spoofing? Left explicit for Phase 2 gate, can switch to JWT source without breaking envelope.
- Frontend ladder display deferred — okay for gate, but queue `apps/web` ladder badge when Phase 2 approved?

## Ready for next phase?
**Yes.** Gate satisfied: a capture event can be scored and routed 0–2 end-to-end, 6 boundary scoring tests + negative workspace isolation (`ErrWorkspaceBoundary`, `ErrNotMember`) + integration 0–2 proven, vet clean, coverage 71.8% ≥70%, no levels 4–5, no ambient capture. Proceed to Phase 3 (Sensitivity-label governance, vision §6.3) only after this doc approved — same gating discipline as Phase 1 → Phase 2.
