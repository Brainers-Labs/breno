# Breno

**Breno is an Intelligence Layer / Organizational Memory Layer.**

It is not a "second brain", an AI assistant or a chatbot. It preserves what matters, retains
contextual continuity across tools, and serves that knowledge back wherever work happens —
in the web app, over MCP, or through the API.

The MVP promise, set by the owner on 2026-10-06, is **Knowledge Preservation & Portability —
"Your knowledge stays with you."** Users capture, preserve, organize, retrieve, understand,
export and carry their knowledge across tools, targeting **1,000 connected sources**.

| | |
|---|---|
| **Plan of record** | [`docs/mvp/feature-inventory-and-milestones.md`](docs/mvp/feature-inventory-and-milestones.md) |
| **Engineering rules** | [`docs/ENGINEERING_PRINCIPLES.md`](docs/ENGINEERING_PRINCIPLES.md) |
| **Agent briefing** | [`AGENTS.md`](AGENTS.md) |
| **Design system** | [`DESIGN.md`](DESIGN.md) |
| **Public API** | [`docs/api/README.md`](docs/api/README.md) |
| **Deferred work** | [`docs/backlog.md`](docs/backlog.md) |

> This README previously described the project as "Company Brain" and listed a startup path
> that no longer boots. It has been corrected against the repository as it stands.

---

## 1. Repository layout

```
breno/
├── apps/
│   ├── api/          # Go 1.25 modular monolith (chi)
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

**Prerequisites:** Go 1.25+, Node.js 20+, pnpm 9+, Docker Desktop running.

```bash
# 1. Boot Postgres, Neo4j and Redis
make up                       # or: pnpm infra:up

# 2. Configure environment
cp .env.example .env          # then fill in the values you need

# 3. Start the API      → http://localhost:8080  (health at /health)
pnpm dev:api

# 4. Start the web app  → http://localhost:3000
pnpm install
pnpm dev:web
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

## 3. Testing

```bash
cd apps/api && CGO_ENABLED=0 go build ./... && CGO_ENABLED=0 go vet ./... && gofmt -l .
cd apps/web && npx tsc --noEmit && npm run build
```

Integration tests **skip silently without `TEST_PG_DSN`** — a bare `go test ./...` can report
"ok" over tests that never ran. The exact commands, expected package count and the
mutation-check rule are in
[`docs/ENGINEERING_PRINCIPLES.md`](docs/ENGINEERING_PRINCIPLES.md) §8.

## 4. Technology

- **Frontend:** Next.js 15 (App Router), React 19, TypeScript, Tailwind CSS.
- **Backend:** Go 1.25, chi router — a modular monolith, deliberately not microservices.
- **Data:** PostgreSQL 17 with pgvector, Neo4j 5, Redis.
- **AI:** model and embedding providers are configured through the environment
  (see `.env.example`).
- **Ops:** Docker Compose locally; Kubernetes manifests, Grafana and Prometheus under `infra/`.

## 5. What is hidden

Agents, routines, workflows, skills, Teach Breno, artifacts, brands, business brains,
commitments and action drafting are **built, tested and hidden** from the product — their
routes redirect to `/knowledge` via the `HIDDEN` list in `apps/web/next.config.ts`. They are
maintained infrastructure, not dead code. Do not delete them; do not surface them.

## 6. Contributing

See [`CONTRIBUTING.md`](CONTRIBUTING.md) for branching, commits and the definition of done.
