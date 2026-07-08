# BrainersOS — Remaining Work: Phase 2 & Phase 3 (Agent Reference)

**Status as of 2026-07-08** · Branch `fix/audit-remediation-2026-07-07`
**Audience:** engineers/agents continuing the full-stack remediation started in `audit_report_fullstack_07_07_2026.md`.
**Purpose:** a precise, buildable spec for the work that remains after Phase 0 (unbreak broken flows) and Phase 1 (make the frontend deployable), both of which are **DONE**. This document is the source of truth for Phase 2 and Phase 3.

> Read this with `audit_report_fullstack_07_07_2026.md` (the findings) open. Every endpoint below was verified against `apps/api/internal/bootstrap/bootstrap.go` and the relevant handler on this branch. Do not trust route names from memory — re-verify against the router before wiring a BFF route, and let the contract test (below) catch drift.

---

## 0. What is already done (do not redo)

**Phase 0 (commits `afa35b0`, `d51f6ae`):** real `/auth/register`, `/auth/forgot-password`, `/auth/reset-password`, `GET/PUT /me`; fixed profile + timeline BFF; single normalized API origin; httpOnly/Secure auth cookie; deleted dead `lib/api/client.ts` + `lib/env.ts`; **BFF↔backend contract test** at `apps/api/internal/apidocs/contract_test.go`.

**Phase 1 (commits `19c998f`, `fd6ce85`):** `next.config` standalone output; production web Dockerfile (`infra/docker/frontend/Dockerfile.prod`); k8s `deployment-web.yaml` + `service-web.yaml`; ingress split (`/api/v1`→API, `/`→web); two-tier network policy; Playwright login→dashboard smoke; hardened frontend CI (`--legacy-peer-deps`) + e2e job.

**Conventions established (follow them):**
- **All BFF routes** import from `apps/web/lib/server/backend.ts`: `backendUrl('/path')` (adds `/api/v1`, normalizes origin), `authHeaders(request)` (forwards the httpOnly `token` cookie as Bearer), `setAuthCookie`/`clearAuthCookie`. Never re-declare `API_BASE` or read `process.env` in a route.
- **Never take `org_id` from the request** in a page/BFF — the backend derives tenant from the JWT. (Several backend handlers still hardcode a mock org; see §Backend-gaps.)
- **The contract test is a hard gate.** Any new BFF route whose backend target isn't registered in the Go router fails CI. When you add a BFF route, its backend endpoint must exist first.
- **Pages** are client components (`'use client'`) that `fetch('/api/…')` (the BFF), render loading/empty/error states (`components/ui/{skeleton,empty-state,toast}.tsx`), and never call the Go API directly.
- **Auth state** comes from the stored profile (`lib/auth.ts`), not the token (httpOnly, unreadable in JS).

---

## 1. Phase 2 — Close the credibility gap (build the missing UI)

**Problem this solves:** ~two-thirds of the backend REST surface has no UI. The product's differentiating subsystems — trust, agents, workflows, governance, usage, events, memory — are invisible to users even though the backend implements them. Build them in the priority order below.

Each subsystem section gives: **backend endpoints (verified)**, **backend gaps to fix first**, **BFF routes to add**, **pages/components to build**, and **acceptance criteria**.

### 1.1 — Trust / Explainability screen  ★ build first

**Why first:** it surfaces the platform's core "evidence-based AI" value, the backend `/trust/*` API is complete and tested, and it makes the confidence/grounding data already produced by the RAG pipeline visible.

**Backend endpoints** (mounted under `/api/v1/trust`, all `Authenticate` + rate-limited):
| Method | Path | Handler | Returns |
|---|---|---|---|
| GET | `/trust/entity/{id}` | `GetEntityScore` | overall/semantic/retrieval/grounding trust for an entity |
| GET | `/trust/conflicts` | `GetConflicts` | knowledge conflicts (val_a vs val_b, sources, status) |
| POST | `/trust/conflicts/{id}/resolve` | `ResolveConflict` | mark a conflict resolved (notes, resolvedBy) |
| GET | `/trust/provenance/{id}` | `GetProvenance` | entity/search provenance chain |
| GET | `/trust/reasoning/{id}` | `GetReasoning` | reasoning-trace steps for a history id |
| GET | `/trust/explain/{id}` | `GetExplain` | full explainability bundle for an answer |
| GET | `/trust/alerts` | `GetAlerts` | hallucination/conflict/low-confidence alerts |
| GET | `/trust/metrics` | `GetMetrics` | org-level trust/AI metrics |

Handlers: `apps/api/internal/interfaces/http/trust_handler.go`; engine: `apps/api/internal/trust/engine.go` (types in `apps/api/internal/domain/trust/entities.go`).

**Backend gaps to fix first:** none blocking — the trust engine reads org from context. Verify each handler uses `orgUUIDFromRequest`/identity (not a hardcoded org) before wiring.

**BFF routes to add** (`apps/web/app/api/trust/…/route.ts`): `entity/[id]`, `conflicts`, `conflicts/[id]/resolve`, `provenance/[id]`, `reasoning/[id]`, `explain/[id]`, `alerts`, `metrics`.

**Pages/components:**
- `app/(dashboard)/trust/page.tsx` — trust dashboard: metrics tiles (avg grounding, hallucination rate, open conflicts, alert count), an alerts list, and a conflicts table with inline **Resolve** action.
- `app/(dashboard)/trust/conflicts/[id]/page.tsx` (or a drawer) — side-by-side value A vs value B with source attributions and a resolve form.
- **Surface trust inline in Search:** on `app/(dashboard)/search/page.tsx`, render the existing `components/ui/confidence-gauge.tsx` against the answer's grounding score and link "why?" → `/trust/explain/{historyId}` (the search `ask` response already carries a history id).
- Add a **Trust** entry to `components/layout/sidebar.tsx`.

**Acceptance:** conflicts list renders and Resolve round-trips; an answer shows a confidence gauge + working "explain" link; contract test green.

### 1.2 — Agents & Workflows

**Backend endpoints** — Agents mounted under `/api/v1/agents` (`AgentHandler.RegisterRoutes`, `apps/api/internal/agent/interfaces/http/agent_handler.go`); the same handler also mounts `/api/v1/agents/workflows/*`:
| Method | Path | Handler |
|---|---|---|
| GET | `/agents/` | `ListAgents` |
| POST | `/agents/tasks` | `SubmitTask` |
| GET | `/agents/tasks/{id}` | `GetTask` |
| GET | `/agents/workflows/runs` | `ListRuns` |
| GET | `/agents/workflows/runs/{id}` | `GetRun` |
| GET | `/agents/workflows/runs/{id}/steps` | `ListSteps` |
| POST | `/agents/workflows/steps/{step_id}/approve` | `ApproveStep` |
| POST | `/agents/workflows/runs/{id}/cancel` | `CancelRun` |
| POST | `/agents/workflows/runs/{id}/retry` | `ResumeRun` |
| GET | `/agents/goals`, POST `/agents/goals`, GET `/agents/goals/{id}` | reasoning goals |
| GET | `/agents/decisions`, `/agents/decisions/{id}` | decisions |
| GET | `/agents/plans/{id}` | plan |
| GET | `/agents/reflections/{run_id}` | reflection |

**Backend gaps to fix first:** confirm `SubmitTask` reads org/actor from identity (it takes `orgID uuid.UUID` — verify the handler passes `reqCtx.Identity.OrganizationID`, not a mock).

**BFF routes:** mirror the paths under `apps/web/app/api/agents/…`.

**Pages/components:**
- `app/(dashboard)/agents/page.tsx` — agent catalog (`ListAgents`) + a "Run task" form (`SubmitTask`) with task status polling (`GetTask`).
- `app/(dashboard)/workflows/page.tsx` — runs table (`ListRuns`) with status badges.
- `app/(dashboard)/workflows/[id]/page.tsx` — run detail: step timeline (`ListSteps`), **Approve** on human-approval steps, **Cancel**/**Retry** actions, linked reflection.
- Sidebar entries for Agents and Workflows.

**Acceptance:** submit a task and watch it progress; open a run, approve a pending step, cancel/retry a run; all actions round-trip.

### 1.3 — Governance (policies)

**Backend endpoints** — `/api/v1/governance/policies` (now behind `Authenticate` + `system:manage`; `PolicyHandler`, `apps/api/internal/intelligence/policy/interfaces/http/`):
| Method | Path | Handler |
|---|---|---|
| GET | `/governance/policies/` | `ListPolicies` |
| POST | `/governance/policies/` | `CreatePolicy` |

**Backend gaps to fix first (REQUIRED):** `ListPolicies` (and likely `CreatePolicy`) still contain `uuid.MustParse("00000000-…0001") // Mock org context` — they operate on a hardcoded org, not the caller's. **Fix these to read `reqCtx.Identity.OrganizationID` before building any UI**, or the screen will read/write the wrong tenant's policies. Consider adding `GET /{id}`, `PUT /{id}`, and enable/disable to make the screen useful.

**Pages:** `app/(dashboard)/governance/page.tsx` — policy list + create form (PDP/PEP/PAP model: name, version, target resource/action, effect, conditions). Admin-gated in the UI (role check) to match the `system:manage` backend requirement.

**Acceptance:** an admin can list/create a policy scoped to their org; a non-admin is not shown the screen.

### 1.4 — Usage / Billing

**Backend endpoint:** `GET /api/v1/usage` (`usageHandler.GetUsage`, `apps/api/internal/interfaces/http/usage_handler.go`) → per-metric rollups (`rag_query`, `llm_tokens`, `document_ingest`, `agent_run`, `workflow_run`, `connector_sync`; see `apps/api/internal/metering/metering.go`).

**Pages:** `app/(dashboard)/admin/usage/page.tsx` — usage dashboard: metric tiles + a time-series/bar chart per metric, with a range selector (`?since=`). Add to the admin nav.

**Acceptance:** usage numbers render per metric for the caller's org; range selector re-queries.

### 1.5 — Events / ENS (observability)

**Backend endpoints** — `/api/v1/events` (`eventHandler`, `apps/api/internal/interfaces/http/event_handler.go`):
| Method | Path | Notes |
|---|---|---|
| GET | `/events/stream` | **SSE** — real-time event feed |
| GET | `/events/replay` | replay by aggregate |
| POST | `/events/publish` | publish (admin/debug) |
| GET | `/events/trace/{correlation_id}` | causal trace |
| GET | `/events/dlq` | dead-letter queue |
| GET | `/events/triggers`, POST `/events/triggers` | trigger routing rules |

**This is where the frontend's first SSE consumer belongs.** `/events/stream` is `text/event-stream`; the BFF must proxy streaming (return the upstream `ReadableStream`, do not buffer) — this is the one BFF route that cannot use the simple JSON proxy pattern.

**Pages:** `app/(dashboard)/admin/events/page.tsx` — live event stream (EventSource against a streaming BFF route), a DLQ table, and a triggers editor. Admin-gated.

**Acceptance:** the live feed shows events as they occur; DLQ rows render; a trace id resolves its chain.

### 1.6 — Memory Engine

**Backend endpoints** — `/api/v1/intelligence/memory` (`MemoryHandler.RegisterRoutes`): `POST /remember`, `/recall`, `/forget`, `/reinforce`, `/consolidate`, `/feedback`; `GET /patterns`, `/metrics`, `/history/{id}`.

**Pages:** `app/(dashboard)/memory/page.tsx` — recall search box, discovered patterns list (`/patterns`), memory metrics, and a consolidate action. Lower priority (more of an internal/ops view).

**Acceptance:** recall returns memories; patterns render; consolidate round-trips.

### 1.7 — Fill graph gaps (existing screen)

The graph page uses ~6 of 14 backend graph endpoints. Unused, worth surfacing: `GetSubgraph` (`/graph/subgraph` — use for pagination on large graphs instead of pulling the whole graph), `GetGraphDiff` (`/graph/diff`), `GetBlastRadius` (`/graph/blast-radius/{id}`), `GetNodePath` (`/graph/path`), `GetGDSRunMetrics` (`/graph/gds/metrics`). Add subgraph pagination first (perf).

### 1.8 — Plugins & MCP (lowest priority)

`/api/v1/plugins/*` (list/install/uninstall/enable/disable, `system:manage`) and `/api/v1/mcp/*` exist. A plugin-management admin screen is possible but low value for end users; defer unless there's a product need. **Note:** plugin install takes a server-side path — a UI should offer an upload/registry flow, not a raw path field.

---

## 2. Phase 3 — Hygiene & polish

These are safe, mostly-mechanical improvements. Do them alongside Phase 2 or after.

1. **Consolidate state directories.** Merge `apps/web/context/` (GraphContext), `apps/web/contexts/` (auth), and `apps/web/store/` (ui) into one convention (recommend `contexts/`). Update imports. Delete the empty `hooks/` dir or populate it (item 2).
2. **Shared `useApi` hook.** The dashboard, `assistant`, and `search` pages each POST `/api/search/ask` independently. Extract a `hooks/useApi.ts` (loading/error/data) and a `hooks/useAsk.ts`; dedupe the three Q&A surfaces.
3. **Wire orphaned admin pages into nav.** `admin/users`, `admin/providers`, `admin/connectors`, `admin/audit` exist but are reachable only by URL. Add them to `components/layout/sidebar.tsx` (role-gated), plus the new Phase 2 admin screens (usage, events).
4. **Streaming answers.** Once `/events/stream` SSE plumbing exists (§1.5), stream long RAG answers instead of blocking, if the backend `search/ask` supports it (verify; may need a streaming variant).
5. **Silent token refresh.** `/auth/refresh` exists but the UI never calls it — sessions hard-expire at 15 min (access token TTL). Add a refresh-on-401 interceptor in the BFF or a timer in auth-context.
6. **SSO button.** `/auth/oidc/login` exists; add a "Sign in with SSO" button on the login page that completes the OIDC front-channel and posts the id_token.
7. **Frontend dependency health.** `npm ci` needed `--legacy-peer-deps` (Next 15 / React 19 RC). Track upgrading to stable Next/React so the flag can be dropped.
8. **Frontend error tracking / RUM.** There is none. Add a client error boundary reporter (Sentry or equivalent) — Datadog-tier tenants expect it.

---

## 3. Backend gaps discovered (fix before/with the UI that needs them)

| Gap | Location | Impact | Fix |
|---|---|---|---|
| **Governance handlers use a hardcoded mock org** | `policy/interfaces/http/*.go` — `uuid.MustParse("…0001") // Mock org context` in `ListPolicies`/`CreatePolicy` | governance screen would read/write the wrong tenant | read `reqCtx.Identity.OrganizationID` |
| Governance CRUD is thin | same | only list/create | add `GET/{id}`, `PUT/{id}`, enable/disable |
| No `search/ask` streaming variant (verify) | `search_handler.go` | can't stream answers | add SSE variant if product wants streaming |
| Verify agent `SubmitTask` uses identity org | `agent_handler.go` | possible cross-tenant task submit | scope to identity |

**General rule:** before building any Phase 2 screen, grep the target handler for `MustParse("00000000` / `Mock` and confirm it derives org from `types.FromContext(r.Context()).Identity`. The Phase 0/security work fixed the HTTP handlers it touched, but the un-UI'd subsystems were never exercised and may retain mock-org shortcuts.

---

## 4. Build order & rough effort

| Order | Item | Effort | Blocking? |
|---|---|---|---|
| 1 | Trust/Explainability (§1.1) | M | product-facing value; unblock demos |
| 2 | Agents & Workflows (§1.2) | L | core differentiation |
| 3 | Governance (§1.3) + backend org fix (§3) | M | needs backend fix first |
| 4 | Usage/Billing (§1.4) | S | commercial |
| 5 | Events/ENS + first SSE (§1.5) | M | unlocks streaming (§3.2) |
| 6 | Memory (§1.6), graph gaps (§1.7) | M | lower value |
| 7 | Phase 3 hygiene (§2) | S–M each | do continuously |
| 8 | Plugins/MCP UI (§1.8) | M | defer |

Effort key: S ≈ 1–2 days, M ≈ 3–5 days, L ≈ 1–2 weeks.

---

## 5. Definition of done for each Phase 2 screen

1. Backend endpoints verified in the router; any mock-org handler fixed (§3).
2. BFF route(s) added using `lib/server/backend.ts` helpers; **contract test passes** (`cd apps/api && go test ./internal/apidocs/`).
3. Page renders loading/empty/error states; no hardcoded data; org comes from the session.
4. Nav entry added (role-gated where the backend requires a permission).
5. `tsc --noEmit` clean; `next build` succeeds.
6. A Playwright smoke in `apps/web/e2e/` covers the happy path (network-mocked, following `auth-smoke.spec.ts`).
7. Committed with a descriptive message; contract + e2e jobs green in CI.

---

*Generated as the hand-off reference for Phase 2/3. Phases 0 and 1 are complete on branch `fix/audit-remediation-2026-07-07`. Cross-reference `audit_report_fullstack_07_07_2026.md` for the originating findings.*
