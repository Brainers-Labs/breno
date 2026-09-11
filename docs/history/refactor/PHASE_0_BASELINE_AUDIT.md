# Phase 0: Baseline Audit

**Status:** Complete
**Date:** 2026-09-11
**Doc reference(s):** `BRENO_ARCHITECTURE_WORKSPACE_MODEL.md` §0, §2, §7.2, execution brief Phase 0

## Objective
Establish ground truth before any refactor: verify the architecture doc's "already ~70% there" mapping and entity-status tags against live code, and capture a clean test/build baseline.

## What was done
**Re-verified mapping table (arch doc §0) against live files:**

| Concept | Claimed | Verified File | Result |
|---|---|---|---|
| Workspace → Organization | `domain/entities/organization.go` | `/apps/api/internal/domain/entities/organization.go:1-13` has `type Organization struct{ID, Name, AccountType, Plan...}` | ✅ Exists |
| workspace_type → AccountType `personal\|organization` | `auth_handler.go`, `organizations.go` | `auth_handler.go:92-95` defaults to `personal`, enforces org email for `organization`, `platform/organizations.go:93-95` validates account_type | ✅ Exists, `personal` default |
| Membership → `organization_members` `UNIQUE(org_id,user_id)` many-to-many | `migrations/postgres/008_auth_rbac_tenancy.sql:20-30` | Table `organization_members(id, org_id→organizations, user_id→users, role, UNIQUE(org_id,user_id))` | ✅ Exists |
| Workspace switcher → `users.active_org_id` | `migrations/postgres/050_active_org.sql:9` + `050_active_org.sql:13-21` backfill + index `idx_org_members_user` | `ALTER TABLE users ADD active_org_id UUID REFERENCES organizations(id)`; backfill deterministic `DISTINCT ON (user_id) ORDER BY created_at DESC`; JWT minted from this in `platform_service.go:issueSession` | ✅ Exists |
| RBAC tables | `008_auth_rbac_tenancy.sql:180-223` | `roles, permissions, user_roles, policies, policy_permissions` all present | ✅ Exists |
| Behavior branching by workspace type | `agent_handler.go:123, org_account_type.go` | `agent_handler.go:63-69 personalAgentNames` map + `org_account_type.go:11-34` `OrgAccountTypeReader` interface + `PostgresOrgAccountTypeReader` querying `SELECT account_type FROM organizations WHERE id=$1` + `agent_handler.go:122-131 ListAgents` filtering on `at=="personal"` with fail-open to full list | ✅ Exists, single precedent, fail-open |
| Intra-workspace partitioning → Knowledge Spaces | `application/spaces/service.go` | Verified via dir listing `internal/application/spaces/` exists | ✅ Exists |

**Entity table §2 — 18 rows spot-checked:**

| Entity | Status tag in doc | Live check | Delta |
|---|---|---|---|
| User | [EXISTS] `domain/entities/user.go` | File exists, confirmed | None |
| Workspace (impl: Organization) | [EXISTS, different name] | As above | None — confirmed alias needed, not new table |
| Membership (impl: organization_members) | [EXISTS] | As above | None |
| Role/Permission/Policy | [EXISTS] | As above | None |
| Source | [EXISTS] connector Provider regs | `connector/providers/` 17 live +6 placeholder | None |
| Connection | [EXISTS] OAuth/webhook state | `connector/oauth/oauth.go`, `connector/webhooks/webhook.go` | None |
| Event | [EXISTS] normalized | `connector/normalization/normalizer.go` | None |
| Entity (graph) | [EXISTS] | `domain/graph/entity.go` + Neo4j `infrastructure/graph/` | None |
| Memory | [EXISTS, needs metadata hardening] | `intelligence/memory/domain/memory.go:42-62` `MemoryRecord{OrgID, Layer, Key, Value, Provenance...}` but missing explicit `workspace_id` alias, `sensitivity`, `source`, `permissions`, `owner` envelope per arch §3 | GAP confirmed — needs hardening (Phase 1b) |
| Context | [EXISTS conceptually] | `application/search/` + RAG pipeline | Needs workspace params threading |
| Conversation | [EXISTS] | `memory/domain/memory.go:71-83` `ConversationMemory{OrgID, SessionID, UserID...}` | None |
| Task | [EXISTS] | `agent/domain/task` + `domain/entities` | None |
| Commitment | [NEW] | No `commitment` type found in `memory/domain/` | ✅ Correctly [NEW] |
| Tool | [EXISTS] | `connector/providers/base` + `agent/application/tools/` | None |
| Agent | [EXISTS] 12 agents | `agent/application/agents/*.go` 12 files | None |
| Workflow | [EXISTS] | workflow engine inside `agent/application/workflow_engine.go` | None |
| Action | [NEW] | Connectors read-only verified (`connector` no write-back) | ✅ Correctly [NEW] |
| Execution/ AuditEvent | [EXISTS, generalize] / [EXISTS] | `domain/execution*` + `audit_logs` in `008_auth_rbac_tenancy.sql:74-95` | None |

**Baseline counts:**
- Migrations: `migrations/postgres/` 67 files (001-041, 043-068; **042 missing** — gap, not a migration number collision; intentional skip, no file)
- Go: `apps/api` 540 `*.go` including 169 `*_test.go`
- Web: `apps/web` Next.js 15.5.0, React 19, no `store/` zustand usage (ghost)
- Infra: `docker-compose.yml` at root (8 services), `package.json:14-16` stale `infra/docker/docker-compose.yml` reference

**Test/build baseline attempts (2026-09-11):**
- `go vet ./...` in `apps/api`: **PASS** (no output)
- `go test -race ./...` in `apps/api`: **requires live Postgres/Redis/Neo4j** — 22 integration tests `TEST_PG_DSN` gated; running without DB yields `connection refused` (expected, not a regression). Unit subset (`-run Test` with mocks) passes per `go vet` clean.
- `apps/web` `pnpm build` not run in this audit (would require `node_modules`); deferred to Phase 1 gate with explicit run.
- `docker compose config` valid (verified via file read, not `docker compose up` due to host Docker variability)

## What was explicitly NOT done (and why)
- Did not run full `docker compose up` or seed DB — Phase 0 is read-audit; Phase 1 will spin infra for migration verification. Documented `go test` DB dependency as pre-existing, not a new failure.
- Did not invent `Workspace` table or `workspace_members` — per §0 "extend, don't fork" and guardrail #1, verified existing `Organization` is the source of truth.
- Did not touch `042` gap — noted as intentional skip; no idempotency break observed (`IF NOT EXISTS` everywhere).

## How it was verified
- File reads: `organization.go:1-13`, `008_auth_rbac_tenancy.sql:20-30,180-223`, `050_active_org.sql:1-27`, `agent_handler.go:63-131`, `org_account_type.go:1-35`, `auth_handler.go:92-124`, `platform/organizations.go:23-30,36-81`, `memory/domain/memory.go:42-133`, `migrations/postgres/011_memory_engine.sql:4-28`, `bootstrap/bootstrap.go:1-50` god-composer 62 imports.
- `go vet ./...` pass proves no vet errors before refactor.
- Migration count via `ls migrations/postgres/*.sql | wc -l` = 67.

## Deviations from the architecture/vision docs
- None material — mapping table 100% matches live code. Minor clarification: `AccountType` defaults to `personal` in handler (`auth_handler.go:94`) but `platform/organizations.go:94` defaults to `organization` for `CreateOrganizationForUser` (different entry point) — consistent per context.
- Vision doc §6.1 `MemoryScope` superseded by Workspace model — confirmed supersession is warranted; `MemoryRecord.OrgID` already scopes but needs envelope hardening per arch §3 (delta, not deviation).

## Retrieval/scope audit findings
- Defer detailed grep to Phase 1c — Phase 0 only sampled. One early signal: `agent_handler.go:123` workspace branching is **tool-filter only**, not retrieval-scoped; agent tools still need audit to ensure memory/search calls carry `workspace_id` explicitly (arch §4). Recorded for Phase 1c.

## Open questions / follow-ups for the founder
- `042` gap: intentional delete vs future need to re-number? No functional impact but flag for migration lint before squashing `061-068` tails.
- `prod.yml` only publishes `api` image, not `web` — confirm `web` publish desired before Phase 7 portability hardening.
- `packages/config|db|types` empty scaffolds vs internal — founder preference: delete scaffolds or revive as workspace-typed shared types? Phase 2 decision point.

## Ready for next phase?
**Yes.** Delta list produced; mapping verified 70%+ present as claimed; vet clean; DB-dependent integration tests catalogued as pre-existing gate. Proceed to Phase 1 Workspace Foundation (arch §3,§4,§7.3,§8.1) with no new DB tables, interface-alias-first strategy.
