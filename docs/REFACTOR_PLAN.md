# Breno Core — Refactor Plan (Evidence-Based)

> Generated 2026-09-11 after deep discovery. Read-only findings verified via file reads + 3 parallel `explore` agents. No code changed yet. See `apps/api/internal/bootstrap/bootstrap.go:1-1493` as primary hotspot.

## 0. Current State Snapshot

**Monorepo:** `pnpm` + `go.work` (go 1.25.0). `apps/api` (Go modular monolith, 540 *.go, 169 *_test.go), `apps/web` (Next.js 15 + React 19), `apps/cli`, `apps/extension` (MV3), `packages/*` (8 scaffolds, only `sdk-go` real), `infra/` (docker-compose at root, K8s, monitoring), `migrations/postgres` (68 files), `graphify/` (vendored Python ~2600 blocks), `tools/loadladder` only mature tool.

**Topology verified:**
- `docker-compose.yml:1-271` 8 services (pgvector:pg17, neo4j:5.26, redis:7, minio, backend, frontend, prometheus, grafana) — `infra/docker/docker-compose.yml` path in `package.json:14` is **stale**.
- DB: PG(rls+vector) via `internal/infrastructure/database/postgres/postgres.go` pool 25/5 + `BeforeAcquire set_config app.current_org`, Neo4j driver, Redis go-redis.
- Auth: `middleware/auth.go:1-215` JWT||X-API-Key, RBAC `user_roles→role_policies→policies→permissions` cached `perm:user:*` 60s.

## 1. What Changes vs What Doesn't

**Do NOT refactor:** DB schema, external contracts (`/api/v1/*`, RLS semantics), 14-stage `services/ai_pipeline_service.go:1-551`, MCP/agent contracts until decoupled.

**DO refactor:** Wiring/coupling, empty packages, BFF duplication, frontend state/style debt, infra/docs drift, vendored bloat.

## 2. Coupling & Risk Hotspots

| # | Location | Severity | Evidence |
|---|----------|----------|----------|
| 1 | `bootstrap.go:1-1493` god composer, 62 imports, ~80 constructors | CRITICAL | `internal/bootstrap/bootstrap.go` — any change recompiles world |
| 2 | Raw `*postgres.Client` / `*pgxpool.Pool` leakage into `middleware/auth.go`, `ai/llmrouter/resolver.go`, `application/search/*`, `trust`, `metering` bypassing `domain/repositories` | HIGH | grep fan-in 40× postgres |
| 3 | `packages/config|db|types|shared|ui|validators` empty, `go.work` wires dead modules, `internal/shared/types/context.go` live | HIGH | 0 hits `company-brain/(config|db|types)` in `apps/api` |
| 4 | `Container.RepoRegistry` service locator (11 repos) | MEDIUM | `bootstrap/container.go:1-114` |
| 5 | Nil-setter optional wiring (`SetEvidenceIndexer`, `SetEntityResolver`, `SetClient`…) silent no-op | MEDIUM | `ai_pipeline_service.go` |
| 6 | `apps/web/app/api/**/route.ts` ~130 BFF proxies duplicate `backendUrl/authHeaders/NextResponse`, mixed `backendUrl('/x')` vs `${API_BASE}/api/v1/x` | HIGH | `lib/server/backend.ts:1-...` + 130 routes |
| 7 | `zustand@4.5.2` installed, `store/.gitkeep` empty, contexts do work | LOW | grep 0 usage |
| 8 | Tailwind + Mantine/BlockNote dual styling | MEDIUM | `apps/web/package.json` |
| 9 | `reactflow@11.11.4` legacy pre-xyflow | LOW | `components/graph/graph-canvas.tsx` |
| 10 | `graphify/` vendored Python not in `go.work`, uv.lock 984k | MEDIUM | `graphify/pyproject.toml` |
| 11 | Migrations gap `042` missing, 68 files single-column tails `061-068` | LOW | `migrations/postgres/` |
| 12 | `tests/e2e|integration|fixtures` empty, real integration under `apps/api/internal/integration` | MEDIUM | `tests/.gitkeep` vs 22 integration tests |
| 13 | `prod.yml` publishes only `api` image, not `web` | MEDIUM | `.github/workflows/prod.yml` |
| 14 | `frontend/Dockerfile.prod` `COPY package-lock.json` but repo uses `pnpm-lock.yaml` | HIGH | `infra/docker/frontend/Dockerfile.prod` + `d621eb9` deletion |
| 15 | Env surface 262 lines, LLM priority `GEMINI>QWEN>GLM` scattered vs `config/config.go` | MEDIUM | `.env.example:1-262` |

## 3. Refactor Phases (Incremental, No Big-Bang)

### Phase 0 — Guardrails (1-2 days, zero behavior change)
- [ ] Fix stale `package.json` `infra:up` path; fix `frontend/Dockerfile.prod` to `pnpm`; add `make lint` (golangci-lint + eslint); align `go test -race` in Makefile vs CI.
- [ ] Add `depguard`/ `golangci-lint` rule: `domain` cannot import `infrastructure`; `application` cannot import `*postgres.Client`.
- [ ] Publish `web` image in `prod.yml`; add `depends_on condition: service_healthy` for frontend.
- [ ] Capture baselines: `go test -race ./...`, `pnpm --filter web build`, `docker compose config`, `migrations` fresh-DB apply.

### Phase 1 — Backend Wiring Decoupling (1-2 weeks)
- [ ] Split `bootstrap.go` into `internal/app/{platform,ingest,search,graph,connector,agent,mcp}/wire.go` — each returns `RouterGroup` + `Services`. `bootstrap.Run()` composes only.
- [ ] Introduce `ports` interfaces (`EmbeddingStore`, `OrgResolver`, `PermissionLoader`) so `search`, `llmrouter`, `trust` depend on ports not `*postgres.Client`. Move inline SQL to repository methods.
- [ ] Replace `RepoRegistry` locator with narrow ctor injection; delete `registry.go` placeholder or implement.
- [ ] Builder pattern for `AIPipelineService` (required deps fail-closed, no `Set*` nil paths).
- **Verify:** `godepgraph`, `go vet`, all 169 handler + 22 integration tests pass, `scripts/docs-lint.sh`.

### Phase 2 — Shared Packages Revival (1 week)
- Option A (recommended): delete `packages/config|db|types|shared|ui|validators` if staying single-module.
- Option B: keep + `replace company-brain/api => ../../apps/api` + move `internal/shared/types` → `packages/types`, `internal/config` schema → `packages/config`, generate OpenAPI types via `kin-openapi` → `packages/types`. Update `go.work`.
- [ ] Generate typed TS client from `apidocs/openapi` → `packages/sdk-ts` (replace hand-rolled `fetch` in BFF).

### Phase 3 — Frontend Consolidation (1 week)
- [ ] Extract `lib/server/api-client.ts` `createProxyHandler(path, method, opts)` — collapse ~130 `route.ts` to 10-lines each; unify `backendUrl`.
- [ ] Decision `zustand` vs contexts: either adopt `zustand` for `graph-context.tsx` 10 filters or `pnpm remove zustand`.
- [ ] Isolate Mantine to `note-editor` route; Tailwind elsewhere.
- [ ] Migrate `reactflow@11 → @xyflow/react` (codemod, test `graph-canvas.tsx` + `card-graph.tsx`).
- [ ] Move `AuthUser` DTO to `packages/types` + `zod` validators in `packages/validators`; remove `any` in `auth-context.tsx:290`.

### Phase 4 — Infra & Docs Hygiene (3-5 days)
- [ ] Extract `graphify/` to git submodule or external dep; add `graphify/__pycache__` to `.gitignore`.
- [ ] Consolidate `prompts/` (empty 5 dirs) → `apps/api/internal/ai/prompts` is source of truth.
- [ ] Squash migrations `061-068` or document `042` gap; add `migrate lint` in CI.
- [ ] Consolidate `tests/` facade: delete empty `tests/e2e` or move integration there; add `apps/web` Vitest harness.
- [ ] Split `.env.example` into `.env.example.dev` / `.prod` or generate from `packages/config` schema.

### Phase 5 — Observability & Rollout Hardening
- [ ] Add `HPA` for `web`, Helm/kustomize for `infra/k8s/*`; `cronjob-backup` verification.
- [ ] Wire `TAVILY_API_KEY` optional path explicitly logged.
- [ ] Contract tests: `apidocs` OpenAPI drift gate already in CI — extend to BFF `api-client`.

## 4. Verification per Phase

- Unit: `cd apps/api && go test -race ./...` (169 handler + domain tests) — must stay green.
- Integration: `TEST_PG_DSN` + `pgvector:pg17` service — 22 integration tests (RLS, outbox, GDPR, metering, leader).
- Frontend: `tsc --noEmit`, `next build`, Playwright smoke (`.next-e2e` isolation) — see `ci.yml` `frontend-e2e` job.
- Docs: `./scripts/docs-lint.sh` (capability ↔ `_test.go::TestName` parity).
- Load: `tools/loadladder/ladder.py` rungs 100/1k/10k.

## 5. Risks & Mitigations

- **RLS regression** when hiding `pgxpool`: add integration test `TestRls` before refactor, run `go test -tags=integration`.
- **BFF prefix double-bug**: add single `backendUrl` test asserting no `/api/v1/api/v1`.
- **Docker build break** (pnpm vs npm): pin `frontend/Dockerfile.prod` to `pnpm install --frozen-lockfile`.
- **Event bus** (4×1000 buffered channels) not durable: keep outbox exactly-once; don't extract to Rabbit/Kafka yet.

## 6. Suggested First PR (Phase 0, <200 LOC)

1. Fix `package.json:14` + `Makefile:lint` + `prod.yml` web publish + `frontend/Dockerfile.prod` pnpm.
2. Add `golangci-lint` depguard config.
3. Add baselines doc `docs/baselines/refactor-baseline.md` with current `go test -race`, `docker compose config` hash, migration count.

No behavior change; unblocks Phases 1-4.

---
*Sources:* `apps/api/internal/bootstrap/bootstrap.go:1-50`, `go.mod:1-91`, `packages/*/go.mod`, `apps/web/lib/server/backend.ts`, `docker-compose.yml:1-271`, `migrations/postgres/` (68), `.github/workflows/ci.yml`, `docs/adr/adr-006-why-modular-monolith.md`.
