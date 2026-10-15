# AGENTS.md

Operational briefing for AI agents (and humans) working in this repository. Read this
first, then follow the pointers. The full rules live in
[`docs/ENGINEERING_PRINCIPLES.md`](docs/ENGINEERING_PRINCIPLES.md) — this file is the
short version, and it is deliberately not a summary of everything.

## 1. What this is

**Breno — an Intelligence Layer / Organizational Memory Layer.**

Never call it a "second brain", an "AI assistant" or a "chatbot", in any artifact.

The MVP promise, set by the owner on 2026-10-06: **Knowledge Preservation & Portability —
"Your knowledge stays with you."** Capture, preserve, organize, retrieve, understand,
export and carry knowledge across tools, targeting **1,000 connected sources**.

**The plan of record is [`docs/mvp/feature-inventory-and-milestones.md`](docs/mvp/feature-inventory-and-milestones.md).**
Read it before doing phase work. Never mark a milestone done unless its acceptance criteria
actually pass.

## 2. Scope: hidden, not deleted

Agents, routines, workflows, skills, Teach Breno, artifacts, brands, business brains,
commitments, action drafting, plugins and event triggers are **built, tested and hidden**.
Their routes redirect to `/knowledge` via the `HIDDEN` list in `apps/web/next.config.ts`.

**Do not delete that infrastructure. Do not surface it.**

## 3. Non-negotiables

- **No fake functionality.** Every control works end to end or does not exist. No simulated
  data, no stubbed services presented as real. A missing credential means an honest no-op
  or refusal, never a plausible fake success.
- **Every read path uses the shared read rule** (`apps/api/internal/governance/access`).
  Every mutation uses the write rule (`internal/application/spaces/access.go` +
  `internal/interfaces/http/document_access.go`). Authorization never depends on an LLM.
- **Colour: `DESIGN.md` tokens only.** No stock Tailwind palette classes, no new hex.
- **Status is conveyed by icon + label, never by hue** (two documented exceptions: data-viz
  palettes and real third-party brand marks).
- **`docs/openapi.yaml` and `apps/api/internal/apidocs/openapi.yaml` must be byte-identical**
  — `TestEmbeddedSpecMatchesRepo` fails the build otherwise. Edit one, copy to the other.
- **Migrations:** `migrations/postgres`, next free number **`103`** — re-check the highest
  number right before creating one (this line said `095` while the directory was already at
  `100`, so treat it as a hint, not a fact). They run at API startup, so they must be safe
  on existing data.
- **Never read `.env` or `keys.md`.** Never commit secrets. Verify with gitleaks in CI. (2026-10-15: the owner allowed `keys.md` for live tests; use a value only through the environment and never print the file, it holds other secrets.)
- **Every environment variable the code reads is listed** in `infra/deploy/.env.example` (production), `.env.example` (local) and, for the frontends, `apps/*/.env.example`. Add it in the same change.
- **`apps/mobile`** (Expo) is the owner's superseded WIP — never edit or delete it without
  asking.
- **Port 8080** is often taken by the owner's other project (`ischool`). Do not kill it.
- **`main` is the source of truth.** If anything conflicts with it, it wins. (Until
  2026-10-12 this line named `cyndra-replica`; that branch was merged into `main` and
  deleted, locally and on the remote.)

## 4. Verification — say what you ran, and what you did not

```bash
cd apps/api && CGO_ENABLED=0 go build ./... && CGO_ENABLED=0 go vet ./... && gofmt -l .   # gofmt must print nothing
cd apps/web && npx tsc --noEmit && npm run build
```

- **Never** `cmd | head && echo OK` — the pipe hides failures. Use
  `cmd > /tmp/x.log 2>&1; echo EXIT=$?`.
- Integration tests need a **throwaway Postgres on `localhost:5433`** and **skip silently
  without `TEST_PG_DSN`**. Run the full suite **twice on fresh databases** before trusting
  green. Expect **107 packages ok** (this line said `105`; re-count rather than trust it).
- **`-race` does not run unless you ask for it.** `go.sh` defaults `CGO_ENABLED=0` and the
  race detector needs cgo, so `go.sh test ./...` passes while `ci.yml`'s `go test -race
  ./...` fails — which is how a data race in a test double reached `main`. Export
  `CGO_ENABLED=1` to run what CI runs.
- **Mutation-check every security rule you add:** remove it, confirm the test fails, restore.
- Dev login (seeded, dev-only): `admin@company-brain.dev` / `password123`.
- The full standard, including live checks and client/SDK gates, is
  [`docs/ENGINEERING_PRINCIPLES.md`](docs/ENGINEERING_PRINCIPLES.md) §8.

**Be honest about coverage.** The owner watches for overclaiming — "no browser check was
run" is worth more than an implied one.

## 5. Commits

Conventional commits (`feat(scope): …`, `docs(scope): …`), **one commit per verified phase**,
pushed to `main`, with a body listing what changed. Commit only when the owner
asks.

## 6. Reading order for a new session

1. This file.
2. [`docs/mvp/feature-inventory-and-milestones.md`](docs/mvp/feature-inventory-and-milestones.md) — the plan of record.
3. [`docs/ENGINEERING_PRINCIPLES.md`](docs/ENGINEERING_PRINCIPLES.md) — the rules.
4. [`DESIGN.md`](DESIGN.md) and [`docs/cyndra-reference/README.md`](docs/cyndra-reference/README.md) — colour and layout.
5. [`docs/api/README.md`](docs/api/README.md) — the public API.

## 7. Design system

[`DESIGN.md`](DESIGN.md) is the only legal source of colour. The palette distribution rule
is 70% neutral / 20% structural and atmosphere / 10% accent. Tokens are declared in
`apps/web/tailwind.config.ts` and must be used by name.

Sweep before committing:

```bash
cd apps/web && grep -rEc "\b(bg|text|border|ring)-(slate|gray|zinc|red|green|blue|indigo|amber|violet|purple|rose)-[0-9]+" app components   # must print 0
```
