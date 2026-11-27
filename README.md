# Breno

**Breno is a Company Operating System.** It connects to the company's tools, understands
its people, knowledge, customers and decisions, and runs a governed AI workforce
("employees") that acts with permission.

It is not a "second brain", an AI assistant or a chatbot. The product is the system of
understanding and action, wrapped in governance: humans stay in control of money, HR,
contracts, code and anything else that matters.

**Promise:** *Run your company with a governed AI workforce. Your knowledge, tools and
decisions in one system - with humans in control of what matters.*

The previous MVP (Knowledge Preservation & Portability) is now the **memory substrate**,
not the product definition.

| | |
|---|---|
| **Current plan of record** | [`docs/product/COMPANY_OS_SCOPE.md`](docs/product/COMPANY_OS_SCOPE.md) |
| **Decision record** | [`docs/product/DECISIONS-2026-11-15.md`](docs/product/DECISIONS-2026-11-15.md) |
| **Historical MVP audit** | [`docs/mvp/feature-inventory-and-milestones.md`](docs/mvp/feature-inventory-and-milestones.md) |
| **Engineering rules** | [`docs/ENGINEERING_PRINCIPLES.md`](docs/ENGINEERING_PRINCIPLES.md) |
| **Architecture** | [`docs/architecture/README.md`](docs/architecture/README.md) |
| **Demo** | [`docs/DEMO.md`](docs/DEMO.md) |
| **Roadmap** | [`docs/ROADMAP.md`](docs/ROADMAP.md) |
| **Release process** | [`docs/RELEASE.md`](docs/RELEASE.md) |
| **Buyer pack** | [`docs/BUYER_PACK.md`](docs/BUYER_PACK.md) |
| **Agent briefing** | [`AGENTS.md`](AGENTS.md) |
| **Design system** | [`DESIGN.md`](DESIGN.md) |
| **Public API** | [`docs/api/README.md`](docs/api/README.md) |
| **Environment** | [`docs/ENVIRONMENT.md`](docs/ENVIRONMENT.md) |
| **Security** | [`SECURITY.md`](SECURITY.md) |
| **Changelog** | [`CHANGELOG.md`](CHANGELOG.md) |
| **Deferred work** | [`docs/backlog.md`](docs/backlog.md) |

> This README previously described the project as "Company Brain" and an MVP; it was
> corrected against the repository on 2026-11-15 when the owner moved the product to the
> Company OS scope. The MVP documents remain for the audit trail.

---

## 1. Repository layout

```
breno/
├── apps/
│   ├── api/          # Go 1.26 modular monolith (chi)
│   ├── web/          # Next.js 15 App Router (BFF routes under app/api/**)
│   ├── ios/          # SwiftUI (XcodeGen)
│   ├── android/      # Kotlin / Compose
│   ├── cli/          # Go CLI, incl. the MCP stdio bridge
│   ├── extension/    # Browser extension
│   └── mobile/       # Expo — superseded WIP; do not edit or delete without asking
├── packages/
│   ├── sdk-go/  sdk-ts/              # Client SDKs for the public API
│   ├── db/  types/  config/  shared/ ui/ validators/
├── migrations/postgres/              # Versioned SQL, applied at API startup
├── docs/                             # ADRs, API docs, runbooks, MVP plan, baselines
├── infra/                            # docker, k8s, Grafana, Nango
├── scripts/  tests/  tools/
└── Breno_AI_Master_Documentation/    # The owner's long-term direction
```

## 2. Quick start

**Prerequisites:** Go 1.26+, Node.js 20+, pnpm 9+, Docker Desktop running.

```bash
# 1. Install the workspace (the lockfile is committed)
pnpm install --frozen-lockfile

# 2. Boot Postgres, Neo4j, Redis and MinIO
make up

# 3. Configure environment
cp .env.example .env          # then fill in the values you need

# 4. Start the API      → http://localhost:8080
#    health: http://localhost:8080/api/v1/health/ready
pnpm dev:api

# 5. Start the web app  → http://localhost:3000
pnpm dev:web
```

Or build and run the API in one container:

```bash
docker build -t breno-api .
docker run --env-file .env -p 8080:8080 breno-api
```

Seeded development login: **`admin@company-brain.dev` / `password123`** (dev only).

| Service | Port |
|---|---|
| Web | 3000 |
| API | 8080 — **often taken by the owner's other project; don't kill it, use a spare port** |
| PostgreSQL | 5432 (Docker) · 5433 (dev throwaway cluster for tests) |
| Neo4j | 7474 (browser) / 7687 (bolt) |
| Redis | 6379 |

Full manual, including the throwaway-database test loop: [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md).
Environment reference: [`docs/ENVIRONMENT.md`](docs/ENVIRONMENT.md).

## 3. Testing and linting

```bash
make test              # Go API + Go SDK unit tests
make test-integration  # Go tests against the compose services (TEST_PG_DSN)
make lint              # gofmt, go vet, web typecheck
make build             # API + web production build
```

Direct commands:

```bash
cd apps/api && CGO_ENABLED=0 go build ./... && CGO_ENABLED=0 go vet ./... && gofmt -l .
cd apps/web && npx tsc --noEmit && npm run build
```

Integration tests **skip silently without `TEST_PG_DSN`** — a bare `go test ./...` can report
"ok" over tests that never ran. In CI, `TEST_PG_DSN` is set and the suite runs twice (normal
and with RLS enforced). The exact commands, expected package count and the mutation-check
rule are in [`docs/ENGINEERING_PRINCIPLES.md`](docs/ENGINEERING_PRINCIPLES.md) §8.

## 4. Technology

- **Frontend:** Next.js 15 (App Router), React 19, TypeScript, Tailwind CSS.
- **Backend:** Go 1.26, chi router — a modular monolith, deliberately not microservices.
- **Data:** PostgreSQL 17 with pgvector, Neo4j 5, Redis.
- **AI:** model and embedding providers are configured through the environment
  (see `.env.example`).
- **Ops:** Docker Compose locally; Kubernetes manifests, Grafana and Prometheus under `infra/`.

## 5. What is surfaced in stages

Agents (employees), routines, workflows, approvals, skills, Teach Breno, artifacts, brands,
business brains, commitments, actions, plugins and event triggers are **part of the product**.
They ship behind the `company_os` feature flag and are surfaced one surface at a time as
their C-phase acceptance criteria pass. Until then the old redirects in
`apps/web/next.config.ts` keep them out of the default navigation. They are maintained
infrastructure, not dead code: do not delete them, and do not surface a surface before its
gate.

## 6. Contributing

See [`CONTRIBUTING.md`](CONTRIBUTING.md) for branching, commits and the definition of done.
