# Breno — Codebase Assessment

**Date:** 2026-11-13 · **Scope:** whole repository, read-only · **Author:** assessment session

> **Verdict in one paragraph.** Breno is a large, genuinely engineered modular
> monolith: one read-authorization rule enforced across most retrieval surfaces,
> database-level tenant isolation with catalog-driven tests, real job queues,
> honest credential degradation and unusually good operational documentation.
> It is not, today, in a shippable state. The migrations create a super-admin
> with a published password; two recent tables break the cascade/deletion
> invariant; **the graph explorer and the org-wide search-history endpoint
> bypass the read rule**, and **five trust tables have no tenant column at all**,
> so their rows cannot be isolated or purged. The generated-copy drift that CI
> checks is failing, several core/public documents are weeks stale, and the
> frontend is the least disciplined layer. The gap is not architectural talent;
> it is the absence of a stabilization pass since the last feature sprint.

---

## 0. Method and limits (read this first)

This assessment was made by reading the repository and running the checks that
were possible on the host. **No source file was modified; this report itself
was added.** The host is Windows with Node 26 and npm 11 available, but **no Go
toolchain and no installed web dependencies**, so the canonical gates could not
be executed:

| Gate | Status |
|---|---|
| `go build ./...`, `go vet ./...`, `gofmt -l .` | **not run** (no `go` on PATH) |
| `go test ./...` / `-race`, fresh Postgres | **not run** (no Go, no Postgres) |
| `npx tsc --noEmit`, `npm run build` | **not run** (`apps/web/node_modules` absent) |
| Playwright (mocked or live) | **not run** |
| `bash scripts/docs-lint.sh`, `shellcheck` | **not run** (WSL access denied) |

What *was* run: the generated-copy drift checks, the colour ratchet, the token
sync check, OpenAPI hashes, and a large number of targeted greps/line reads.
Anything below marked "must fail" is a **static proof from the code**, not an
observed test run. Treat it as high-confidence, not as executed evidence.

---

## 1. What the repository is

Breno is an **Intelligence Layer / Organizational Memory Layer** — the MVP
promise is *Knowledge Preservation & Portability* ("Your knowledge stays with
you"). The repository is the whole product: API, web app, marketing site,
admin console, native apps, CLI, browser extension, two SDKs, infrastructure
and the plan of record.

### Size and shape (measured)

| Metric | Value |
|---|---|
| Tracked files (excluding `.git`, `node_modules`, build output) | ~3,200 |
| Go files | 1,023 (166,065 lines; 53,276 of them tests) |
| Go package directories | 160 (111 with tests) |
| Go test files / test functions | 391 / 1,697 |
| Web TypeScript files | 516 (43,491 lines) |
| Web pages / BFF route handlers | 62 / 275 |
| Postgres migrations | 109 files, numbered 001–110 (042 reserved, absent) |
| `CREATE TABLE` statements | 163 (~157 live tables after drops) |
| OpenAPI paths | 319 |
| Docs pages on the marketing site | 57 (mirrored into Ask Breno's embedded knowledge) |
| CI jobs (`.github/workflows/ci.yml`) | 12, plus nightly, prod, Vercel and SDK-publish workflows |
| Git state | clean `main`, 35 commits after the last HANDOFF update, latest `9b2b774` (2026-11-04) |

### Monorepo reality check

- **Real and mature:** `apps/api`, `apps/web`, `apps/landing`, `apps/admin`,
  `apps/cli`, `apps/extension`, `apps/ios`, `apps/android`, `packages/sdk-go`,
  `packages/sdk-ts`, `migrations/`, `infra/`.
- **Real but tiny:** `packages/ask-breno` (2 files, copied by script into three apps),
  `packages/design-tokens` (one CSS file, copied into three apps).
- **Empty shells:** `packages/config`, `packages/db`, `packages/types`,
  `packages/shared`, `packages/ui`, `packages/validators` contain only
  `.gitkeep`/`go.mod`. `go.work` includes three of them; the web app and admin
  console do not share UI primitives (admin has its own copies). The README's
  "packages/db, types, config, shared, ui, validators" reads as a shared layer
  that does not exist yet.
- **Deliberately untouched:** `apps/mobile` (owner's superseded Expo WIP).

---

## 2. Architecture, end to end

### Request path

```
browser / SDK / MCP client
  → Next.js App Router (apps/web)             httpOnly `token` cookie, middleware gates pages
  → app/api/**/route.ts (BFF)                 usually fetch(backendUrl(...), authHeaders(req))
  → Go API (apps/api, chi)                    Bearer JWT or `sirmx_mcp_*` personal token
  → interfaces/http → application → domain ← infrastructure
  → Postgres (pgvector) / Neo4j / Redis / S3
```

- **API layering:** `internal/interfaces/http` (83 handler files, 528 KB),
  `internal/application/*` (use cases), `internal/domain/*` (entities,
  repository ports), `internal/infrastructure/*` (pgx, Neo4j, Redis, S3,
  extractors, providers). 55 top-level internal packages.
- **Composition root:** `internal/bootstrap/bootstrap.go` is 2,436 lines and
  wires everything (datastores, ~50 services, background daemons, 232 route
  registrations, server, graceful shutdown). `internal/bootstrap/container.go`
  handles datastores, migrations and the repository registry.
- **Web:** 43 dashboard pages, all client components, all importing
  `DashboardLayout` individually (there is no `(dashboard)/layout.tsx`).
  275 BFF route handlers; ≈215 call the Go API by hand with `fetch`, 67 have
  no `try/catch`; 48 use the `proxy` helper and 11 the catch-all `relay`.
- **Auth:** JWT access token (15 min) + rotating refresh token (14 days,
  scoped to `/api/auth`), both in httpOnly cookies. The Go middleware
  re-resolves membership, session revocation, MFA requirement, suspension and
  deletion state on **every** request (`internal/middleware/auth.go`), which is
  the right shape: role changes take effect immediately.
- **Background work:** leader election (`cluster.Leader`) plus Postgres job
  queues claimed with `FOR UPDATE SKIP LOCKED` and leases. The AI ingestion
  worker, connector sync scheduler/workers, notifications, outbox, hygiene,
  security sweep, memory summarizer and plugin manager all start from bootstrap.
- **Data:** one Postgres database with forced RLS keyed on `app.current_org`,
  pgvector HNSW for embeddings, a generated `tsvector` column for keyword
  search, `pg_trgm` fallback for identifiers; Neo4j for the graph projection;
  Redis for cache, rate limits, sync budgets, SSE/session state; S3-compatible
  object storage (local driver in development).

### The seams that matter (and are real)

- **Read rule:** `internal/governance/access` — `DocReadPredicate` =
  space rule (`private` items + commons/open spaces/membership/user share)
  AND sensitivity labels (public/internal always; confidential/restricted only
  with user or role grants). `Checker` applies the same rule to graph triples,
  memory records and export id lists. Composed into keyword, semantic, graph,
  metadata, catalog, context-builder, MCP, REST, export and knowledgeapi SQL.
- **Write rule:** `application/spaces.WriteRule` + `interfaces/http.RequireDocAccess`
  (read/write/delete), managers-only via `middleware.RequireManager`.
- **Item model:** owner, visibility, source type, original file metadata,
  provenance (connection/external id/URL/author/timestamps), sensitivity, space,
  trash/versions.
- **Retrieval:** four arms (keyword `ts_rank_cd` + trigram, semantic pgvector,
  graph, metadata) fused with switchable weights/RRF; filters are applied
  *inside* each arm's SQL before `LIMIT`.
- **MCP/API:** Streamable HTTP MCP at `/mcp` (protocol 2025-06-18), a
  signed-session transport, a tool allow-list with per-scope mapping, OAuth 2.1
  + DCR + PKCE, and 17 token-callable REST operations enforced by an explicit
  allow-list (`middleware.PublicAPIRoutes`).
- **Connectors:** 20 native providers registered, all currently
  `Implemented: true` (Slack, Notion, GitHub, Drive, Calendar, Jira,
  Confluence, Teams, OneDrive, Dropbox, GitLab, Linear, Gmail, Outlook,
  Salesforce, HubSpot, Zendesk, SharePoint, Asana, ClickUp) plus a 1,035-app
  Nango catalog. Providers that a source path cannot serve return
  `NotImplemented`, never fake success.
- **Portability:** asynchronous export/import jobs, a versioned v2 ZIP with
  `checksums.sha256`, round-trip tests, self-service account deletion and a
  workspace purge via cascading FKs.

---

## 3. What is genuinely strong

These are not marketing claims; the code backs them.

1. **One read authorization rule, enforced everywhere, with conformance tests.**
   `TestReadSeamsApplyTheRule` enumerates 14 seam files and fails if a call site
   disappears; mutation checks are part of the team's stated process. This is
   rare and is the single best thing about the codebase.
2. **Tenant isolation at the database layer, with a catalog-driven guard.**
   `TestRLSCoversEveryTenantTable` walks `pg_class`, requires a policy or a
   documented exemption, and checks the exemption list in both directions.
   Production refuses to boot with RLS off, a superuser/BYPASSRLS role, or a
   missing/placeholder credential key.
3. **Job queues done properly.** `SKIP LOCKED` + leases + reapers + backoff +
   per-tenant/provider fairness + Redis rate budgets. Export/import jobs reuse
   the same idiom rather than inventing a newer one.
4. **No fake functionality in the product paths.** Missing credentials degrade
   to documented no-ops/refusals (Zoom, WhatsApp, Tavily, Anthropic, billing),
   and the demo works by uploading real documents through the real API
   (`internal/demoseed`). The "Coming soon" connector badge is computed from
   `Implemented`, not asserted.
5. **SSRF protection** that validates every redirect hop and installs a dialer
   `Control` check after DNS resolution (defeats rebinding), blocking private,
   loopback, link-local, CGNAT and IPv6 ULA ranges.
6. **Operational discipline:** advisory-locked migrations with a separate
   `cmd/migrate`, schema-behind refusal, pg_dump + age + object storage +
   verify job, OTel traces through the RAG pipeline and the BFF, Prometheus
   metrics, Grafana panels, gitleaks.
7. **Documentation culture.** `AGENTS.md`, `ENGINEERING_PRINCIPLES.md`, the
   milestone inventory, `CAPABILITIES.md`, ADRs, runbooks and a handoff file.
   The inventory is unusually honest about what is *not* done.
8. **Public API contract:** OpenAPI is byte-identical in both copies
   (verified: same SHA-256), with a drift test and archetype tests in both SDKs.

---

## 4. Findings

Severity is my own: **P0** = exploitable or invalidates a promise now;
**P1** = the build/contract is broken or materially misleading; **P2** =
structural risk; **P3** = cleanup.

### P0 — A super-admin with published credentials is created by the migrations

`migrations/postgres/004_seed_reference_data.sql:2-8` creates the default
organization and `admin@company-brain.dev`. `migrations/postgres/009_seed_auth_data.sql:1-23`
sets its password hash (the migration itself documents the plaintext as
`password123`), marks it active, makes it `Super Admin` in the organization
(migration `075` later normalises that membership role to `admin`), and links
the platform `Super Admin` RBAC role.

Nothing later removes, disables or gates this account (checked all 109
migrations). Migrations run in production through `cmd/migrate` and
`deploy.sh`, unconditionally. `AuthService.Login`
(`internal/application/platform/platform_service.go:476-526`) happily signs it
in, and `middleware/auth.go:336-371` resolves the `user_roles` row to the
platform Super Admin RBAC role on every request (its full permission set is
loaded) while the organisation membership role is `admin`. `RequirePermission`
and `RequireManager` both admit it, and the local `superAdmin` flag also
bypasses the workspace MFA requirement.

So **any deployment that has merely applied migrations has a working platform
super-admin whose password is in the repository**. Today the API is not hosted
(per `HANDOFF.md`), which is the only reason this is not an active compromise;
it becomes one the moment `api.breno.ng` exists.

**Fix (before any deployment):** a new migration that deletes the seeded
user/membership/role (or sets `status='disabled'`, rotates the hash and removes
the `user_roles` row); better, make seed data a development-only path
(`cmd/seed`) rather than numbered migrations, and add a startup guard that
refuses production if a user with that email is active. Add a test that a
freshly migrated production-shaped database has no known-credential account.

### P0/P1 — The schema invariant that guarantees deletion is broken on HEAD

`TestEveryOrgTableCascades`
(`internal/workspacesecurity/purge_pg_test.go:28-94`) asserts that **every**
table with an `org_id` column has an `ON DELETE CASCADE` foreign key to
`organizations`, and fails by name otherwise. Two recent migrations break it:

- `migrations/postgres/107_demo_sandboxes.sql:25-32` — `demo_sandboxes.org_id UUID NOT NULL UNIQUE`, no FK (deliberate: the row outlives the workspace).
- `migrations/postgres/108_mcp_capture_drafts.sql:14-31` — `mcp_capture_drafts.org_id UUID NOT NULL`, no FK; `document_id` is `ON DELETE SET NULL`, and the full note `content` is stored on the draft.

The guard query returns both with rule `no foreign key`, and the test has no
allowlist (its comment says the allowlist must stay empty). **The test must
fail on a database with all 110 migrations**, so the "107 packages ok" claim in
`HANDOFF.md` predates these tables. I did not run it (no Go/Postgres here), but
the logic is direct.

The user-facing consequence is worse than a red test: workspace purge is
documented as "one `DELETE FROM organizations`" (inventory M7/M8), but draft
rows and the sandbox registry survive it. Drafts also retain the **full text**
of a note after the document it produced is deleted, and expired drafts are
never swept (there is no `DELETE` job for them; `mcpcapture` has no sweeper).
That is a data-retention gap in a product whose promise is "your knowledge stays
with you" and whose docs promise complete erasure.

**Fix:** migration 111 adds the cascading FKs (or an explicit purge step plus a
documented exemption — but the test currently has no exemption mechanism);
delete drafts on successful confirm and sweep expired/rejected drafts; add the
draft content to the purge receipt test. Re-run the full suite twice on fresh
databases.

### P1 — CI is red on current `main`, and some gates do not run at all

Verified by running the scripts CI runs:

- `node scripts/sync-tokens.mjs --check` → **pass** (all three copies).
- `node scripts/sync-ask-breno.mjs --check` → **fail**, 6 files drifted
  (`apps/{web,landing,admin}/components/ask-breno/*`).
- `node scripts/sync-ask-knowledge.mjs --check` → **fail**, 3 docs drifted
  (`admin__billing-and-coins.md`, `connect-ai__overview.md`,
  `security__compliance.md`).

`.github/workflows/ci.yml:214-216` runs all three in the `frontend` job, so the
frontend job fails before `tsc`/`build`. This is a trivial, mechanical break
(run the sync scripts), but it means "main is green" is not true today.

Other gate gaps:

- **`scripts/check-colors.mjs` is not in any workflow.** The colour rule is
  enforced by review only. It currently reports **1,142 hex literals vs 1,174
  baseline** — improving, but still far from "tokens only".
- **`Frontend E2E Smoke` is manual-only** (`ci.yml:233`) and its 24 mocked
  specs still target the pre-2026-10-02 information architecture
  (`/agents`, `/approvals`, `/routines`, `/skills` are in the `HIDDEN` list and
  redirect to `/knowledge`). It is honest that it is disabled, but there is no
  replacement for the UI regression signal.
- **The TS SDK has no CI job**; its 17 tests run only on a release tag
  (`sdk-publish.yml`). The Go SDK is tested in CI.
- **`docs-lint.sh` only checks that a referenced test name exists**, not that
  the capability is true; `CAPABILITIES.md` lists 13 rows for a 166k-line
  product.

### P1 — The plan of record and public documentation are materially stale

The authoritative documents stopped moving while the code did not:

| Document says | Repository actually has |
|---|---|
| next migration `103` (`AGENTS.md:43`, `ENGINEERING_PRINCIPLES.md:165`) | highest `110`, next `111` |
| 105/107 Go test packages (`inventory`, `HANDOFF`) | 111 package dirs with tests at last count; unverified since the P0 break |
| 18 native connectors; 7 Nango sources ingest (`inventory` M3) | 20 native providers registered, all `Implemented: true`; 19 declare ingest kinds (only Google Calendar connects without ingesting) |
| public docs: "only seven bring knowledge in… Confluence, SharePoint/OneDrive, Dropbox and HubSpot do not ingest yet" (`apps/landing/content/docs/reference/sources.md:7-23`) | Confluence, SharePoint, OneDrive, Dropbox, HubSpot, Teams, Outlook, GitLab, Asana, ClickUp, Salesforce and Zendesk all declare `IngestKinds` and `Implemented: true` |
| HANDOFF dated 2026-10-15, "the one thing not done: API not hosted" | 35 commits since, through 2026-11-04 (demo sandboxes, meetings analysis, admin theming, connect-ai closure, billing, MCP drafts) |
| `GEMINI_MODEL=` for the platform model (`infra/deploy/.env.example:34-36`) | the code reads `GEMINI_MODEL_NAME` (`internal/config/config.go:60`); `GEMINI_MODEL` is read **nowhere**, and the default `gemini-flash-latest` is the alias `HANDOFF.md:64-66` says stalls and must not be used user-facing |

The public docs understate the product (less dangerous than overstating it, but
still wrong), and because those docs are copied into Ask Breno's embedded
knowledge (`scripts/sync-ask-knowledge.mjs`), **the product's own assistant
gives an out-of-date answer about which sources ingest**.

**Fix:** a short docs-truth pass driven by code (grep `Implemented:`/`IngestKinds`
and the migration directory), update the inventory statuses for M1–M10, and add
a CI check that the documented provider count and migration number come from
the code (or at least a `make docs-facts` that regenerates them). Correct
`GEMINI_MODEL` → `GEMINI_MODEL_NAME` in the production example.

### P2 — Runtime/config issues that will bite in production

- **Ask Breno's daily cap is per process, in memory**
  (`internal/askbreno/service.go:100-112`). It resets on restart and multiplies
  by replica count; it is not the global budget the name implies. Move it to
  Redis (the same `INCR`+`PEXPIRE` idiom as `rate_limit.go`) or state the
  limitation in the runbook.
- **CORS is `Access-Control-Allow-Origin: *`** with no `Vary: Origin` for every
  route (`internal/middleware/middleware.go:123-138`). Auth is header/cookie
  based, so this is not an immediate token leak, but it is broader than a
  product with a known frontend origin needs.
- **`clientIP` trusts the leftmost `X-Forwarded-For`**
  (`internal/middleware/rate_limit.go:76-90`). Behind Caddy that is fine;
  if the API port is reachable directly, per-IP limits (login 10/min, public
  Ask 30/h) are spoofable. Bind the API to the proxy network only.
- **The timeout middleware starts a goroutine that is never stopped**
  (`middleware.go:176-207`). On timeout it writes 504 while the handler
  goroutine may still write to the same `http.ResponseWriter`; the request
  context is cancelled but handlers that ignore it keep running. This is a
  latent race and goroutine leak on every slow request.
- **`GET /api/v1/documents` BFF route invents the seeded org id** as a default
  and skips `authHeaders()` (`apps/web/app/api/documents/route.ts:8-15`). The
  API ignores the parameter, but it is a client-controlled `org_id` in a route
  that also loses workspace/trace propagation.
- **Missing env documentation:** `SEARCH_FUSION`, `SEARCH_RRF_K`,
  `QWEN_EMBEDDING_MODEL`, `TAVILY_API_BASE`, `GITHUB_TOKEN`, `OPENAI_API_BASE`,
  `OPENAI_MODEL` are read by runtime code but absent from `.env.example` /
  `infra/deploy/.env.example`, which breaks the repository's own rule.

### P2 — Frontend architecture and test shape

- **No `(dashboard)/layout.tsx`.** All 43 pages mount `DashboardLayout`
  themselves, so the sidebar, command palette, splash screen and modals are
  re-created on every navigation; `SplashScreen ready={!authLoading}` flashes per
  page.
- **BFF duplication.** ≈215 of 275 routes hand-roll `fetch`, 67 have no
  error handling, 54 read the cookie directly instead of `authHeaders()`. The
  shared `proxy`/`relay` helpers exist but are used by ~59 routes.
- **Dead-but-maintained routes:** `/dashboard`, `/assistant` (1,032 lines),
  `/library`, `/documents`, `/workspace`, `/artifacts`, `/brands`, `/agents`,
  `/routines`, `/workflows`, `/skills`, `/teach`, `/admin/events`,
  `/admin/plugins` — roughly 5,400 lines behind redirects, plus an unimported
  784-line `settings-modal.tsx`. This is the "hidden, not deleted" policy taken
  to its logical extreme; it is maintained infrastructure that no user can
  reach.
- **Two (three, with admin) primitive systems:** `components/ui/*` and
  `components/page/primitives.tsx`; admin has its own copies. No shared UI
  package.
- **Design-token drift despite the rule:** 29 `white`/`black` utility
  occurrences and 86 hex literals in `apps/web`; the main clusters are
  `components/ui/analysis-card.tsx` (26, documented data-viz exception),
  `components/cards/note-editor.tsx` (16), `components/three/GraphScene.tsx`
  (14), `components/graph/graph-canvas.tsx` (7).
- **Accessibility:** `app/layout.tsx:60` sets `maximumScale: 1`, which blocks
  pinch-zoom (WCAG 1.4.4); several clickable `<div>`s have `role="button"`
  without keyboard handlers.
- **No web unit tests.** `apps/web/package.json` has no runner; only Playwright
  specs (stale mocked suite + 8 live specs). 145 client components with
  `useEffect` fetching and a monkey-patched `window.fetch` in
  `lib/session-retry.ts` have no isolated tests.
- **No per-page metadata / server rendering:** only the legal pages export
  `metadata`; every authenticated screen shares the root title. Fine for an
  app, but it means SEO/social previews for shared links are all identical.

### P2 — Test coverage is deep in security, thin in breadth

- 391 Go test files/1,697 tests is substantial, and the integration suite is
  real (55 files/147 tests) when `TEST_PG_DSN` is set.
- **55 package directories with production code have no test file**
  (including `internal/compliance`, `application/lifecycle`,
  `infrastructure/database/redis`, `observability/metrics`, `bootstrap` and
  most of `domain/*`).
- **77 tests assert only a 401/403** for handler auth, and ~10 files assert
  status codes without decoding bodies. Good negative coverage, weak positive
  coverage.
- Integration tests **skip silently** without `TEST_PG_DSN` — a bare
  `go test ./...` can be green over tests that never ran. The team knows this
  and documents it, but it is a trap for any new contributor/agent.
- The **mock E2E suite is structurally obsolete** (4 specs navigate to hidden
  routes); the live suite covers the golden path but only 8 tests.

### P3 — Consistency and hygiene

- **Seeded sample content** (`Default Hackathon Dev Org`, ADR-008 document and
  evidence, a `Local Upload Folder`) is applied by migrations in every
  environment, not just development.
- **`packages/*` placeholders** and a root `pnpm` workspace with no
  `pnpm-lock.yaml`, while `apps/web` uses `package-lock.json` and CI uses
  `npm ci`. Pick one manager per workspace and delete what is not used.
- **CLI has 20+ `[preview]` stub commands** (`apps/cli/cmd/stubs.go`) that
  print "not yet active"; `events` is registered both as a real command
  (`event_commands.go`) and as a stub (`stubs.go:93`). Hidden-by-default is
  honest, but "every control works or does not exist" argues for removing
  them.
- **God files:** `bootstrap.go` 2,436 lines/109 KB, `document_handler.go`
  1,346 lines, `answer_service.go` 935, `memory/page.tsx` 1,096,
  `integrations/sources/page.tsx` 1,077. They are well-commented, but they are
  the places where a change is most likely to break something unrelated.
- **Lost indexes:** migration `008` drops `audit_logs` CASCADE and does not
  recreate the three indexes from `002`; `documents` has no
  `(org_id, created_at DESC) WHERE deleted_at IS NULL` index for the main list.
- **Data-model split:** decisions live in `decision_memory` with JSONB
  `evidence_refs`/`source_id` and no FK; meetings also store a `decisions`
  JSONB. Memory/decisions are therefore a parallel store, not part of the one
  item model.
- **Nullable-string scans:** several AI entity/relationship columns are
  nullable and scanned into plain `string`s; the export bug this caused is
  documented and patched with `COALESCE`, but any new query omitting it fails
  at scan time.
- **Account deletion sweep is FK-driven**, so non-FK user references
  (`knowledge_space_members.user_id`, `knowledge_shares.subject_id`,
  `mcp_capture_drafts.user_id`) survive erasure; the anonymised user row makes
  this mostly harmless, but it is not the "zero trace" the docs claim.
- **Commit hygiene:** latest commit `9b2b774 "latest-change"` is not a
  conventional commit and adds only pitch-deck assets; `HANDOFF.md` is dated
  2026-10-15 while 35 commits followed.

---

## 5. Verification status (honest)

| Check | Result |
|---|---|
| `node scripts/sync-tokens.mjs --check` | pass (web, landing, admin) |
| `node scripts/sync-ask-breno.mjs --check` | **fail** — 6 drifted copies |
| `node scripts/sync-ask-knowledge.mjs --check` | **fail** — 3 drifted docs |
| `node scripts/check-colors.mjs` | 1,142 hex vs 1,174 baseline (not a CI gate) |
| OpenAPI copies | **byte-identical** (SHA-256 match) |
| Stock Tailwind palette sweep (the AGENTS grep) | 0 matches in `apps/web/app` + `components` |
| Migrations count / max | 109 files, max `110`, `042` absent |
| `checkProductionSafety` / RLS / SSRF / auth rules | read, not dynamically tested |
| Go build/vet/gofmt/tests | **not run** (no toolchain) |
| tsc/build/Playwright | **not run** (no deps) |
| Browser check | **none** |

The repository's own rule applies to this document too: absence of a run is
not evidence of success.

---

## 6. Prioritised recommendations

> The second pass (§8) added two P0s (the graph explorer and the trust tables)
> and one P1 (`/search/history`); §8.11 is the consolidated list. This section
> remains the first-pass plan.

**P0 — before any hosted deployment**
1. Remove/disable the seeded `admin@company-brain.dev` account and add a test
   that a production-shaped database has no published-credential account.
2. Add migration 111: cascading FKs for `demo_sandboxes` and
   `mcp_capture_drafts` (or an explicit purge step plus a documented exemption —
   the guard test currently has no exemption mechanism); redact or delete draft
   content once a draft reaches a terminal status; sweep expired/rejected
   drafts; extend the purge test.
3. Re-run the full Go suite twice on fresh databases; fix what it finds. Do
   not trust any "green" claim until this is done.

**P1 — restore a trustworthy baseline (a day, not a sprint)**
4. Run `sync-ask-breno` and `sync-ask-knowledge`; commit the regenerated
   copies. Add `check-colors` to CI and lower the baseline as literals are
   removed.
5. Update `AGENTS.md`, `ENGINEERING_PRINCIPLES.md`, the milestone inventory and
   `HANDOFF.md` from the code: migration number, provider/source counts, test
   package count, M1–M10 status. Fix the public docs' "seven sources" claim and
   `GEMINI_MODEL` in the production example.
6. Decide the `Frontend E2E Smoke` question: rewrite the specs against the
   current IA, delete the ones for hidden surfaces, or remove the job. Do not
   leave a red/manual suite as the only UI signal.

**P2 — structural work worth scheduling**
7. Frontend: add a `(dashboard)` layout; migrate the remaining hand-rolled BFF
   routes to `proxy`/`relay`; delete the ~5.4k lines of redirected pages or
   move them to a `legacy/` tree with a single owner; add Vitest + a small
   component-test suite; fix `maximumScale`.
8. Move Ask Breno's cap to Redis; add a draft/expiry sweeper; bind the API to
   the proxy network; tighten CORS to the known origins; fix the timeout
   middleware to not write after the handler may still write.
9. Add tests for the 55 untested package dirs (start with
   `application/lifecycle`, `compliance`, `bootstrap`, `observability`);
   add the TS SDK to CI.

**P3 — clean-up**
10. Delete the empty `packages/*` shells (or populate them); remove CLI preview
    stubs; consolidate the UI primitives; add the missing indexes; rename
    `sirmx`/`company-brain` identifiers only as part of a deliberate migration
    with compatibility shims.

---

## 7. Where to look next (map for future sessions)

| Question | Start at |
|---|---|
| Why does a request get 403/404? | `internal/middleware/auth.go`, `interfaces/http/document_access.go`, `governance/access` |
| Where is the read rule applied? | `grep "access.DocReadPredicate("`; `governance/access/access_test.go` lists the seams |
| How does ingestion work? | `application/services/ai_pipeline_service.go`, `document_ingestion_service.go`, `ai_worker_service.go`, `infrastructure/extractor` |
| How does sync work? | `connector/application/engine.go`, `infrastructure/sync_queue.go`, `scheduler/`, `worker_pool.go` |
| How does a connector declare what it does? | `connector/domain/capability.go`, `connector/providers/*.go` (`Manifest`, `Capabilities`) |
| How is MCP authorized? | `interfaces/mcp/server/scopes.go`, `transport/streamable.go`, `application/platform/mcp_tokens.go` |
| How is the public REST subset defined? | `middleware/api_token.go` (`PublicAPIRoutes`), `internal/apidocs` |
| What is migrated and when? | `infrastructure/database/postgres/migrations.go`, `migrations/postgres/`, `cmd/migrate` |
| Why is a table safe from cross-tenant reads? | `infrastructure/database/postgres/rls.go`, `rls_pg_test.go`, migration `100` |
| What is actually tested? | `docs/CAPABILITIES.md`, `*_test.go`; integration tests skip without `TEST_PG_DSN` |
| What is the product's current promise/status? | `docs/mvp/feature-inventory-and-milestones.md` — but verify it against the code; it is stale |

---

## 8. Second pass — clients, landing/admin, and three isolation holes

A second read-only pass covered the native/desktop clients, the marketing/docs
site, the admin console, and the security-critical paths (OAuth, billing,
sessions, uploads, sharing, webhooks, infrastructure). It found four issues
that change the priority order, and a set of smaller ones. Everything below is
from the code; no Go test, database or browser was run.

### 8.1 P0 — the graph explorer bypasses the read rule

The graph API is mounted under the authenticated group with the rate limiter
and **no access checker** (`internal/bootstrap/bootstrap.go:1993-2001`).
`GraphHandler` has no `access.Checker` field or setter
(`internal/interfaces/http/graph_handler.go`), `ExplorerService` passes only
`ctx` to the repository (`internal/application/graph/explorer_service.go:16-51`),
and the Neo4j repository scopes only by `orgScope(ctx)` — never by space,
visibility or sensitivity (`internal/infrastructure/graph/neo4j_repository.go:219-250,388-427`).

Consequences, all reachable by any member (viewer included):

- `GET /api/v1/graph` and `/graph/nodes` list every entity in the workspace,
  with `Description` (`graph_handler.go:175-225`, `mapNode`).
- `GET /api/v1/graph/node/{id}/evidence` returns `SourceText` and `DocumentID`
  for every document supporting the entity (`graph_handler.go:287-311`). A
  member can therefore read evidence text from a **private ("Only me") item or
  a confidential document** merely by walking the org-wide graph.
- `GET /api/v1/graph/document/{id}/entities` takes any document UUID and
  returns its entities without checking that the caller may read the document
  (`graph_handler.go:317-333`) — an IDOR.
- `GetSubgraph`, `GetBlastRadius`, `GetNodePath`, `Search` and the statistics
  endpoints share the same org-only scope.

This contradicts the milestone inventory's "sensitivity enforced in … the
graph" for the explorer surface, and `TestReadSeamsApplyTheRule` does not list
`graph_handler.go` or `explorer_service.go` among its seams
(`internal/governance/access/access_test.go:63-81`). The integration test that
touches `GraphHandler` constructs it with nil services and exercises only the
manager-gated merge routes (`internal/integration/knowledge_permissions_integration_test.go:94-114`).

**Fix:** inject the `access.Checker`, resolve readable document ids for the
entity set, and drop nodes/edges/evidence with no readable support; require
`DocRead` on `/graph/document/{id}/entities`; add the graph handler to the seam
test. Consider not projecting private items at all, or projecting them with the
visibility attributes needed to filter.

### 8.2 P0 — five trust tables have no tenant column at all

Migration 020 creates `trust_scores`, `grounding_audits`, `search_provenance`,
`entity_provenance` and `reasoning_traces` (`migrations/postgres/020_trust_layer.sql:22-83`).
None of them has `org_id`, `workspace_id` or `tenant_id`, and no later migration
adds one (checked 021–110). The RLS guard only inspects tables that *have* a
tenant column (`rls_pg_test.go:22-53`), so it passes; the cascade guard only
inspects tables with `org_id` (`purge_pg_test.go:28-94`), so it passes too.

What they store matters:

- `reasoning_traces.input_payload` contains the question verbatim
  (`internal/application/search/answer_service.go:373-380`) and the output
  payload contains retrieval/ranking metadata.
- `grounding_audits.statement` contains answer sentences, with source chunk ids
  (`internal/trust/engine.go:302`).
- `search_provenance` ties a history id to document and chunk ids.

Reads are by id with no org filter (`internal/trust/engine.go:352-369,380-397,409-421`),
behind authenticated `/trust/*` routes. So: a workspace purge (the documented
"one `DELETE FROM organizations`") leaves all five tables untouched, and an
account erasure does too; the data is tenant-derived content with no tenant
attribution. If an id ever leaks (history ids appear in API responses), the
row is readable across tenants once RLS is enforced, because there is no policy
that could apply.

**Fix:** migration 111 adds `org_id`/`workspace_id` with a backfill
(`reasoning_traces`→`search_history`, `grounding_audits`/`search_provenance`
likewise, `entity_provenance`/`trust_scores`→`canonical_entities`), forced RLS,
an `ON DELETE CASCADE` FK, and rows in the purge test's expectations. If any
table is genuinely global, say so in the RLS exemption list with a reason — but
these are not.

### 8.3 P1 — `GET /search/history` returns every member's questions and answers

`PostgresSearchRepository.GetHistory` filters on `org_id` only, not `user_id`
(`internal/infrastructure/search/postgres_search_repository.go:130-150`), and
`SearchHandler.History` passes the org and limit straight through
(`internal/interfaces/http/search_handler.go:519-539`). The route is in the
authenticated member group (`/search`), so **any member or viewer can read every
teammate's recent questions and full answers**, including answers generated
against confidential documents under the asker's clearance. The conversation
endpoints next to it *do* filter by user
(`postgres_search_repository.go:168-197`), which makes this look like an
oversight. The web BFF exposes it at `/api/search/history`
(`apps/web/app/api/search/history/route.ts`), though no current page calls it.

**Fix:** add `user_id = $2` (matching conversations), or make a workspace-wide
view manager-only and redact answers; do not leave it open to viewers.

### 8.4 P1 — public document share links never expire and cannot be revoked

`document_shares` is `(token, doc_id, created_at)` only
(`migrations/postgres/058_document_shares.sql`). `CreateShare` returns the
existing token forever; there is no delete/expiry endpoint; and
`GET /documents/shared/{token}` returns the document body with no re-check of
the document's current space, sensitivity or the sharer's membership
(`document_handler.go:1209-1239`). A link created when the document was
`internal` keeps working after it is moved to a restricted space or raised to
`confidential`; it survives the sharer leaving the workspace; and anyone who
ever saw the URL retains access until the document itself is deleted (the FK
cascades). For a product whose differentiating control is sensitivity labels,
that is a material privacy gap.

**Fix:** add `expires_at`, `revoked_at` and `created_by`; a revoke endpoint;
and re-evaluate the read rule at redemption time (at minimum, refuse if the
document is trashed or the link is revoked; ideally require the sharer still be
a member and the document still be readable by them).

### 8.5 P1 — the browser extension captures page text passively and reports false success

With a token stored, `content.js` runs on every `http(s)` page and, 1.5 s after
load, POSTs the URL and up to 4,000 characters of `document.body.innerText` to
`/api/v1/browsing/match` (`apps/extension/content.js:64-84`). The feature-flag
check is server-side: the server answers 403 when the org has not enabled
augmented browsing, but the excerpt has already left the browser. The public
docs describe the extension as capturing on demand (a selection, the address,
or a screenshot), not as reading every page automatically
(`apps/landing/content/docs/guides/capture-knowledge.md:40-42`).

Separately, the settings screen treats **any** status other than 401 as proof
the token works and shows "✓ Connected and saved successfully"
(`apps/extension/popup.js:312-334`). A 404 (wrong URL) or 500 is reported as a
successful connection — exactly the "plausible fake success" the engineering
rules forbid.

**Fix:** fetch a server-side config/flag before enabling passive matching, make
it opt-in per site or explicit, state the behaviour in the privacy notice, and
accept only 200/400/403/422 as "authenticated" in the settings test.

### 8.6 P1 — CLI: login token is written to a key no command reads

`breno login` stores the OAuth credential under `<profile>:oauth`
(`apps/cli/internal/auth/oauth.go:22-24`, `apps/cli/cmd/login.go:62`), but the
root command initialises the API client from `GetToken(<profile>)`
(`apps/cli/cmd/root.go:100`), which login never writes. Commands that call
`GetOAuthToken` per request (`knowledge`, `mcp`) work; the legacy groups
(`status`, `graph`, `memory`, `trust`, `events`, `workflows`, `plugin`,
`agents`, …) send **no Authorization** after a successful login.

Also:

- `breno graph search` always returns 400: it sends the query as a URL
  parameter and a nil body (`apps/cli/cmd/graph_twin_commands.go:75`), while
  the handler requires a JSON body (`graph_handler.go:337-340`).
- Most legacy commands use `Run`, render the error, and return — the process
  exits 0 on failure (`apps/cli/cmd/status.go:45-61` and many siblings), so
  scripts cannot detect a failed call.
- There are 44 hidden `[preview]` stubs, and `events` is registered both as a
  real group and as a stub (`stubs.go:93`).

**Fix:** write the access token to the slot the client reads (or make the
client resolve the OAuth credential and refresh it), switch command entry
points to `RunE`, send a JSON body for graph search, and remove the stubs or
make them honest refusals with a non-zero exit.

### 8.7 P2 — native and mobile clients

- iOS (Keychain, `AfterFirstUnlockThisDeviceOnly`) and Android (AES-GCM with an
  AndroidKeyStore key) store tokens soundly. Neither implements MFA, so an
  account in an MFA-required workspace cannot sign in on either app.
- Android's release build inherits the emulator API URL
  `http://10.0.2.2:8080` (`apps/android/app/build.gradle.kts:28-39`); iOS ships
  `aps-environment: development` for every configuration.
- No client pins certificates (acceptable for now; note it).
- `apps/mobile` (quarantined, do not ship) has no login UI, shows fabricated
  briefings/obligations and a hardcoded "Ismail" profile, and its reminder
  button always renders "Saved ✓" even when the call fails
  (`apps/mobile/lib/homeService.ts:45-75`, `app/(tabs)/home.tsx:59-67`). It is
  the clearest violation of the no-fake rule in the tree and must stay
  quarantined.

### 8.8 P1 — landing/legal/documentation inaccuracies

- **False privacy statement.** The landing privacy page says the site "writes
  nothing to `localStorage` or `sessionStorage`"
  (`apps/landing/app/(marketing)/privacy/page.tsx:128`), but Ask Breno is
  mounted on every landing page (`apps/landing/app/layout.tsx:115`) and writes
  up to 40 messages to `sessionStorage` on mount and after every turn
  (`packages/ask-breno/AskBreno.tsx:166-174`). This is a legal/NDPA
  misstatement, not a typo.
- **MCP tool count and capture semantics.** Public docs say "nine tools" in two
  places; there are ten (`read_document` and `capture_confirm` were added).
  They also say `capture_note` saves a note; the tool proposes a draft and
  requires a human-approved `capture_confirm` (`tools/capture.go:122-167`).
- **OCR page cap.** Docs say scanned PDFs stop at 30 pages; the default is 100
  and the ceiling 1,000 (`internal/config/config.go:137-160`).
- **Who can buy coins.** Docs give billing purchase to managers/admins; the
  handler refuses anyone but the owner
  (`internal/billing/handler.go:124-126`, `internal/team/team.go:50-55`).
- **Coin value.** The pricing page says "one coin is one US cent" while showing
  naira packs only; the naira pack is 500 coins for ₦4,500 (~₦9/coin)
  (`internal/billing/packs.go:33`).
- **Stale known limits.** The page says seven apps ingest (19 do), that
  scheduled workspace backups are not built (the operator backups in
  `infra/k8s/cronjob-backup.yaml` + `infra/deploy/backup-daily.sh` are), and
  that item create/delete/share/space changes are not audit-logged (the audit
  middleware logs every non-GET on the knowledge group,
  `internal/middleware/audit.go:30-51`).
- **Admin console contradictions.** The login page says "Customer content is
  never shown here, only counts and status", but the Inbox page renders contact
  form messages, names and emails. List pages hard-code `limit=100`, and the
  workspaces CSV exports only the rows on screen — so a workspace with more
  than 100 items gets a silently truncated "export". The `/api/admin/[...path]`
  relay has no path allowlist or origin check (SameSite=strict is the only
  protection).
- The landing app sets no CSP/HSTS in `next.config.mjs` (the admin app does).

### 8.9 P2 — upload and webhook resource limits

- The upload handler calls `ParseMultipartForm(10 MB)` and only *afterwards*
  validates `header.Size <= 25 MB` (`document_handler.go:156-191`,
  `size_validator.go`). `ParseMultipartForm`'s argument is the in-memory
  threshold, not a body limit, so a direct API client can spill an arbitrarily
  large multipart body to temporary storage before rejection. The production
  Caddy caps at 100 MB (`infra/deploy/Caddyfile:9-11`); a k8s ingress or direct
  API port may not.
- `DocxExtractor` does `io.ReadAll` on `word/document.xml` with no cap
  (`extractor/docx.go:44-50`); `PptxExtractor` has a 32 MB part cap
  (`extractor/pptx.go:32-60`). A 25 MB DOCX zip bomb can expand to gigabytes.
- Zoom ingestion runs after the webhook with `context.Background()` and
  `http.DefaultClient` (no timeout, unbounded `io.Copy` to a temp file)
  (`zoom_webhook_handler.go:211-255`, `meetings/zoom/client.go:25-31`); the
  WhatsApp client has the same default client. A slow/large download can leak a
  goroutine and fill the disk.

### 8.10 Smaller notes

- TOTP codes are accepted for ±1 step with no replay tracking
  (`security/totp.go:72-88`); a code can be reused within ~90 s for another
  step-up action. Low risk, standard mitigation is a last-used counter.
- The unauthenticated health endpoint exposes `version`, `git_commit` and
  `env` (`health/handler.go:169-179`).
- `ListLinks` returns linked documents' titles without applying the read rule
  (`document_handler.go:1198-1205`), so a link to a document whose sensitivity
  was later raised still discloses its title.
- `knowledge_space_members.user_id`, `knowledge_shares.subject_id` and
  `mcp_capture_drafts` are not in the FK-driven account sweep.
- `apps/landing`'s sitemap omits the six product pages and three developer
  sub-pages it claims to include; landing has no security headers.
- The CLI fallback token "encryption" derives its key from public inputs
  (home directory + product name + profile) and is obfuscation, not
  encryption (`apps/cli/internal/auth/auth.go:66-84`).
- The `.docx` extractor, `ListLinks`, `/search/history`, the graph explorer and
  the five trust tables are all absent from `TestReadSeamsApplyTheRule`; the
  seam list is the first thing to extend, because it is the mechanism that is
  supposed to make this class of bug impossible.

### 8.11 Updated priority list

| Priority | Item | Why |
|---|---|---|
| **P0** | Remove/disable the seeded `admin@company-brain.dev` super-admin | published credentials, full platform permissions |
| **P0** | Fix the cascade/purge (107/108) and add the missing FKs | data left behind after deletion; guard test must fail on HEAD |
| **P0** | Put the read rule on the graph explorer (and `ListLinks`) | private/confidential text readable by any member |
| **P0** | Give the five trust tables a tenant column, RLS and cascade | content cannot be isolated or purged |
| **P1** | Scope `/search/history` to the caller (or manager-only) | teammates' Q&A readable by viewers |
| **P1** | Expiry + revocation for document share links | permanent public links to sensitive items |
| **P1** | Restore CI drift (ask-breno, ask-knowledge); gate `check-colors` | main is red; colour rule unenforced |
| **P1** | Fix the false privacy statement and the public docs facts | legal exposure; Ask Breno repeats stale facts |
| **P1** | Extension passive capture + false "Connected" state; CLI token wiring + exit codes | privacy and "no fake functionality" |
| **P2** | Upload/extractor bounds, Zoom/WhatsApp timeouts, TOTP replay | availability and defence in depth |
| **P2** | Frontend layout/proxy/dead-route cleanup; native MFA; package consolidation | structure and completeness |

The first four P0s are all reachable **before** any new feature work and none
requires a product decision. The share-link and extension design choices do
need the owner's call (expiry policy; whether passive matching is opt-in).

---

*This document is an assessment, not a change. No source file was modified and
no generated copy was regenerated for this report; the drift and colour results
quoted above are the state found on disk.*

---

## 9. Local environment and verification (2026-11-14 / 15)

The development toolchain was installed into `.tools/` (excluded via
`.git/info/exclude`, not committed):

| Component | Version / location |
|---|---|
| Go | **1.25.14 windows/amd64**, `.tools/go` (official zip, SHA-256 verified) |
| Go module cache / build cache | `.tools/gopath/pkg/mod`, `.tools/gocache` |
| Node | v26.13.0 (system) |
| npm | 11.20.0 (system) |
| pnpm | **9.4.0** (`.tools/pnpm`) |
| Web deps | `apps/web/node_modules` (562 packages, lockfile) |
| Landing deps | `apps/landing/node_modules` (163 packages) |
| Admin deps | `apps/admin/node_modules` (174 packages) |
| TS SDK deps | `packages/sdk-ts/node_modules` (1 package) |

A convenience environment script is at `.tools/env.ps1` (sets `PATH`,
`GOPATH`, `GOMODCACHE`, `GOCACHE`, `TMP`, `GOOS=linux`).

### What was verified

| Check | Result |
|---|---|
| `GOOS=linux CGO_ENABLED=0 go build ./...` (API) | **exit 0** |
| `GOOS=linux CGO_ENABLED=0 go vet ./...` (API) | **exit 0** |
| `go build ./...` (CLI, Go SDK) | **exit 0** |
| `go test` on the 150 packages that compile on Windows (excludes `plugin`, `bootstrap`, `cmd`) | **100 ok, 47 no test files, 3 build failures, 0 test failures** |
| `gofmt -l` on a canonical LF checkout | **2 files fail**: `apps/api/internal/application/services/ai_pipeline_service.go` (struct field alignment) and `apps/cli/cmd/version.go` - **CI's format step would be red on HEAD** |
| `tsc --noEmit` (web, landing, admin) | **exit 0** for all three |
| `next build` (web, landing, admin) | **exit 0** for all three |
| `npm test` (TS SDK) | **17/17 pass** |

**Why three Go test packages could not build on Windows:** the API's
`internal/plugin/sandbox/process.go` uses `syscall.SysProcAttr.Setpgid` and
`syscall.Kill`, which do not exist on Windows. The package has no build tags.
The production target is Linux, so the Linux cross-build and `go vet` pass; a
Windows developer cannot run the full suite natively. This is a portability gap
worth a `_unix.go` split (and a Windows no-op) if Windows is to be a supported
dev host.

**Gofmt caveat:** this checkout has `core.autocrlf=true`, so every file is CRLF
and `gofmt -l .` flags all 1,023 files. The check above was made on an
LF-normalised copy of the tree; the two failures are genuine. Run
`gofmt -w` on those two files before the next commit.

### Local stack running (2026-11-15)

Docker Desktop was already installed under
`C:\Users\user\AppData\Local\Programs\DockerDesktop`. Its registry DNS failed
once; a `docker desktop restart` fixed it, and the stack came up:

| Service | Endpoint |
|---|---|
| Web (Next dev) | http://localhost:3000 |
| API (Go) | http://localhost:8080 - readiness `/api/v1/health/ready`, liveness `/api/v1/health/live` |
| PostgreSQL 17 + pgvector | `localhost:5432`, db `company_brain_dev` |
| Neo4j 5.26 | http://localhost:7474 - bolt `localhost:7687` |
| Redis 7 | `localhost:6379` |
| MinIO | S3 `localhost:9002` - console http://localhost:9003 |
| Tempo | OTLP/HTTP `localhost:4318` - API `localhost:3200` |

Containers: `cb-backend`, `cb-postgres`, `cb-neo4j`, `cb-redis`, `cb-minio`,
`cb-tempo` (all healthy). Migrations 001-110 applied on first boot.

The API runs as a **prebuilt Linux binary** at `bin/api` (68 MB, gitignored)
because the compose Dockerfile's fallback is `go run` inside the container,
which re-downloads the whole module graph on every start. Rebuild with
`.tools/rebuild-api.ps1`, which cross-compiles `cmd/server` for Linux and
restarts `cb-backend`. A full-stack start script is `.tools/start-stack.ps1`.

**Verified end to end:** `admin@company-brain.dev` / `password123` signs in on
the API and through the web BFF (`POST /api/auth/login` -> `/api/auth/me`);
`/home`, `/knowledge`, `/chat`, `/connect-ai`, `/export`, `/settings` and
`/memory` all return 200 with that session; a Markdown note uploaded through
`POST /documents/upload` reached `completed` and was found by
`POST /search/query` (keyword score 0.5), then trashed and purged.

**Expected dev warnings, not failures:**

- **No model key** was supplied, so embeddings are the mock random vectors and
  enrichment fails honestly (`401`, "Searchable, but not enriched"). Keyword and
  metadata retrieval work; semantic ranking is meaningless until a
  `GEMINI_API_KEY`/`QWEN_API_KEY` is in `.env`. Transcription, OCR, email and
  Nango are likewise disabled and say so.
- **RLS is off** (`DB_RLS_ENFORCE=false`) and the DB role is `postgres`
  (superuser), so the API logs the production-safety warnings it is designed to
  log outside production.
- `CREDENTIAL_ENCRYPTION_KEY` is generated into the local `.env` (gitignored) so
  the AI-account/credential paths are usable; `NEO4J_PASSWORD` stays the
  compose default.

### Not installed

- **Playwright browsers.** The mocked suite is stale/manual; installing a
  ~200 MB browser would not add a working UI signal yet.
- **Android SDK / Xcode.** Android needs a JDK + SDK; iOS cannot build on
  Windows. The native apps were not built.

The seeded `admin@company-brain.dev` super-admin with the published password is
present in this database - it is the P0 from sections 4 and 8 and must be
removed before any hosted deployment.
