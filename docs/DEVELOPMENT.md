# Development Manual — Breno

Onboarding portal and technical manual for developers on **Breno**, the Intelligence Layer /
Organizational Memory Layer. See [`ENGINEERING_PRINCIPLES.md`](ENGINEERING_PRINCIPLES.md) for
the rules; this document is about getting the thing running and knowing where things live.

> Previously titled "Development Manual — Company Brain" and describing a Go 1.23 stack with
> a colour table that no longer exists. Corrected against the repository as it stands.

---

## 1. Prerequisites

| Tool | Version |
|---|---|
| Go | **1.25+** (`apps/api/go.mod`) |
| Node.js | **20+** |
| pnpm | **9+** (`packageManager: pnpm@9.4.0`) |
| Docker Desktop | running, for the local service stack |
| Xcode + XcodeGen | only for `apps/ios` |
| Android Studio / JDK | only for `apps/android` |

---

## 2. Boot the stack

```bash
cp .env.example .env          # then fill in the values you need
make up                       # docker compose up -d   (or: pnpm infra:up)
```

`make up` starts the whole local stack from the root `docker-compose.yml`:

| Service | Port | Notes |
|---|---|---|
| **Web** | 3000 | Next.js 15 |
| **API** | 8080 | Go modular monolith — **often taken by the owner's other project (`ischool`)**. Don't kill it; run the API on a spare port instead (see §5) |
| **PostgreSQL** | 5432 | `pgvector/pgvector:pg17` |
| **Neo4j** | 7474 (browser) / 7687 (bolt) | `neo4j:5.26-community` |
| **Redis** | 6379 | |
| **MinIO** | 9000 / 9001 | object storage |
| **Prometheus / Grafana** | 9090 / 3001 | metrics and dashboards |
| **Adminer / RedisInsight** | — | profiled; start explicitly |

### Run the app processes

```bash
pnpm dev:api     # cd apps/api && go run cmd/server/main.go     → :8080
pnpm install
pnpm dev:web     # pnpm --filter web dev                        → :3000
```

Verify the API is up: `curl http://localhost:8080/health`.

**Seeded development login:** `admin@company-brain.dev` / `password123` (dev only).

### Lifecycle

```bash
make logs     # follow all container logs
make down     # stop the stack
make clean    # stop, delete volumes, clear build caches
```

---

## 3. Testing

The full gate list, the mutation-check rule and the expected package counts live in
[`ENGINEERING_PRINCIPLES.md`](ENGINEERING_PRINCIPLES.md) §8. The short version:

```bash
cd apps/api && CGO_ENABLED=0 go build ./... && CGO_ENABLED=0 go vet ./... && gofmt -l .
cd apps/web && npx tsc --noEmit && npm run build
```

### The throwaway-database loop

Integration tests **skip silently without `TEST_PG_DSN`**. The dev throwaway cluster is on
`localhost:5433`:

```bash
export PGPASSWORD=postgres; DB=dev_$(date +%s)
psql -h localhost -p 5433 -U postgres -qc "CREATE DATABASE $DB"
for f in $(ls migrations/postgres/*.sql | sort); do
  psql -h localhost -p 5433 -U postgres -d $DB -v ON_ERROR_STOP=1 -q -1 -f "$f" >/dev/null || break
done
(cd apps/api && TEST_PG_DSN="postgres://postgres:postgres@localhost:5433/$DB?sslmode=disable" \
  CGO_ENABLED=0 go test ./... -count=1)
psql -h localhost -p 5433 -U postgres -qc "DROP DATABASE $DB"
```

`go test ./...` runs packages in parallel against one shared database. **Run it twice on
fresh databases** before trusting green. Expect **98 packages ok**.

---

## 4. Backend architecture

A **modular monolith** applying clean-architecture layering — deliberately not microservices
(`13_ENGINEERING_EXECUTION.md` §9).

```
┌─────────────────────────────────────────┐
│  PRESENTATION — HTTP handlers, chi, middleware │
├─────────────────────────────────────────┤
│  APPLICATION — use cases, service coordinators │
├─────────────────────────────────────────┤
│  DOMAIN — entities, value objects, interfaces  │
└─────────────────────────────────────────┘
        ▲
┌───────┴─────────────────────────────────┐
│  INFRASTRUCTURE — Postgres, Neo4j, Redis, extractors │
└─────────────────────────────────────────┘
```

| Package | Responsibility |
|---|---|
| `cmd/server/` | Entrypoint |
| `cmd/loadtest/` | Sync load-test harness |
| `internal/bootstrap/` | Config, DI container (`container.go`), route wiring (`bootstrap.go`), graceful shutdown |
| `internal/config/` | Environment loading and validation |
| `internal/logger/` | Structured JSON logging (`slog`) |
| `internal/middleware/` | RequestID, logging, CORS, recovery, timeout, security headers, API tokens |
| `internal/health/` | Connection status |
| `internal/domain/repositories/` | Repository interfaces; `repositories.Registry` is assembled in `bootstrap/container.go` rather than injected one by one |
| `internal/governance/access/` | **The shared read rule** |
| `internal/application/spaces/` | Spaces, and the **write rule** |
| `internal/shared/response/`, `internal/shared/errors/` | Standard JSON envelopes and typed errors |

The domain areas are large and named for what they do — `application/`, `connector/`,
`interfaces/`, `integrations/`, `billing/`, `compliance/`, `workspacesecurity/`, and so on.
The seams worth knowing before you touch anything are listed in
[`ENGINEERING_PRINCIPLES.md`](ENGINEERING_PRINCIPLES.md) §5.

---

## 5. Running the API by hand

When 8080 is occupied, or you want a clean process against the dev database:

```bash
cd apps/api
APP_PORT=8094 DB_PORT=5433 DB_NAME=company_brain_dev REDIS_PORT=6380 \
JWT_SECRET=<at-least-32-characters> GEMINI_API_KEY=dummy \
CGO_ENABLED=0 go run ./cmd/server
```

The dev database `company_brain_dev` is fair game for tests — **clean up what you create**.

---

## 6. Frontend architecture

Next.js 15 (App Router), React 19, Tailwind CSS.

| Folder | Responsibility |
|---|---|
| `app/` | File-system routing; route groups such as `(dashboard)/*` organise pages without changing public paths |
| `app/api/**` | **BFF routes** — the only place the browser talks to the API, via `backendUrl()` + `authHeaders()` from `lib/server/backend.ts` |
| `components/ui/` | Atomic primitives (Button, Card, Input, Badge, Toast, Skeleton, EmptyState) |
| `components/shell/`, `components/page/` | The Cyndra-replica layout shell and page primitives |
| `lib/`, `services/`, `hooks/`, `contexts/`, `store/` | API client, feature services, state |
| `e2e/` | Playwright specs |

Pages are client components; data comes from BFF routes, never directly from the Go API.

### Design tokens

Styling is centralised in `apps/web/tailwind.config.ts` (declarations) and
`apps/web/app/globals.css` (values). **[`DESIGN.md`](../DESIGN.md) is the only legal source
of colour** — tokens are used by name, never as raw hex and never as stock Tailwind palette
classes.

The tokens are the DESIGN.md set: `brand-*` raw tokens (`brand-deep`, `brand-forest`,
`brand-emerald`, `brand-mint`, `brand-lavender`, `brand-ivory`, `brand-white`,
`brand-graphite`, `brand-stone`, `brand-mist`, …) and theme-aware role tokens (`canvas`,
`surface`, `hairline`, `primary`, `secondary`, `action-primary`, `intelligence-accent`, …).

**Status is conveyed by icon + label, never by hue** — with two documented exceptions
(categorical data-viz palettes and real third-party brand marks).

Sweep before committing:

```bash
cd apps/web && grep -rEc "\b(bg|text|border|ring)-(slate|gray|zinc|red|green|blue|indigo|amber|violet|purple|rose)-[0-9]+" app components   # must print 0
```

---

## 7. Persistence strategy

### Soft delete

To keep citation links and audit integrity intact, deletion is selective:

- **Soft-deleted** (`deleted_at` timestamp, partial indexes): `organizations`, `users`,
  `knowledge_sources`, `documents`, `evidence`. Deleting a document must not break an
  existing answer's citation chain, so the row is retained and excluded from active
  retrieval.
- **Hard-deleted**: `processing_jobs`, `audit_logs`, `system_configuration`, and the
  knowledge lifecycle's own trash/purge path, which removes derived data (chunks, embeddings,
  graph nodes, files) once the retention window closes and no legal hold applies.

The knowledge lifecycle (trash → 30-day restore → purge) is the path that matters day to
day; see `docs/mvp/feature-inventory-and-milestones.md` M2.

### Migrations

Live in `migrations/postgres`, numbered sequentially (**next free: `095`**), and run
automatically at API startup via `internal/infrastructure/database/postgres/migrations.go`.
They must therefore be safe to re-run against existing data. Phase 10 moves this to a
privileged job with an advisory lock.

---

## 8. Where to go next

| Need | Document |
|---|---|
| The product plan and honest status | [`mvp/feature-inventory-and-milestones.md`](mvp/feature-inventory-and-milestones.md) |
| How to build the remaining phases | [`mvp/IMPLEMENTATION_GUIDE.md`](mvp/IMPLEMENTATION_GUIDE.md) |
| The engineering rules | [`ENGINEERING_PRINCIPLES.md`](ENGINEERING_PRINCIPLES.md) |
| Layout and where features go | [`cyndra-reference/README.md`](cyndra-reference/README.md) |
| The public API | [`api/README.md`](api/README.md) |
| Architecture decisions | [`adr/`](adr/) |
| Deferred work | [`backlog.md`](backlog.md) |
