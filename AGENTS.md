# AGENTS.md

Operational briefing for AI agents (and humans) working in this repository. Read this
first, then follow the pointers. The full rules live in
[`docs/ENGINEERING_PRINCIPLES.md`](docs/ENGINEERING_PRINCIPLES.md) — this file is the
short version, and it is deliberately not a summary of everything.

## 1. What this is

**Breno is a Company Operating System — an Intelligence Layer / Organizational Memory
Layer.** It connects to the company's tools, understands its people, knowledge, customers
and decisions, and runs a governed AI workforce ("employees") that acts with permission.

Never call it a "second brain", an "AI assistant" or a "chatbot", in any artifact.

**2026-11-15 — the MVP scope was superseded.** The owner moved Breno from Knowledge
Preservation & Portability to the Company OS. The new plan of record is
[`docs/product/COMPANY_OS_SCOPE.md`](docs/product/COMPANY_OS_SCOPE.md); the decision
record is [`docs/product/DECISIONS-2026-11-15.md`](docs/product/DECISIONS-2026-11-15.md).
The old [`docs/mvp/feature-inventory-and-milestones.md`](docs/mvp/feature-inventory-and-milestones.md)
is historical: keep it for the audit trail, do not use it to decide scope.

## 2. Scope: surfaced in stages

The 2026-11-15 decision ends the "hidden" policy. Agents (employees), routines, workflows,
approvals, skills, Teach Breno, artifacts, brands, business brains, commitments, actions,
plugins and event triggers are **part of the product**. They ship behind the `company_os`
feature flag and are surfaced one surface at a time; until a surface passes its C-phase
acceptance criteria it stays behind the flag. They remain maintained, tested infrastructure.

**Do not delete that infrastructure. Do not surface a surface before its phase gate.**

## 3. Non-negotiables

- **No fake functionality.** Every control works end to end or does not exist. No simulated
  data, no stubbed services presented as real. A missing credential means an honest no-op
  or refusal, never a plausible fake success.
- **Critical actions always require human approval.** Money, HR records, contracts and
  production changes need two people; code changes need a pull request and human review.
  A coding employee never merges, deploys or holds production secrets. See
  [`docs/product/DECISIONS-2026-11-15.md`](docs/product/DECISIONS-2026-11-15.md) D2 and D12.
- **Every read path uses the shared read rule** (`apps/api/internal/governance/access`).
  Every mutation uses the write rule (`internal/application/spaces/access.go` +
  `internal/interfaces/http/document_access.go`). Authorization never depends on an LLM.
- **Colour: `DESIGN.md` tokens only.** No stock Tailwind palette classes, no new hex.
- **Status is conveyed by icon + label, never by hue** (two documented exceptions: data-viz
  palettes and real third-party brand marks).
- **`docs/openapi.yaml` and `apps/api/internal/apidocs/openapi.yaml` must be byte-identical**
  — `TestEmbeddedSpecMatchesRepo` fails the build otherwise. Edit one, copy to the other.
- **Migrations:** `migrations/postgres`, next free number is one past the highest file —
  the tree is at **`114`** (next `115`); re-check right before creating one. They run at API
  startup, so they must be safe on existing data.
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
2. [`docs/product/COMPANY_OS_SCOPE.md`](docs/product/COMPANY_OS_SCOPE.md) — the plan of record.
3. [`docs/product/DECISIONS-2026-11-15.md`](docs/product/DECISIONS-2026-11-15.md) — scope, approvals, pricing, licensing, harness gate.
4. [`docs/product/HARNESS-DSH-EVALUATION-2026-11-15.md`](docs/product/HARNESS-DSH-EVALUATION-2026-11-15.md) — why DSH is the kernel and where its limits are.
5. [`docs/product/HARNESS-BOILERPLATE-OPTIONS.md`](docs/product/HARNESS-BOILERPLATE-OPTIONS.md) — OpenCode/OpenHands/Goose and the fork decision.
6. [`docs/product/DSH-RUNTIME-RISKS.md`](docs/product/DSH-RUNTIME-RISKS.md) — runtime risks and upgrade gate.
7. [`docs/product/C0-IMPLEMENTATION-PLAN.md`](docs/product/C0-IMPLEMENTATION-PLAN.md) — what to build first.
8. [`docs/product/SESSION-HANDOFF-2026-11-15.md`](docs/product/SESSION-HANDOFF-2026-11-15.md) — what was decided/verified on 2026-11-15.
9. [`docs/product/SESSION-HANDOFF-2026-11-16.md`](docs/product/SESSION-HANDOFF-2026-11-16.md) — C0 implementation state on 2026-11-16.
10. [`docs/ENGINEERING_PRINCIPLES.md`](docs/ENGINEERING_PRINCIPLES.md) — the rules.
11. [`DESIGN.md`](DESIGN.md) and [`docs/cyndra-reference/README.md`](docs/cyndra-reference/README.md) — colour and layout.
12. [`docs/api/README.md`](docs/api/README.md) — the public API.
13. [`docs/mvp/feature-inventory-and-milestones.md`](docs/mvp/feature-inventory-and-milestones.md) — historical MVP audit, not current scope.

## 7. Design system

[`DESIGN.md`](DESIGN.md) is the only legal source of colour. The palette distribution rule
is 70% neutral / 20% structural and atmosphere / 10% accent. Tokens are declared in
`apps/web/tailwind.config.ts` and must be used by name.

Sweep before committing:

```bash
cd apps/web && grep -rEc "\b(bg|text|border|ring)-(slate|gray|zinc|red|green|blue|indigo|amber|violet|purple|rose)-[0-9]+" app components   # must print 0
```
