# Agent handoff — Breno, 2026-10-08

You are picking up a long-running engineering effort on **Breno**. This document tells you where things
stand, why, and what to do next. Read all of it before changing anything.

> **Your first job is to understand, not to build.** Read the repository and the documents listed in §3
> until you can explain the current product scope, the architecture seams in §6, and the verification
> standard in §7. Then do §10 (revise the engineering principles), then continue the roadmap (§9).

---

## 1. What Breno is right now

Breno is an **Intelligence Layer / Organizational Memory Layer** (never call it a "second brain" or an
"AI assistant/chatbot" — `AGENTS.md`). The long-term vision is a persistent intelligence layer that
preserves what matters, understands context over time and turns it into action.

**On 2026-10-06 the product owner narrowed the MVP to one promise: _Knowledge Preservation &
Portability — "Your knowledge stays with you."_** Users capture, preserve, organize, retrieve,
understand, export and carry their knowledge across tools — including the MCP layer, APIs, source
connections, ingestion, sync, provenance, permissions and portability, with a target of **1,000 connected
sources**.

Everything built for later capabilities — agents, routines, workflows/approvals, skills, Teach Breno,
artifacts, brand profiles, business brains, commitments/proactive briefings, action drafting, plugins,
event triggers — **stays in the code but is hidden** from the product (web routes redirect to
`/knowledge` via the `HIDDEN` list in `apps/web/next.config.ts`; mobile hides Approvals/commitments). Do
not delete that infrastructure; do not surface it.

The UI keeps the **Cyndra-replica layout** (a reference product the owner asked us to mirror
structurally), using **Breno's own colors only** (DESIGN.md tokens). See `docs/cyndra-reference/`.

## 2. Git state and rules for this push

| Branch | State |
|---|---|
| `cyndra-replica` | **All current work.** Pushed. This handoff is committed here. This is the source of truth. |
| `origin/main` | At `903d595`. It does **not** contain any of the work below (not even `bd14ca3`). Nothing has been merged to main. |
| `origin/feat/breno-ai-landing` | New branch from the owner (2026-10-08): adds a marketing site under `apps/landing/` (109 new files, no overlap with `cyndra-replica`). **Not merged — do not merge it without the owner asking.** |
| `origin/feat/arvix-landing` | Older landing branch. Not merged. |

- If anything ever conflicts with what is on `cyndra-replica`, **`cyndra-replica` wins** (owner's instruction).
- The GitHub repo moved to `https://github.com/Brainers-Labs/breno.git`; the local remote still points at
  the old URL (pushes redirect). Don't change git config unless the owner asks.
- Commit only when the owner asks (they have asked for phase commits throughout; keep doing one commit
  per verified phase and push to `cyndra-replica`). End commit messages with the attribution trailer
  your environment specifies.
- Never commit secrets. `.env`, `keys.md`, `apps/web/.env.local`, `infra/docker/nango/.env` are
  git-ignored; **never read `.env` or `keys.md`**. Only append new blank keys to `.env` with a heredoc after
  checking with `grep -q "^KEY="`.

## 3. Read these, in this order

1. `docs/mvp/feature-inventory-and-milestones.md` — **the plan of record**, with `docs/mvp/IMPLEMENTATION_GUIDE.md` (how to build phases 7–10). Honest status per feature,
   acceptance criteria for milestones M1–M10, the phase table and a progress log. Never mark a milestone
   done unless its acceptance criteria actually pass.
2. `AGENTS.md`, `DESIGN.md` — terminology and the only legal color tokens.
3. `docs/cyndra-reference/README.md` (+ `frames/`) — the layout spec and the "where Breno-only features go" map.
4. `docs/api/README.md` — the public API (tokens, scopes, examples).
5. `docs/audit/2026-09-24-breno-audit-and-plan.md` — the earlier audit (§1–§34) that preceded the pivot.
6. `docs/backlog.md`, `docs/adr/*` (ADR-010 spaces, 011 one-product model, 012 native mobile, 013 governed
   agents, 014 credits/coins, 016 temporal memory, 017 MCP gateway, 018 routines, 019 skills).
7. `Breno_AI_Master_Documentation/` — the owner's authoritative long-term direction.
8. Skim the code paths named in §6.

## 4. How we got here (timeline)

1. **Sept 2026 plan, phases 0–7** (on top of `bd14ca3`): security fixes, one-product model, governed
   agents + approvals, temporal memory, Nango + governed MCP gateway, routines, skills/Teach, push
   notifications, coin wallet (Stripe + Paystack), sensitivity labels + spaces UI.
2. **Color-system consolidation** (`3eba075`): `apps/web/tailwind.config.ts` and `globals.css` reduced to
   DESIGN.md tokens only; every page migrated. Status is conveyed by **icon + label, never hue** (owner's
   explicit choice). Two documented exceptions: categorical data-viz palettes
   (`components/charts/distribution-donut.tsx`, `components/ui/analysis-card.tsx`) and real third-party
   brand marks.
3. **Cyndra replica** (`1ce08db` … `253b270`): new app shell, primitives, onboarding modals and pages for
   agents/integrations/routines/workflows/skills/teach/artifacts/brands (now hidden).
4. **MVP pivot + audit** (`b1179af`): four parallel code audits produced the inventory doc.
5. **Phases 1–6 of the MVP plan — done, verified, pushed:**

| Commit | Phase | Highlights |
|---|---|---|
| `48369d7` | 1 Focus | MVP nav (New Chat, Knowledge, Sources, Memory, Connect AI, Export; More → Team, Audit, Usage, Billing, Settings, Spaces, Permissions, Provenance); hidden routes; built missing `/chat`, `/team`, `/audit`, `/analytics`, tabbed `/settings`, `/connect-ai`, `/export`; Memory tabs; positioning copy |
| `9ac69be` | 2 Stop the leaks | **One shared read rule** (`internal/governance/access`) everywhere; MCP tokens die with membership; workspace-scoped dedupe; RBAC + space checks on mutations; production fail-fast (RLS, non-superuser role, encryption key) |
| `79119e7` | 3 Reliable capture | Unicode filenames; PPTX/XLSX/CSV/HTML/audio/scanned-PDF; link content-type branching + URL normalisation; SKIP LOCKED ingestion jobs, worker pool, backoff, reaper; searchable even when enrichment fails; web voice/photo capture; extension screenshots; per-workspace Zoom; mobile captures into Knowledge |
| `4739b22` | 4 Knowledge model | Owners on every create path; private "Only me" items; rename/sensitivity/visibility; trash + 30-day restore + full purge (legal hold respected); note versions; one item page `/knowledge/:id` |
| `59ef99b`, `fb09a39` | 5 Provenance & sync | Item provenance in items and every citation; source edits → same item + version; source deletions → trash (never on partial listings); honest "ingests knowledge" catalog; reconnect same connection; durable fair Postgres sync queue; webhooks; metrics; load-test harness |
| `dc16456` | 6 MCP & API | Streamable HTTP MCP at `/mcp` with real tools (search/fetch/list/ask/export/capture); simulated tools deleted; OAuth 2.1 + DCR for Claude.ai/ChatGPT; personal tokens on a 15-operation REST API; OpenAPI schemas + drift tests; Go/TS SDKs |

Migrations now run through `094` (`migrations/postgres/`).

## 5. Product and engineering non-negotiables

- **Terminology:** Intelligence Layer / Organizational Memory Layer. Never "second brain", "AI assistant", "chatbot".
- **Colors:** only tokens in `apps/web/tailwind.config.ts` (DESIGN.md). No stock Tailwind palette classes,
  no new hex. Status by icon + label. Check with a grep sweep before committing (see §7).
- **Layout:** follow the Cyndra-replica structure (`components/shell/*`, `components/page/primitives.tsx`,
  `components/page/how-it-works.tsx`).
- **No fake functionality.** Every control works end to end or doesn't exist. No simulated data anywhere.
- **Authorization never depends on an LLM.** Every read goes through the shared read rule; every mutation
  through the write rule.
- **Hidden, not deleted:** keep agent/workflow/etc. infrastructure intact and tested.
- **`apps/mobile`** (Expo) is the owner's superseded WIP — never edit or delete it without asking.
- **Honesty about verification:** say exactly what was run and what wasn't (e.g. "no browser check").
  The owner pushes back hard on unverified claims.

## 6. Architecture you must understand

- **Monorepo:** `apps/api` (Go 1.26 modular monolith, chi; routes in `internal/bootstrap/bootstrap.go`,
  `internal/interfaces/http/knowledge_routes.go`), `apps/web` (Next.js 15 App Router; BFF routes in
  `app/api/**` using `backendUrl()` + `authHeaders()` from `lib/server/backend.ts`; pages are client
  components), `apps/ios` (SwiftUI, XcodeGen), `apps/android` (Kotlin/Compose), `apps/cli`,
  `apps/extension`, `packages/sdk-go`, `packages/sdk-ts`, `migrations/postgres`, `infra/` (docker, k8s,
  Grafana), `apps/landing` (only on `feat/breno-ai-landing`).
- **Read rule:** `internal/governance/access` — `DocReadPredicate` (spaces + sensitivity labels incl.
  role grants + private items readable only by `created_by`) and `Checker` (`ReadableDocs`,
  `ReadableEvidence`, `FilterMemory`, `AllowedSensitivities`, `ResolveRoles`) used by every retrieval arm,
  the graph arm, memory recall, citations, MCP, REST tokens, export, dedupe and the quiz. **Any new read
  path must use it; `TestReadSeamsApplyTheRule` guards the seams.**
- **Write rule:** `spaces.WriteRule` + `DocumentHandler.RequireDocAccess`
  (`internal/interfaces/http/document_access.go`); managers-only via `middleware.RequireManager`.
- **Item model:** documents carry owner, visibility, source type, file metadata, provenance
  (`connection_id`, `external_id`, source URL/author/timestamps), sensitivity, space; trash/purge in the
  lifecycle service; versions in `document_versions`.
- **Ingestion:** `document_ingestion_service.go`, `capture_service.go`, extractors in
  `internal/infrastructure/extractor`, jobs claimed with SKIP LOCKED by the AI worker pool
  (`ai_worker_service.go`, `ingestion_retry.go`).
- **Connectors:** native providers (`internal/connector/providers`, capabilities in
  `connector/domain/capability.go`) and Nango (`internal/integrations`, self-hosted Nango in
  `infra/docker/nango`). Sync runs on the durable queue (`connector/infrastructure/sync_queue.go`,
  `application/engine.go`, `worker_pool.go`, `scheduler/`); content enters via `ContentSink.IngestItem` /
  `ReconcileListing` (`application/provenance`).
- **MCP & API:** `internal/interfaces/mcp/**` (Streamable HTTP transport, signed session ids), tools in
  `mcp/tools`, data via `application/knowledgeapi`; OAuth server (`/oauth/*`, `/.well-known/*`);
  personal tokens `sirmx_mcp_*` in `platform/mcp_tokens.go`; REST token subset in
  `middleware.PublicAPIRoutes` (`internal/middleware/api_token.go`).
- **Billing:** coin wallet (`internal/billing`) behind narrow `Billing` interfaces wired with `Set*` setters.
- **OpenAPI:** `docs/openapi.yaml` and `apps/api/internal/apidocs/openapi.yaml` must be **byte-identical**
  (`TestEmbeddedSpecMatchesRepo`); public API drift tests in `internal/apidocs/public_api_test.go`.
- **Migrations** run automatically at API startup.

## 7. Verification standard (how every phase was closed)

- Go: `cd apps/api && CGO_ENABLED=0 go build ./... && CGO_ENABLED=0 go vet ./... && gofmt -l .` (must print nothing).
- **Exit codes:** never `cmd | head && echo OK` (the pipe hides failures). Use `cmd > /tmp/x.log 2>&1; echo EXIT=$?`.
- Integration tests need a throwaway Postgres (dev cluster on `localhost:5433`, user/pass `postgres`):
  ```bash
  export PGPASSWORD=postgres; DB=verify_$(date +%s)
  psql -h localhost -p 5433 -U postgres -qc "CREATE DATABASE $DB"
  for f in $(ls migrations/postgres/*.sql | sort); do psql -h localhost -p 5433 -U postgres -d $DB -v ON_ERROR_STOP=1 -q -1 -f "$f" >/dev/null || break; done
  (cd apps/api && TEST_PG_DSN="postgres://postgres:postgres@localhost:5433/$DB?sslmode=disable" CGO_ENABLED=0 go test ./... -count=1)
  psql -h localhost -p 5433 -U postgres -qc "DROP DATABASE $DB"
  ```
  `go test ./...` runs packages **in parallel against one shared DB** — run the full suite **twice** on
  fresh DBs before trusting green (one queue test was flaky until fixed). Expect 98 packages ok today.
- Security rules get a **mutation check**: disable the rule, confirm the test fails, restore it.
- Web: `cd apps/web && npx tsc --noEmit && npm run build`; stock-color sweep:
  `grep -rEc "\b(bg|text|border|ring)-(slate|gray|zinc|red|green|blue|indigo|amber|violet|purple|rose)-[0-9]+" app components` → 0.
- iOS: `cd apps/ios && xcodegen generate && xcodebuild test -scheme Breno -destination "id=<simulator>" -only-testing:BrenoTests` (24 tests).
- Android: `JAVA_HOME="/Applications/Android Studio.app/Contents/jbr/Contents/Home" ./gradlew assembleDebug testDebugUnitTest` (40 tests). Gotcha: with this app's JSON naming strategy `@SerialName` is still transformed — use `@JsonNames` for literal camelCase Go keys.
- SDKs: `packages/sdk-ts`: `npm test`; `packages/sdk-go`: `go test ./...`. CLI: `apps/cli` build + test.
- **Live checks:** build the API (`go build -o /tmp/breno ./cmd/server`) and run it on a spare port
  (e.g. `APP_PORT=8094`, `DB_PORT=5433`, `DB_NAME=company_brain_dev`, `REDIS_PORT=6380`, a ≥32-char
  `JWT_SECRET`, `GEMINI_API_KEY=dummy`). Port 8080 is often taken by the owner's other project
  (`ischool`) — don't kill it. The `cb-backend` docker container runs `go run` on the mounted repo;
  `docker restart cb-backend` picks up new code. Dev login (seed, dev-only): `admin@company-brain.dev` /
  `password123`. The dev DB `company_brain_dev` is fair game for tests; clean up what you create.
- **Browser:** the Claude-in-Chrome extension has never been connected in these sessions, so **no pixel-level
  UI check has been done**. If it is available to you, walk every page in light and dark mode. If not, say so.
- Subagents often die on usage rate limits — resume them with a "continue where you left off" message and
  ask them to commit/verify in small steps.

## 8. Known open issues (carry these forward honestly)

Retrieval / API
- Keyword arm is one `ILIKE` on the whole query; filters apply after top-K, so filtered searches can be thin (Phase 8).
- REST `/search/query` results have no document title (MCP `search` does).
- Reopened chat conversations show answers without citation badges (endpoint returns no evidence).

Sources / sync
- Nango reconnect and OAuth connectors (Claude.ai/ChatGPT) are untested against live services (need a public https deployment, OAuth apps in Nango). ChatGPT might omit the OAuth `resource` parameter — we require it.
- Slack/Teams messages are per-sync digests (single deleted message can't be removed); no deletion signal for Slack, Teams, Linear, GitLab, Asana, ClickUp, HubSpot, Salesforce.
- Full listings are capped per provider; beyond the cap, deletions aren't propagated. Drive can lose files sharing a modified time at a page boundary.
- Native OAuth reconnect picks the first connector of a provider when several exist.
- Concurrency caps exist but no per-provider requests-per-minute budgets; webhook route rate limit (120/min/IP) may throttle busy Slack workspaces.
- Full 1,000-connection hourly acceptance run through a real Nango proxy + DB CPU measurement not done (harness: `apps/api/cmd/loadtest`).

Knowledge model / lifecycle
- Entities/relationships accumulate across pipeline re-runs of the same item.
- No "delete permanently now"; purge only via the daily hygiene sweep (not leader-gated; a second replica skips safely).
- `GraphSearch` agent tool (hidden) isn't filtered per document.
- Mobile: no "Only me" option, no item detail screen, no share extension/intent.

Security / production readiness (Phase 10)
- 59 tenant tables still lack forced RLS; tests run as superuser.
- Backups (`infra/k8s/cronjob-backup.yaml`) write to an emptyDir and fail on forced-RLS tables; no restore drill.
- Migrations run at API start without an advisory lock; app role can't run DDL in k8s.
- OpenTelemetry traces not started; 23 of 24 Playwright specs are mocked.

Product decisions recorded
- Extension capture is not gated by the `augmented_browsing` flag (only the passive banner is). Owner can change.
- "Only me" visibility is owner-only; admins can't make someone else's item private.
- OAuth-minted tokens are MCP-audience only (refused on REST).

## 9. Remaining roadmap (phases 7–10)

See the phase table and acceptance criteria in `docs/mvp/feature-inventory-and-milestones.md`, and the step-by-step build plan for each remaining phase (workstreams, files, data formats, APIs, tests, acceptance runs) in **`docs/mvp/IMPLEMENTATION_GUIDE.md`**. Summary:

**Phase 7 — Portability (M7, M8).**
- 7A Export: async export jobs; versioned `bundle.json` + Markdown with front matter (id, tags,
  collections, sensitivity, visibility, space, owner, provenance) + original files + memory + decisions +
  entity graph + checksummed manifest; members export their own knowledge, admins the workspace; read rule +
  audit; expiring download; self-service "Download my data" (today admin-gated and knowledge-less, in
  `internal/compliance/dsr.go`); update `/export`.
- 7B Import (after 7A fixes the format): Breno ZIP round-trip restoring metadata with no duplicates on
  re-import; Obsidian/Markdown vault (front matter → tags/dates, wikilinks); Notion export zip; round-trip
  test A → B.
- 7C Deletion: self-service account deletion (today `EraseUser` only anonymises), complete workspace purge
  (non-cascading `users.active_org_id` FK, 44 org tables without FK, Neo4j, object storage), deletion
  receipt, a test asserting zero rows/objects remain.

**Phase 8 — Retrieval quality (M6):** `tsvector` keyword arm, filters applied in retrieval, titles in REST
search, ≥50-question golden set + faithfulness metric gated in CI.

**Phase 9 — Scale (M9):** Nango HA + auth webhooks, per-provider rate budgets, run the full 1,000-connection
acceptance test, dashboards.

**Phase 10 — Production readiness (M8, M10):** RLS on every tenant table (+ `pg_class` test), CI as
non-superuser, unmocked e2e (upload → ask with citation → export), durable backups + restore drill,
migration job with advisory lock, OpenTelemetry.

## 10. Your first task: revise the engineering principles

The written principles lag far behind how the codebase is actually built. Revise them (and any related
files) so a new contributor — human or agent — learns the real rules from the repo:

- `AGENTS.md` — currently only terminology + palette. Extend it with the MVP scope, hidden-not-deleted
  rule, the read/write rules, verification standard (§7), OpenAPI dual-copy rule, migration rules,
  "no fake functionality", "status by icon + label", secrets rules, `apps/mobile` rule, commit conventions.
- `CONTRIBUTING.md` — still titled "Contributing to sirmX"; bring branding, branching, commits, testing
  and review rules up to date.
- `README.md`, `docs/DEVELOPMENT.md` — setup, run, test (incl. throwaway-DB loop, ports, dev login).
- `docs/Company_Brain_Engineering_Standards.txt` (+ `.docx`) — old "Company Brain" era; supersede it with
  a current `docs/ENGINEERING_PRINCIPLES.md` (or update and rename) and point other docs at it.
- `Breno_AI_Master_Documentation/13_ENGINEERING_EXECUTION.md` — reconcile with what was actually built;
  don't contradict the owner's direction, flag differences instead of silently rewriting vision.
- `docs/MASTER_PLAN.md`, `docs/backlog.md`, `docs/CAPABILITIES.md` — align with the MVP inventory (or mark
  superseded and link to it).
- `DESIGN.md` — keep the palette as the owner defined it; you may add component/usage rules (status by
  icon + label, data-viz exception) but don't change colors without asking.

Keep edits factual and grounded in the code. Commit them as their own commit, verify nothing else broke,
push to `cyndra-replica`. Then continue with Phase 7.

## 11. Working with the owner

- The owner is the product owner and makes product calls quickly ("get it done", "continue"). Execute in
  phases; report each phase concisely with what was verified and what wasn't.
- Ask only for genuine product decisions (offer 2–3 concrete options with a recommendation).
- Research before recommending on market/pricing questions.
- They watch for overclaiming; precise evidence (test names, counts, commit hashes) builds trust.
