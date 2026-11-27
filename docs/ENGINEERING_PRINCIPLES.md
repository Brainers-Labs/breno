# Breno — Engineering Principles

**Status: canonical.** This document is the single source of truth for how work is built,
verified and shipped in this repository. It supersedes
`docs/Company_Brain_Engineering_Standards.txt` (and its `.docx` twin), which describe an
earlier "Company Brain" era and are kept only for history. Where any other document
disagrees with this one, this one wins — except for `DESIGN.md` on colour, and the
product owner on product scope.

> **Scope update, 2026-11-15.** The owner moved Breno from the Knowledge Preservation MVP
> to the **Company OS**. The engineering rules in this document still apply. The current
> product scope is [`product/COMPANY_OS_SCOPE.md`](product/COMPANY_OS_SCOPE.md); the
> decisions are in [`product/DECISIONS-2026-11-15.md`](product/DECISIONS-2026-11-15.md).
> The MVP is now the memory substrate, not the product definition.

It is written for both human contributors and AI agents. If you are an agent starting a
session, read `AGENTS.md` first; it is the short operational briefing that points here.

---

## 1. What Breno is

Breno is an **Intelligence Layer / Organizational Memory Layer**.

**Never** call it a "second brain", an "AI assistant" or a "chatbot" — in code, comments,
commit messages, UI copy or documentation. These are not stylistic preferences; the
product's positioning depends on the distinction.

The long-term vision is a persistent intelligence layer that preserves what matters,
understands context over time and turns it into action.

### The MVP (now the memory substrate)

On **2026-10-06 the product owner narrowed the MVP to one promise:**

> **Knowledge Preservation & Portability — "Your knowledge stays with you."**

Users capture, preserve, organize, retrieve, understand, export and carry their knowledge
across tools. That capability is now the memory substrate of the **Company OS**, which is
the current product: a governed AI workforce that understands the company and acts with
permission. The plan of record is
[`product/COMPANY_OS_SCOPE.md`](product/COMPANY_OS_SCOPE.md). Read it before starting
product work, and never mark a milestone done unless its acceptance criteria actually pass.

---

## 2. Scope: surfaced in stages

The 2026-11-15 decision ends the "hidden" policy. Agents (employees), routines, workflows
and approvals, skills and Teach Breno, artifacts, brand profiles, business brains,
commitments and proactive briefings, action drafting, plugins and event triggers are **part
of the product.** They ship behind the `company_os` feature flag and are surfaced one
surface at a time as their phase acceptance criteria pass.

Until a surface passes its gate, the old redirects in `apps/web/next.config.ts` keep it out
of the default navigation. **Do not delete that infrastructure. Do not surface a surface
before its gate.** The code is maintained and tested, not dead; exposing a stage is a
product decision with acceptance criteria, not a config flip.

---

## 3. No fake functionality

**Every control works end to end or it does not exist.** No simulated data, no stubbed
services, no placeholder endpoints presented as real.

CI enforces part of this with the **Simulated Capability Gate**
(`.github/workflows/ci.yml`), which fails the build when markers of stubbed security
controls appear in non-test Go code. That gate is a backstop, not the rule — the rule
applies to everything.

If a feature depends on a credential the owner has not supplied, the correct behaviour is
a documented, honest no-op or refusal (a logged skip, a 503 with a clear reason) — never a
plausible-looking fake success.

---

## 4. Design system

**`DESIGN.md` is the only legal source of colour.** The palette is the owner's and is not
changed without asking.

- Only the tokens declared in `apps/web/tailwind.config.ts` may be used. **No stock
  Tailwind palette classes** (`bg-slate-500`, `text-red-600`, …), **no new hex values**.
- **Status is conveyed by icon + label, never by hue.** This is an explicit owner choice:
  a state must remain legible to someone who cannot distinguish the colours.
- **Two documented exceptions** to the no-hue rule: categorical data-visualisation palettes
  (`apps/web/components/charts/distribution-donut.tsx`,
  `apps/web/components/ui/analysis-card.tsx`) and real third-party brand marks.
- Layout follows the **Cyndra-replica structure** — `apps/web/components/shell/*`,
  `apps/web/components/page/primitives.tsx`,
  `apps/web/components/page/how-it-works.tsx`. The specification and the
  "where Breno-only features go" map live in `docs/cyndra-reference/README.md`.

Verify before committing:

```bash
cd apps/web && grep -rEc "\b(bg|text|border|ring)-(slate|gray|zinc|red|green|blue|indigo|amber|violet|purple|rose)-[0-9]+" app components   # must print 0
```

---

## 5. Architecture

A **modular monolith**, not microservices. `Breno_AI_Master_Documentation/13_ENGINEERING_EXECUTION.md`
sketches a `services/` split; the code deliberately did not take it, and that document now
records the difference rather than the aspiration (§9 principle: do not prematurely split
every capability into a microservice).

| Layer | Where |
|---|---|
| API | `apps/api` — Go 1.25, chi. Routes in `internal/bootstrap/bootstrap.go`, `internal/interfaces/http/knowledge_routes.go` |
| Web | `apps/web` — Next.js 15 App Router. BFF routes in `app/api/**` via `backendUrl()` + `authHeaders()` from `lib/server/backend.ts`; pages are client components |
| Native | `apps/ios` (SwiftUI, XcodeGen), `apps/android` (Kotlin/Compose) |
| Clients | `apps/cli`, `apps/extension` |
| SDKs | `packages/sdk-go`, `packages/sdk-ts` |
| Schema | `migrations/postgres` |
| Infra | `infra/` (docker, k8s, Grafana) |

### The seams that matter

- **Read rule** — `apps/api/internal/governance/access` (`access.go`, `checker.go`).
  `DocReadPredicate` (spaces + sensitivity labels including role grants; private items
  readable only by `created_by`) and `Checker` (`ReadableDocs`, `ReadableEvidence`,
  `FilterMemory`, `AllowedSensitivities`, `ResolveRoles`). Used by every retrieval arm, the
  graph arm, memory recall, citations, MCP, REST tokens, export, dedupe and the quiz.
- **Write rule** — `apps/api/internal/application/spaces/access.go` (`WriteRule`) plus
  `DocumentHandler.RequireDocAccess` in `apps/api/internal/interfaces/http/document_access.go`;
  managers-only paths via `middleware.RequireManager`.
- **Item model** — documents carry owner, visibility, source type, file metadata,
  provenance (`connection_id`, `external_id`, source URL/author/timestamps), sensitivity and
  space. Trash/purge live in the lifecycle service; versions in `document_versions`.
- **Ingestion** — `document_ingestion_service.go`, `capture_service.go`, extractors in
  `internal/infrastructure/extractor`; jobs claimed with `SKIP LOCKED` by the AI worker pool
  (`ai_worker_service.go`, `ingestion_retry.go`).
- **Connectors** — native providers (`internal/connector/providers`, capabilities in
  `internal/connector/domain/capability.go`) and Nango (`internal/integrations`, self-hosted
  under `infra/docker/nango`). Sync runs on the durable queue
  (`internal/connector/infrastructure/sync_queue.go`, `application/engine.go`,
  `worker_pool.go`, `scheduler/`); content enters via `ContentSink.IngestItem` /
  `ReconcileListing`.
- **MCP & API** — `internal/interfaces/mcp/**` (Streamable HTTP, signed session ids), tools
  in `mcp/tools`, data via `internal/application/knowledgeapi`; OAuth server under `/oauth/*`
  and `/.well-known/*`; personal tokens prefixed `sirmx_mcp_*`
  (`internal/application/platform/mcp_tokens.go`); the REST token subset is registered by
  `middleware.PublicAPIRoutes` (`internal/middleware/api_token.go`).

---

## 6. Authorization

**Authorization never depends on an LLM.**

- **Every read path goes through the shared read rule.** A new read path that queries
  documents, evidence, memory or the graph without it is a bug, not an optimisation.
  `TestReadSeamsApplyTheRule` guards the known seams — add new ones to the list.
- **Every mutation goes through the write rule** and, where relevant, a role and space
  check.
- **Security rules are proven by mutation check:** disable the rule, confirm its test fails,
  restore it. A rule whose test still passes when the rule is removed is not tested.

---

## 7. Data and contracts

### Migrations

- Live in `migrations/postgres`, numbered sequentially. **The next free number is `102`** (re-check the directory; this number goes stale).
- Check the highest number immediately before creating one — parallel work collides.
- They run automatically at API startup (`internal/infrastructure/database/postgres/migrations.go`),
  so they must be safe on existing data and re-runnable where reasonable (`IF NOT EXISTS`,
  guarded backfills). Phase 10 moves this to a privileged job with an advisory lock; until
  then, assume they run on every boot.
- Never change a production schema by hand.

### OpenAPI

`docs/openapi.yaml` and `apps/api/internal/apidocs/openapi.yaml` **must be byte-identical**
(the second is the copy embedded in the binary). `TestEmbeddedSpecMatchesRepo`
(`internal/apidocs/embed_test.go`) fails the build if they drift. Public-API drift tests live
in `internal/apidocs/public_api_test.go`. Edit one, copy it to the other, in the same commit.

---

## 8. Verification standard

This is how every phase has been closed. **Say exactly what was run and what was not** —
"no browser check" is a better report than an implied one.

### Go

```bash
cd apps/api && CGO_ENABLED=0 go build ./... && CGO_ENABLED=0 go vet ./... && gofmt -l .
```

`gofmt -l .` must print nothing. CI checks formatting over `apps/api` and `apps/cli`.

### Exit codes

**Never** `cmd | head && echo OK` — the pipe hides the failure. Use:

```bash
cmd > /tmp/x.log 2>&1; echo EXIT=$?
```

### Integration tests

They need a throwaway Postgres and **skip silently without `TEST_PG_DSN`** — a bare local
run can report a clean "ok" over tests that never executed. The dev cluster is on
`localhost:5433`:

```bash
export PGPASSWORD=postgres; DB=verify_$(date +%s)
psql -h localhost -p 5433 -U postgres -qc "CREATE DATABASE $DB"
for f in $(ls migrations/postgres/*.sql | sort); do
  psql -h localhost -p 5433 -U postgres -d $DB -v ON_ERROR_STOP=1 -q -1 -f "$f" >/dev/null || break
done
(cd apps/api && TEST_PG_DSN="postgres://postgres:postgres@localhost:5433/$DB?sslmode=disable" \
  CGO_ENABLED=0 go test ./... -count=1)
psql -h localhost -p 5433 -U postgres -qc "DROP DATABASE $DB"
```

`go test ./...` runs packages **in parallel against one shared database**. Run the full
suite **twice on fresh databases** before trusting green — one queue test was flaky until
fixed. Expect **98 packages ok** at the time of writing.

### Web

```bash
cd apps/web && npx tsc --noEmit && npm run build
```

Stock-colour sweep as in §4 must print 0.

### Clients and SDKs

| Target | Command | Expected |
|---|---|---|
| iOS | `cd apps/ios && xcodegen generate && xcodebuild test -scheme Breno -destination "id=<simulator>" -only-testing:BrenoTests` | 24 tests |
| Android | `JAVA_HOME="…/Android Studio.app/Contents/jbr/Contents/Home" ./gradlew assembleDebug testDebugUnitTest` | 40 tests |
| TS SDK | `cd packages/sdk-ts && npm test` | — |
| Go SDK | `cd packages/sdk-go && go test ./...` | — |

Android gotcha: with this app's JSON naming strategy `@SerialName` is still transformed —
use `@JsonNames` for literal camelCase Go keys.

### Live checks

Build and run the API on a spare port against the dev database:

```
APP_PORT=8094  DB_PORT=5433  DB_NAME=company_brain_dev  REDIS_PORT=6380
JWT_SECRET=<≥32 chars>  GEMINI_API_KEY=dummy
```

Dev login (seeded, dev-only): **`admin@company-brain.dev` / `password123`**. The dev
database `company_brain_dev` is fair game — clean up what you create.

### What CI runs

`.github/workflows/ci.yml`: gitleaks secret scan → gofmt, simulated-capability gate,
`go vet`, build, apply migrations, `go test -race ./...` → Go SDK build+test →
`tsc --noEmit` + `npm run build` → Playwright e2e smoke → production image builds →
kubeconform + TLS-usage lint + `promtool check rules` → k6 script validation, `shellcheck`,
and `scripts/docs-lint.sh` (which fails the build if any `docs/CAPABILITIES.md` row points
at a test that no longer exists).

CI triggers on `main`. Feature work lives on `cyndra-replica`, so **a green CI badge is not
evidence that the current work passes** — run the gates yourself.

---

## 9. Secrets

- **Never commit secrets.** `.env`, `keys.md`, `apps/web/.env.local` and
  `infra/docker/nango/.env` are git-ignored.
- **Never read `.env` or `keys.md`** — not to "check" a value, not to debug.
- To add a key: check first, then append a blank key with a heredoc.

```bash
grep -q "^MY_KEY=" .env || cat >> .env <<'EOF'
MY_KEY=
EOF
```

- gitleaks runs in CI and fails the build on any detected secret.

---

## 10. Things you must not touch

- **`apps/mobile`** (Expo) is the owner's superseded WIP. Never edit or delete it without
  asking.
- **Port 8080** is often occupied by the owner's other project (`ischool`). Do not kill it;
  pick a spare port.
- **`cyndra-replica` wins.** If anything conflicts with what is on that branch, it is the
  source of truth.
- Do not change git config (the remote URL redirects to the current repository).

---

## 11. Commits and branches

- Conventional commits: `feat(scope): …`, `fix(scope): …`, `chore(scope): …`,
  `docs(scope): …`. No generic messages.
- **One commit per verified phase**, pushed to `main`, with a body listing what
  changed.
- Commit only when the owner asks.
- End commit messages with the attribution trailer the environment specifies.

---

## 12. Where the truth lives

| Question | Document |
|---|---|
| What are we building, and how far along? | `docs/product/COMPANY_OS_SCOPE.md` |
| What did we decide, and why? | `docs/product/DECISIONS-2026-11-15.md` |
| What are the engineering rules? | **this document** |
| What colour may I use? | `DESIGN.md` |
| How is the UI structured? | `docs/cyndra-reference/README.md` |
| What does the public API look like? | `docs/api/README.md`, `docs/openapi.yaml` |
| Which capabilities are test-backed? | `docs/CAPABILITIES.md` |
| Deferred work and why | `docs/backlog.md` |
| Why was it built this way? | `docs/adr/*` |
| Historical MVP audit and implementation guide | `docs/mvp/*` (not current scope) |
