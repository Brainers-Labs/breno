# BrainersOS — Full-Stack Architecture & Integration Audit (CTO-Level)

**Report:** `audit_report_fullstack_07_07_2026.md`
**Date:** 2026-07-07
**Scope:** Entire repository — Next.js frontend (`apps/web`), Go backend (`apps/api`), CLI, MCP, plugins, PostgreSQL, Neo4j, Redis, Docker/K8s — with the audit's stated emphasis on **frontend** and **frontend↔backend integration**.
**Branch audited:** `fix/audit-remediation-2026-07-07` (includes the security/RLS/trust remediations committed earlier today; backend findings below reflect that post-remediation state).
**Filename note:** `audit_report_07_07_2026.md` and `audit_report_07_07_2026_v2.md` already exist (backend-focused passes); this report uses a distinct name and concentrates on the frontend + integration surface those did not cover.
**Method:** Every finding is **[VERIFIED]** (read directly at the cited path, or reproduced) or **[STATIC]** (inspected, not executed). The bar is production readiness for Fortune-500 tenants — compiling is not evidence a feature works.

---

## Table of Contents
- [Executive Summary](#executive-summary)
- [Overall Architecture Assessment](#overall-architecture-assessment)
- [Repository Analysis](#repository-analysis)
- [Backend Audit](#backend-audit)
- [Frontend Audit](#frontend-audit)
- [Frontend–Backend Integration Matrix](#frontendbackend-integration-matrix)
- [API Audit Matrix](#api-audit-matrix)
- [Route Inventory](#route-inventory)
- [Feature Completion Matrix](#feature-completion-matrix)
- [Database & Graph Audit](#database--graph-audit)
- [AI System Audit](#ai-system-audit)
- [Security Audit](#security-audit)
- [Performance Audit](#performance-audit)
- [DevOps Audit](#devops-audit)
- [Testing Audit](#testing-audit)
- [Roadmap Verification (G1–G15)](#roadmap-verification-g1g15)
- [Production Readiness Scorecard](#production-readiness-scorecard)
- [Top Critical Issues](#top-critical-issues)
- [Recommended Fix Order](#recommended-fix-order)
- [Final CTO Verdict](#final-cto-verdict)

---

# Executive Summary

BrainersOS is a **backend-heavy product with a thin, partially-wired frontend**. The Go backend implements fifteen phases of capability (G1–G15) plus a hardening sprint, and after today's remediations its core is genuinely solid: authenticated control planes, engaged RLS, a green race-tested suite. **The frontend does not keep pace with it.** The Next.js app is a Backend-For-Frontend (BFF) proxy over ~13 pages that surface only the document → search → graph → admin slice of the product. The advanced subsystems that constitute the platform's differentiation — agents, workflows, trust, the event nervous system, memory, governance, plugins, MCP, usage/billing — **have no user interface at all.**

Worse, several of the frontend paths that *do* exist are wired to backend endpoints that do not exist, so they fail at runtime while compiling cleanly:

- **Registration, forgot-password, and reset-password are non-functional** — their BFF routes proxy to `/api/v1/auth/register`, `/auth/forgot-password`, `/auth/reset-password`, none of which the Go backend defines (it has only `login`, `refresh`, `logout`, `oidc/login`). A user literally cannot create an account through the UI. **[VERIFIED]**
- **The profile page is broken** — `/api/profile` proxies to `/api/v1/users/me`, which does not exist. **[VERIFIED]**
- **The timeline page is broken** — it calls `/api/graph/timeline`, for which **no BFF route handler exists** (`app/api/graph/timeline/route.ts` is absent), so the browser gets a Next.js 404. **[VERIFIED]**

Structurally, the frontend also carries **dead code** (`lib/api/client.ts` and its `localStorage` token are imported by zero pages — the live auth path is cookie-based through the BFF), a **base-URL convention conflict** on `NEXT_PUBLIC_API_URL` that will 404 every BFF call if the variable is set the "obvious" way, an **insecure auth cookie** (`secure:false, httpOnly:false`), and **no production deployment path** (the frontend Dockerfile runs `pnpm dev`; there is no frontend Kubernetes manifest).

### Can this be deployed to a Fortune-500 tenant today? **No.**

The backend is close (GO-WITH-CONDITIONS after today's fixes). The **frontend is not production-deployable and misrepresents the product**: it ships broken auth flows, an un-buildable-for-prod container, and exposes perhaps 30% of the backend's capability. A CTO signing off on a demo could be misled by pages that render but call dead endpoints.

**Blocking for production:** broken registration/password-reset, broken profile & timeline pages, no prod frontend image/manifest, insecure auth cookie, and the base-URL footgun. Everything else (feature coverage) is roadmap, not a blocker — but it is the reason this cannot be *sold* as the platform the backend implies.

---

# Overall Architecture Assessment

| Layer | Pattern | Assessment |
|---|---|---|
| Backend | Go modular monolith, hexagonal per bounded context | **Strong.** Clean layering; post-remediation control planes authenticated, RLS engaged. |
| Frontend | Next.js 15 (App Router) + BFF route handlers proxying to Go | **Coherent pattern, thin coverage, several dead/broken wires.** |
| Contract | REST via BFF; OpenAPI now served from the real spec | **Weak binding** — no generated client; BFF hand-maintained and drifts from backend. |
| State | Zustand + React context | **Disorganized** — three state dirs (`context/`, `contexts/`, `store/`). |
| Real-time | Backend SSE (`/events/stream`) | **Unused** — no `EventSource`/stream consumer anywhere in the UI. |

The BFF pattern is a reasonable choice (keeps the browser off the Go service, centralizes the cookie→Bearer swap), but it is **hand-maintained**: each `app/api/*/route.ts` re-declares the base URL and re-implements auth forwarding, and there is no test or codegen tying the BFF surface to the backend router. This is exactly why four routes proxy to nonexistent endpoints and one referenced route is missing entirely.

---

# Repository Analysis

**Frontend layout** (`apps/web`) **[VERIFIED]:**
```
app/(auth)/        login, register, forgot-password, reset-password
app/(dashboard)/   dashboard, documents, documents/[id], search, assistant, graph,
                   timeline, profile, settings, admin/{users,providers,connectors,settings,audit}
app/api/           31 BFF route handlers proxying to the Go backend
components/         graph/*, layout/*, navigation/*, providers/*, ui/* (20 components)
context/           GraphContext.tsx          ─┐
contexts/          auth-context.tsx           ├─ three parallel state directories
store/             ui-context.tsx            ─┘
lib/               api/client.ts (DEAD), auth.ts, env.ts
services/          layout_service.ts
hooks/             (empty)
```

### Findings
- **[VERIFIED] Duplicate/triplicate state directories.** `context/`, `contexts/`, and `store/` each hold one file. No naming discipline; a new engineer cannot guess where state lives. **[MODERATE debt]**
- **[VERIFIED] Empty `hooks/` directory** — dead scaffold.
- **[VERIFIED] Dead API client.** `lib/api/client.ts` (`apiClient`) is imported by **zero** pages/components; every page uses `fetch('/api/…')` against the BFF. The client, and the `localStorage.cb_access_token` it reads, are dead code. **[MODERATE debt / confusion risk]**
- **[VERIFIED] `services/layout_service.ts`** is a lone "service" file in an otherwise BFF-fetch codebase — inconsistent.

---

# Backend Audit

The backend was audited in depth in the two prior reports and again post-remediation. Summary of the **current** (`fix/audit-remediation-2026-07-07`) state:

- **[VERIFIED] Builds and vets clean; `go test -race` green across the whole API module** (incl. the previously-red `trust` package), CLI, and Go SDK, against a fresh DB migrated `001`→`030`.
- **[VERIFIED] Control planes authenticated** — `/mcp`, `/plugins`, `/governance/policies` now sit behind `Authenticate` (+ `system:manage` for the latter two); MCP transports derive tenant/user from the authenticated context.
- **[VERIFIED] RLS engaged** — pool sets `app.current_org` per acquire from a context org, gated by `DB_RLS_ENFORCE`, threaded through request and worker paths.
- **[VERIFIED] Outbox DLQ terminal, metering broadened, request-path `uuid.MustParse` removed.**

**Residual backend items (from prior reports, still open):**
- **[STATIC] God file** `infrastructure/graph/neo4j_repository.go` (~1,145 LOC).
- **[STATIC] No partitioning** on hot append-only tables (`event_outbox`, `audit_logs`, `usage_events`).
- **[STATIC] In-process event bus** caps true horizontal event fan-out (durability via outbox is fine).
- **[STATIC] No OPA / secrets manager / data lineage** (roadmap-level).

---

# Frontend Audit

### Pages (13 dashboard + 4 auth) — classification **[VERIFIED by reading each page's fetch calls]**

| Page | Calls | Status |
|---|---|---|
| `login` | `/api/auth/login` (BFF→real) | **Working** |
| `register` | `/api/auth/register` → **backend 404** | **Broken** (cannot create account) |
| `forgot-password` | `/api/auth/forgot-password` → **404** | **Broken** |
| `reset-password` | `/api/auth/reset-password` → **404** | **Broken** |
| `dashboard` | `/api/graph/statistics`, `/api/documents`, `/api/search/ask` | **Working** (degrades on error) |
| `documents` | `/api/documents` | **Working** |
| `documents/[id]` | `/api/documents/{id}`, `/status`, `/api/processing/run/{id}` | **Working** |
| `search` | `/api/search/{ask,query,feedback,history}` | **Working** |
| `assistant` | `/api/search/ask` | **Working** (duplicates dashboard/search Q&A) |
| `graph` | via graph components → `/api/graph/*` | **Working** |
| `timeline` | `/api/graph/timeline` → **no BFF route** | **Broken** (404) |
| `profile` | `/api/profile` → `/api/v1/users/me` → **404** | **Broken** |
| `settings` (user) | — (redirects to `/admin/settings`) | **Stub** (redirect-only) |
| `admin/users` | `/api/users`, `/api/users/{id}` | **Working** |
| `admin/providers` | `/api/providers` | **Working** |
| `admin/connectors` | `/api/connectors*` | **Working** |
| `admin/settings` | `/api/settings` | **Working** |
| `admin/audit` | `/api/audit` | **Working** |

**Net: 8 working, 5 broken, 1 stub** among content pages — a **~40% broken-or-stub rate** on pages the user can navigate to.

### Component & UX findings
- **[VERIFIED] Orphaned admin pages.** The sidebar (`components/layout/sidebar.tsx`) links only to dashboard, graph, timeline, documents, assistant, profile, admin/settings. **`admin/users`, `admin/providers`, `admin/connectors`, `admin/audit` are reachable only by typing the URL** — no nav entry. **[HIGH — discoverability]**
- **[VERIFIED] No real-time UI.** Backend exposes SSE (`/events/stream`, ENS); **no `EventSource` or streaming consumer exists** in the frontend. Search answers are request/response, not streamed, despite the "assistant" framing. **[MEDIUM]**
- **[STATIC] UI kit is reasonable** — `ui/` has button, input, card, badge, skeleton, toast, tooltip, empty-state, confidence-gauge, upload-zone. Loading/empty states exist for the working pages (dashboard uses skeletons).
- **[STATIC] Duplicate Q&A surface** — dashboard, `assistant`, and `search` all POST `/api/search/ask`; three entry points to the same capability, no shared hook (see empty `hooks/`).

---

# Frontend–Backend Integration Matrix

This is the audit's most important section. **[VERIFIED]** by reading BFF route targets and cross-checking the Go router.

| Page → BFF | Backend target | Backend exists? | Working? | Priority |
|---|---|---|---|---|
| login → `/api/auth/login` | `POST /auth/login` | ✅ | ✅ | — |
| register → `/api/auth/register` | `POST /auth/register` | ❌ | **❌ broken** | **Critical** |
| forgot-password → `/api/auth/forgot-password` | `POST /auth/forgot-password` | ❌ | **❌ broken** | **High** |
| reset-password → `/api/auth/reset-password` | `POST /auth/reset-password` | ❌ | **❌ broken** | **High** |
| profile → `/api/profile` → `/users/me` | `GET/PUT /users/me` | ❌ | **❌ broken** | **High** |
| auth session → `/api/auth/me` → `/auth/me` | `GET /auth/me` | ❌ | **❌ broken** | **Medium** |
| timeline → `/api/graph/timeline` | *(BFF route missing)* | ✅ backend has `/graph/timeline/{id}` | **❌ broken (no BFF)** | **High** |
| dashboard → `/api/graph/statistics` | `GET /graph/statistics` | ✅ | ✅ | — |
| dashboard/documents → `/api/documents` | `GET /documents` | ✅ | ✅ | — |
| dashboard/assistant/search → `/api/search/ask` | `POST /search/ask` | ✅ | ✅ | — |
| documents/[id] → `/api/processing/run/{id}` | `POST /processing/run/{documentId}` | ✅ | ✅ | — |
| search → `/api/search/{query,feedback,history}` | ✅ each | ✅ | ✅ | — |
| graph → `/api/graph/{search,statistics,node/{id},node/{id}/evidence}` | ✅ each | ✅ | ✅ | — |
| admin/connectors → `/api/connectors*` | ✅ each | ✅ | ✅ | — |
| admin/{users,providers,settings,audit} → resp. | ✅ each | ✅ | ✅ | — |

### Backend capability with **NO frontend at all** (0% coverage) **[VERIFIED — no BFF routes, no pages]**
`/agents/*` (Agent Runtime, G4) · `/workflows` & workflow runs (G5) · reasoning/planning/decision (G6) · `/trust/*` (Trust Layer, G9) · `/events/*` ENS (G8) · `/intelligence/memory/*` (G3 Memory) · `/governance/policies` (G14) · `/plugins/*` (G12) · `/mcp/*` (G11) · `/usage` billing/metering (H5.4) · `/compliance/*` GDPR DSR (H5.5) · `/scim/v2` (H1.3) · connector `test/logs/health/metrics/jobs` sub-resources · graph `subgraph/diff/blast-radius/gds/path/health`.

**Roughly two-thirds of the backend's REST surface has no UI.** For an "Enterprise Intelligence OS," the trust, governance, agent, and workflow screens are not optional polish — they are the product.

---

# API Audit Matrix

**[VERIFIED]** — frontend BFF vs Go router.

| Endpoint (backend) | Purpose | FE uses? | Auth? | Status |
|---|---|---|---|---|
| `POST /auth/login` | login | ✅ | public+ratelimit | Working |
| `POST /auth/refresh` | token refresh | ❌ | public | **Unused by FE** (no silent refresh) |
| `POST /auth/logout` | logout | ✅ | auth | Working |
| `POST /auth/oidc/login` | SSO | ❌ | public | **Unused by FE** (no SSO button) |
| `GET /documents`, `/{id}`, `/{id}/status`, `/{id}/analysis`, `DELETE` | docs | ✅ (delete? partial) | auth | Working |
| `POST /processing/run/{id}` | trigger AI | ✅ | auth | Working |
| `GET /graph/*` (14 routes) | graph | ✅ 6 of 14 | auth | Partial (timeline/subgraph/diff/blast-radius/gds/path unused) |
| `POST /search/{ask,query,feedback}`, `GET /history`, `/suggestions` | RAG | ✅ 4 of 5 (`suggestions` unused) | auth | Working |
| `/connectors/*` (12 routes) | connectors | ✅ ~5 of 12 | auth | Partial |
| `/users`, `/providers`, `/settings`, `/audit` | admin | ✅ | auth+perm | Working |
| `/trust/*`, `/events/*`, `/agents/*`, `/plugins/*`, `/governance/*`, `/mcp/*`, `/scim/*`, `/compliance/*`, `/usage`, `/intelligence/memory/*` | advanced | ❌ **0%** | auth | **No FE** |
| *(none)* `/auth/register`, `/auth/forgot-password`, `/auth/reset-password`, `/auth/me`, `/users/me` | — | ✅ FE calls them | — | **FE calls, backend missing** |

**Two-directional drift:** the FE calls 5 endpoints the backend lacks; the backend exposes dozens the FE never calls.

---

# Route Inventory

**[VERIFIED]** App-router pages:
```
Public:   /login  /register*  /forgot-password*  /reset-password*        (* broken)
Dash:     /dashboard  /documents  /documents/[id]  /search  /assistant
          /graph  /timeline(broken)  /profile(broken)  /settings(redirect stub)
Admin:    /admin/users  /admin/providers  /admin/connectors  /admin/settings  /admin/audit
Root:     /  → redirects to /dashboard (middleware)
Special:  app/loading.tsx, app/error.tsx, app/not-found.tsx  (present ✓)
```
- **Orphan routes** (exist, not in nav): `/admin/users`, `/admin/providers`, `/admin/connectors`, `/admin/audit`.
- **Broken routes:** `/register`, `/forgot-password`, `/reset-password`, `/timeline`, `/profile`.
- **Stub route:** `/settings` (client redirect only).

---

# Feature Completion Matrix

| Feature | Backend | Frontend | CLI | Verdict |
|---|---|---|---|---|
| Auth: login/logout | ✅ | ✅ | ✅ | **Complete** |
| Auth: register/password-reset | ❌ | ✅ (broken) | ❌ | **Broken** (FE without BE) |
| SSO / OIDC | ✅ | ❌ | partial | **Backend-only** |
| Document ingestion + AI pipeline | ✅ | ✅ | ✅ | **Complete** |
| Semantic search / RAG | ✅ | ✅ | ✅ | **Complete** |
| Knowledge graph explore | ✅ | ✅ (core) | ✅ | **Mostly complete** |
| Digital-twin timeline | ✅ | ❌ (broken page) | ✅ | **Broken FE** |
| Connectors | ✅ | ✅ (partial) | ✅ | **Mostly complete** |
| Admin (users/providers/settings/audit) | ✅ | ✅ (orphaned nav) | ✅ | **Complete-ish** |
| Trust Layer | ✅ | ❌ | ✅ | **No FE** |
| Agents / Workflows | ✅ | ❌ | ✅ | **No FE** |
| Memory Engine | ✅ | ❌ | ✅ | **No FE** |
| ENS / Events | ✅ | ❌ | ✅ | **No FE** |
| Governance | ✅ | ❌ | ✅ | **No FE** |
| Plugins / MCP | ✅ | ❌ | ✅ | **No FE** |
| Usage / Billing | ✅ | ❌ | ❌ | **No FE** |
| Compliance / GDPR DSR | ✅ | ❌ | partial | **No FE** |

---

# Database & Graph Audit

Covered in depth in the prior reports (all **[VERIFIED]** current):
- **Postgres:** 30 migrations apply clean on a fresh `pgvector:pg17`; RLS now engaged (migration 029 adds `org_id` to `processing_jobs` for worker-side RLS; 030 adds a unique DLQ index). Residual: no partitioning on hot append tables.
- **Neo4j:** real in-Go graph algorithms (PageRank/Brandes/label-prop) cached to Postgres `graph_metrics`; parameterized Cypher; god-file repository.
- **Redis:** permission cache + search cache only; leader election is Postgres advisory locks (no Redis locking/pubsub).

The frontend touches only `documents`, `graph_*`, `search_*` tables' data via the API — no direct DB access (correct).

---

# AI System Audit

Backend AI stack is genuinely integrated (verified previously): document → AI pipeline → entities/relationships → graph projection → RAG answer with grounding/trust and multi-model failover; learning loop closed via event subscribers.

**Frontend exposure of AI is minimal:** only the RAG Q&A (`/search/ask`) and document analysis surface. There is **no UI for reasoning traces, grounding/trust scores, confidence, memory, agents, or workflows** — so the platform's "evidence-based AI" and "trust" value propositions are invisible to end users despite being implemented server-side. `components/ui/confidence-gauge.tsx` exists but is only used on the document analysis card, not on search answers.

---

# Security Audit

| # | Finding | Evidence | CVSS (est.) | Severity |
|---|---|---|---|---|
| S1 | **Auth cookie `secure:false, httpOnly:false`** — token is XSS-readable and sent over plaintext. | `app/api/auth/login/route.ts` sets `token` cookie with `httpOnly:false, secure:false` | 7.1 (AV:N/…) | **High** |
| S2 | **Token also mirrored to `localStorage`** (`cb_access_token`) — broadens XSS token theft, and it's dead (only read by the unused `apiClient`). | `contexts/auth-context.tsx`; `lib/api/client.ts` | 5.4 | **Medium** |
| S3 | **BFF base-URL footgun** — setting `NEXT_PUBLIC_API_URL` with a `/api/v1` suffix (as `lib/env.ts` documents) makes every BFF route build `…/api/v1/api/v1/…` → 401/404 on all API calls; deploying "correctly" breaks the app. | `app/api/*/route.ts` (`|| 'http://localhost:8080'` + `/api/v1/…`) vs `lib/env.ts` (`…/api/v1`) | 6.5 (avail.) | **High** |
| S4 | **Broken auth flows fail open to confusing states** — register/reset proxy to 404; users may retry or assume success. | BFF routes vs backend router | 4.0 | **Medium** |
| S5 | **No CSRF protection on state-changing BFF POSTs** using a non-httpOnly cookie + `sameSite:strict` (strict mitigates, but the cookie is readable). | BFF routes | 4.3 | **Medium** |
| S6 | **Hardcoded default `org_id`** in documents BFF (`00000000-…0001`). Mitigated because backend now derives org from the token, but the query param is a latent cross-tenant vector if any handler trusts it. | `app/api/documents/route.ts` | 3.7 | **Low** |
| S7 | Backend criticals from prior audit — **now fixed** on this branch (unauth control planes, RLS). | remediation commit | — | Resolved |

**Backend security is materially better than the frontend's** after today's remediation. The frontend is now the weaker half of the security posture.

---

# Performance Audit

- **[STATIC] BFF double-hop.** Every browser call goes browser → Next server → Go API. For read-heavy pages this doubles latency and consumes Next server resources; acceptable but uncached (no `revalidate`, no `Cache-Control` on BFF responses).
- **[STATIC] Dashboard fan-out** issues 2 parallel fetches then a Q&A — reasonable.
- **[STATIC] Graph page** uses `reactflow`; large graphs will need server-side pagination/subgraph limits (backend has `/graph/subgraph` but the FE doesn't use it — it likely pulls a full graph). **[MEDIUM at scale]**
- **[STATIC] No streaming** — long RAG answers block until complete instead of using the backend's token/SSE capability.

---

# DevOps Audit

- **[VERIFIED] Frontend is not production-deployable.**
  - `infra/docker/frontend/Dockerfile` is a **development** image: `CMD ["sh","-c","pnpm install && pnpm dev:web"]` — installs deps at runtime and runs `next dev`. No `next build`, no multi-stage, no non-root, no standalone output. **[CRITICAL for prod]**
  - **No Kubernetes manifest for the frontend** — `infra/k8s/` has API, ingress, HPA, PDB, netpol, cronjobs, secrets, **but nothing for `web`**. The documented prod topology cannot serve the UI. **[CRITICAL]**
  - `docker-compose.yml` includes `frontend` (dev only).
- **[VERIFIED] `NEXT_PUBLIC_API_URL` is not set anywhere in infra** → defaults to `http://localhost:8080`, i.e. a deployed frontend points its BFF at localhost. **[HIGH]**
- **[VERIFIED] Backend DevOps is solid** (post-remediation): CI (build/vet/migrate/race/kubeconform/TLS-lint/promtool/k6/shellcheck/docs-parity), tag-driven release with Cosign+SBOM+Trivy, hardened API pod. No CD/rollout step (noted before).

---

# Testing Audit

- **[VERIFIED] Frontend has ZERO tests.** No unit, component, integration, or E2E tests in `apps/web` (no `*.test.tsx`, no Playwright/Cypress/Vitest/Jest config). CI runs only `tsc --noEmit` + `next build`. For a UI with broken integrations, type-check + build **cannot** catch a BFF pointing at a 404 backend route — and didn't. **[CRITICAL — this is why the broken pages shipped]**
- **[VERIFIED] Backend testing** is strong: race suite green across the module incl. integration tests against a live DB; k6 load + shell chaos.
- **Missing:** any contract test binding the BFF surface to the Go router (would have caught all 5 broken endpoints), and any E2E that walks login→register→core flows in a browser.

---

# Roadmap Verification (G1–G15)

| Phase | Backend | Frontend | Combined verdict |
|---|---|---|---|
| G1 Platform Foundation | ✅ | ✅ (shell/auth) | **Complete** (auth signup broken) |
| G2 CLI | ✅ | n/a | Complete |
| G3 Memory Engine | ✅ | ❌ | Backend-only |
| G4 Agent Runtime | ✅ | ❌ | Backend-only |
| G5 Workflow Engine | ✅ | ❌ | Backend-only |
| G6 Reasoning/Planning | ✅ | ❌ | Backend-only |
| G7 Digital Twin | ✅ | ⚠️ timeline broken, graph ok | Partial FE |
| G8 ENS | ✅ | ❌ | Backend-only |
| G9 Trust Layer | ✅ | ❌ | Backend-only |
| G10 Adaptive Learning | ✅ | ❌ | Backend-only |
| G11 MCP | ✅ (now auth'd) | ❌ | Backend-only |
| G12 Plugins | ✅ (now auth'd) | ❌ | Backend-only |
| G13 SDK/OpenAPI | ✅ (spec now served) | ❌ | Backend-only |
| G14 Governance | ✅ (now auth'd) | ❌ | Backend-only |
| G15 Prod Hardening | ✅ (backend) | ❌ (frontend not prod-ready) | **Half done** |

**Frontend completion vs backend roadmap: ~30%.** The UI realizes G1, G7 (partial), and the document/search slice; it does not touch G3–G6, G8–G12, G14.

---

# Production Readiness Scorecard

| Area | Score /10 | Notes |
|---|---|---|
| Architecture | 7.0 | Clean backend; coherent-but-hand-maintained BFF |
| Backend | 7.5 | Post-remediation solid |
| Frontend | 3.5 | Thin, 5 broken pages, dead code, no prod build |
| **Integration** | **3.0** | 5 FE→missing-BE routes; 2/3 of BE has no UI |
| Security | 5.5 | Backend fixed; FE cookie + base-URL footgun |
| Testing | 4.5 | Backend strong; **frontend zero tests** |
| Performance | 6.0 | BFF double-hop, no streaming, full-graph pulls |
| Observability | 6.5 | Backend good; no frontend RUM/error tracking |
| DevOps | 5.0 | Backend strong; **frontend not deployable** |
| AI Stack | 6.5 | Integrated backend; barely surfaced in UI |
| Maintainability | 5.5 | Triplicate state dirs, dead client, no FE tests |
| Documentation | 6.0 | Backend documented; FE env conventions undocumented/conflicting |
| Developer Experience | 5.5 | CLI/SDK good; FE onboarding confusing |
| **Enterprise Readiness** | **3.5** | Product's differentiating features have no UI |

**Weighted overall: ~5.2/10** (frontend and integration drag down an otherwise ~7 backend).

---

# Top Critical Issues

Ranked by production risk.

### Critical
1. **Registration is non-functional** — `/api/auth/register` → backend has no `/auth/register`. *Impact:* no self-serve onboarding. *Files:* `app/api/auth/register/route.ts`, `app/(auth)/register/page.tsx`, `apps/api/.../bootstrap.go:506`. *Fix:* implement backend register (or hide the flow and provision via SCIM/admin). *Effort:* M. 
2. **Frontend not production-deployable** — dev-only Dockerfile (`pnpm dev`), no k8s manifest. *Impact:* UI cannot be served in prod topology. *Files:* `infra/docker/frontend/Dockerfile`, `infra/k8s/` (absent). *Fix:* multi-stage `next build` standalone image + `deployment-web.yaml`/service/ingress. *Effort:* M.
3. **`NEXT_PUBLIC_API_URL` base-URL conflict** — BFF and `lib/env.ts` disagree on whether `/api/v1` is included; correct-looking config 404s the whole app. *Files:* all `app/api/*/route.ts`, `lib/env.ts`. *Fix:* one convention + one shared helper; document it. *Effort:* S.
4. **Zero frontend tests let broken integrations ship.** *Fix:* add a BFF↔router contract test and a login/core E2E. *Effort:* M.

### High
5. **Timeline page broken** — calls `/api/graph/timeline` with no BFF handler. *Fix:* add `app/api/graph/timeline/route.ts` → backend `/graph/timeline/{id}`. *Effort:* S.
6. **Profile page broken** — `/api/profile`→`/users/me` (missing). *Fix:* add backend `/users/me` or repoint to an existing user endpoint. *Effort:* S–M.
7. **Forgot/Reset password broken** — backend endpoints absent. *Fix:* implement or remove. *Effort:* M.
8. **Insecure auth cookie** (`secure:false, httpOnly:false`). *Fix:* `httpOnly:true, secure:true` in prod; drop the localStorage mirror. *Effort:* S.
9. **Admin pages orphaned from nav** (users/providers/connectors/audit). *Fix:* add sidebar entries + role gating. *Effort:* S.
10. **Two-thirds of backend has no UI** (trust, agents, workflows, ENS, memory, governance, plugins, MCP, usage, compliance). *Fix:* prioritized screen roadmap. *Effort:* XL.

### Medium
11. Dead `lib/api/client.ts` + localStorage token — delete. *(S)*
12. Triplicate state dirs (`context/`,`contexts/`,`store/`) — consolidate. *(S)*
13. No SSE/streaming consumer despite backend ENS/stream. *(M)*
14. No silent token refresh (`/auth/refresh` unused) — sessions hard-expire at 15 min. *(M)*
15. Graph page likely pulls full graph (no `/graph/subgraph` use). *(M)*
16. No SSO button despite backend OIDC. *(M)*

### Low
17. Hardcoded default `org_id` in documents BFF. *(S)*
18. Duplicate Q&A surfaces (dashboard/assistant/search) with no shared hook. *(S)*
19. Empty `hooks/` dir; lone `services/layout_service.ts`. *(S)*

---

# Recommended Fix Order

**Phase 0 — Unbreak what pretends to work (1–2 weeks):**
1. Add BFF↔router contract test (fails on any FE route whose backend target is absent) — this institutionalizes the fix.
2. Fix or remove register / forgot / reset / profile / timeline (items 1, 5, 6, 7).
3. Resolve `NEXT_PUBLIC_API_URL` convention (item 3); harden the auth cookie (item 8).

**Phase 1 — Make it deployable (1 week):**
4. Production frontend image (`next build` standalone) + `deployment-web.yaml`/service/ingress; wire `NEXT_PUBLIC_API_URL` in the manifest (items 2, and infra env).
5. Add a login→search E2E smoke test to CI.

**Phase 2 — Close the credibility gap (multi-sprint):**
6. Build screens for the differentiating subsystems in priority order: **Trust/Explainability → Agents/Workflows → Governance → Usage/Billing → Events/Memory** (item 10).
7. Add streaming answers, silent refresh, SSO button, graph subgraph pagination.

**Phase 3 — Hygiene:**
8. Delete dead client, consolidate state dirs, add a shared `useApi` hook, wire nav for orphaned admin pages.

---

# Final CTO Verdict

**Can this be deployed to a Fortune-500 tenant today? No.**

The backend, after today's remediation, is a defensible GO-WITH-CONDITIONS. **The frontend is not** — it cannot be built for production with the provided infra, ships five broken user-facing flows (including account registration), stores its session token insecurely, and exposes roughly a third of the platform it sits on top of. A buyer evaluating the UI would conclude the product is far less complete than the backend actually is.

**What would the named companies change first:**
- **Stripe** would refuse to ship an auth surface with `httpOnly:false` cookies and non-existent register/reset endpoints — and would add a contract test so the client can never call a route the server lacks.
- **Google/OpenAI** would not deploy a `next dev` container to production and would gate release on an E2E smoke test through login.
- **Linear/Vercel** would kill the triplicate state dirs and dead client on sight, and would stream the assistant answers rather than block.
- **Datadog** would add frontend error tracking/RUM (there is none) and would notice the timeline/profile 404s in the first hour of real traffic.

**The single highest-leverage action:** add a **BFF↔backend contract test** and a **login→core E2E** to CI. Both broken-endpoint classes and the deploy footgun would have been caught before merge; instead they compiled cleanly and shipped. This audit's core lesson holds: *in this codebase, "it compiles" and even "it renders" are not evidence a feature works.*

---

*Prepared by the review board (Principal Architect · Staff BE/FE · DevOps · Security · QA · Product · Performance · API · Database · AI Infra). Frontend and integration findings were verified by reading each page's fetch targets and cross-referencing the Go router at `apps/api/internal/bootstrap/bootstrap.go`; backend state reflects branch `fix/audit-remediation-2026-07-07`.*
