# Contributing to Breno

Breno is an **Intelligence Layer / Organizational Memory Layer**. Before contributing,
read [`docs/ENGINEERING_PRINCIPLES.md`](docs/ENGINEERING_PRINCIPLES.md) — it is the
canonical rulebook, and this document does not repeat it. [`AGENTS.md`](AGENTS.md) is the
short operational briefing.

> **A note on history:** this file used to be titled "Contributing to sirmX" and described a
> seven-day hackathon cycle with gates that were never wired up. It has been rewritten to
> describe what the repository actually enforces. Where this file and
> `docs/ENGINEERING_PRINCIPLES.md` disagree, the latter wins.

---

## 1. Getting set up

See [`README.md`](README.md) for the quick start and
[`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) for the full developer manual — prerequisites,
services, ports, the throwaway-database test loop and the dev login.

---

## 2. Branching and commits

All current work lives on **`cyndra-replica`**, which is the source of truth. If anything
conflicts with what is on that branch, it wins.

- Branch names use a task prefix: `feat/…`, `fix/…`, `chore/…`.
- **Conventional commits**, scoped to the area touched:

  ```
  feat(api): add async export jobs
  fix(web): restore missing page header on /knowledge/:id
  docs(principles): record the read-rule seams
  chore(ci): pin the gitleaks CLI version
  ```

- **One commit per verified phase**, with a body listing what changed.
- Commit only when the owner asks.
- End commit messages with the attribution trailer the environment specifies.

---

## 3. Definition of done

A change is done when **all of the following are true**, and you can say which of them you
actually ran:

| Gate | Command | Pass condition |
|---|---|---|
| Go format | `gofmt -l apps/api apps/cli` | prints nothing |
| Go vet | `cd apps/api && go vet ./...` | clean |
| Go build | `cd apps/api && CGO_ENABLED=0 go build ./...` | clean |
| Go tests | full suite with `TEST_PG_DSN` set, **twice on fresh DBs** | 98 packages ok |
| Web types | `cd apps/web && npx tsc --noEmit` | clean |
| Web build | `cd apps/web && npm run build` | clean |
| Colour tokens | stock-colour sweep (§4 of the principles) | prints 0 |
| Contracts | `docs/openapi.yaml` ≡ `apps/api/internal/apidocs/openapi.yaml` | byte-identical |
| Security rules | mutation check — remove the rule, confirm the test fails, restore | fails as expected |

CI (`.github/workflows/ci.yml`) runs gitleaks, gofmt, a simulated-capability gate, vet,
build, migrations, `go test -race ./...`, the Go SDK tests, `tsc` + `next build`, Playwright
e2e smoke, production image builds, kubeconform and TLS lint, `promtool`, `shellcheck` and
`scripts/docs-lint.sh`.

**Note two honest limits:** CI triggers on `main`, and current work is on `cyndra-replica` —
so a green badge is not evidence that your change passes. And there is **no coverage gate,
no `golangci-lint` and no Biome**; `make lint` is still a stub. Run the gates above yourself.

### The `TEST_PG_DSN` trap

`go test ./...` **silently skips** its most safety-critical tests — tenant isolation (RLS),
GDPR export/erasure, and outbox exactly-once delivery — unless `TEST_PG_DSN` points at a
real Postgres with every migration applied. A skip is not a failure, so a bare local run
reports a cheerful "ok" over tests that never executed.

```bash
TEST_PG_DSN="postgres://postgres:postgres@localhost:5433/<throwaway>?sslmode=disable" \
  cd apps/api && go test ./...
```

(The dev cluster is on `5433`; CI uses the service container on `5432`.) Before trusting a
local run of anything touching tenancy, compliance or event delivery, set the DSN. The
principles document has the full create-migrate-test-drop loop.

---

## 4. Review standards

- Correctness first. A change that works on the happy path but leaks across tenants, loses
  data, or fakes a result is not reviewable — it is a bug.
- **No fake functionality.** Every control works end to end or does not exist.
- Reads go through the shared read rule; mutations through the write rule. A permission
  check invented in a handler is a review failure.
- Colour and status follow §4 of the principles: tokens only, status by icon + label.
- New read seams get added to `TestReadSeamsApplyTheRule`.
- Be explicit about what was verified and what was not.

---

## 5. Scope

The MVP is **Knowledge Preservation & Portability**. Agents, routines, workflows, skills,
Teach Breno, artifacts, brands, business brains, commitments, action drafting, plugins and
event triggers are **hidden, not deleted** — keep that infrastructure intact and tested, and
do not surface it without the owner's decision.

Deferred work and what unblocks it: [`docs/backlog.md`](docs/backlog.md).
