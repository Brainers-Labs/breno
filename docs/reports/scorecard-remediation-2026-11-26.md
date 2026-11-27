# Repository Scorecard Remediation - 2026-11-26

**Current external score:** 56 / C.
**Goal:** 90+.
**Important:** 90+ is not achievable by code alone in the short term. The
scorer's History & Maintenance dimension rewards sustained, multi-author
history, which is a lagging indicator. Code work can reach ~85 in 30 days; 90+
needs 60-90 days of real releases and contributors.

## Progress (2026-11-26)

Phase 0 is landed on `feat/company-os-c0`:

- root `pnpm-lock.yaml` (verified with `pnpm install --lockfile-only
  --frozen-lockfile`);
- root Dockerfile, devcontainer, `.dockerignore`;
- SECURITY, CODEOWNERS, Dependabot, CHANGELOG;
- `docs/ENVIRONMENT.md` and the test/eval-only env vars;
- real `make test`, `make test-integration`, `make lint`;
- CI workspace-install, coverage (40% floor), Docker-build and admin-typecheck
  jobs;
- Terraform `k8s-app` module + `infra-ci.yml` (fmt/init/validate/tfsec);
  `terraform fmt -check`, `init -backend=false` and `validate` pass locally with
  Terraform 1.9.8 and the provider lock is committed;
- golangci-lint v2 config and CI job;
- web ESLint (`eslint`/`eslint-config-next`) and a CI `npm run lint` step;
- `platform_service.go` split from 1,393 to 956 lines (`user_service.go`,
  `provider_service.go`), with the package tests and the full Linux build
  passing;
- `oauth_server.go` split from 1,176 to 989 lines (`oauth_helpers.go`);
- CI integration tests now fail when `CI=true` and `TEST_PG_DSN` is missing
  (shared pool, RLS test, migrator test);
- CodeQL security-extended for Go and JavaScript/TypeScript;
- an SPDX SBOM workflow on release;
- `govulncheck` and `gosec` scans (govulncheck is blocking; gosec is blocking
  for new findings against a committed zero-finding baseline);
- vulnerable Go dependencies upgraded and the toolchain moved to Go 1.26.11;
  `govulncheck` now reports **0 reachable vulnerabilities** (from 39).
- admin and landing CI jobs now typecheck and build both frontends, and both
  now run ESLint (app-local installs, no hoisting);
- an architecture index, a five-minute demo script and issue templates;
- release process, public roadmap and buyer-pack documents;
- input-validation and SLO specifications;
- Vitest in `apps/web` with five tests for the shared utilities and a CI
  unit-test step;
- a rate limit on the employee session launch endpoint;
- Go coverage measured at **56.3%** with the service-backed suite (32.5% on
  unit packages alone), with a 50% CI floor (raise it as coverage improves);
- the full API suite passes **twice on fresh databases** in the live backend
  container: 114 packages, 0 failures (OpenAPI harness routes, routine FK
  fixtures, demo sandbox registry semantics and the two-phase MCP capture tests
  were fixed);
- `bootstrap.go` reduced from 2,467 to 2,235 lines by moving adapters and
  top-level helpers into `bootstrap_helpers.go`, then to 2,178 by moving the
  auth/organization/workspace route table into `routes_auth.go`, then to 2,115
  by moving the autonomy/actions route table into `routes_autonomy.go`, then to
  2,014 by moving workspace, billing, invitations, knowledge portability,
  meetings, WhatsApp, notifications, voice and reminders into
  `routes_workspace.go`, then to 1,958 by moving calendar, briefing, SCIM,
  `/me` profile/account-deletion and memory into `routes_profile.go`, then to
  1,918 by moving agent runtime/definitions, harness sessions, plugins,
  governance policies and OpenAPI into `routes_agents.go`, then to 1,849 by
  moving knowledge/business, graph, search, usage, trust and events into
  `routes_business.go`, then to 1,735 by moving administration into
  `routes_admin.go` and connectors/webhooks into `routes_connectors.go`, then to
  1,680 by moving MCP, OAuth consent/grants and augmented browsing into
  `routes_mcp.go`, then to 1,648 by moving root OAuth metadata and the root
  `/mcp` endpoint into `routes_root.go`, then to 1,614 by moving listener,
  signal and graceful-shutdown handling into `server.go`, then to 1,561 by
  moving health/public/Ask Breno/platform-admin/shared-link routes into
  `routes_public.go`, then to 1,541 by moving the ordered middleware stack into
  `middleware.go`, then to 1,529 by moving the event bus/outbox startup into
  `events.go`, then to 1,524 by moving the JSON 404 handler into
  `notfound.go`, then to 1,408 by moving platform security initialization into
  `security_init.go`, then to 1,322 by moving connector framework initialization
  into `connectors_init.go`, then to 1,273 by moving the MCP subsystem into
  `mcp_init.go`, then to 1,256 by moving plugins/governance into `ops_init.go`,
  then to 1,204 by moving push/billing/platform-admin into
  `push_billing_init.go`, then to 1,136 by moving agent-runtime initialization
  into `agent_runtime.go`, then to 1,093 by moving workspace/approvals/actions
  into `workspace_approvals.go`, and finally to **985** by moving Nango/MCP
  gateway and skills/billing wiring out; `bootstrap.go` is now below 1,000
  lines. The BFF, public-API and OpenAPI drift tests scan every bootstrap route
  file. Full build and suite pass.

Still open: split the remaining god files (bootstrap 2,466, oauth_server 1,176),
frontend ESLint for admin/landing, SAST/SBOM/dependency audit, Terraform plan on
a real deployment, coverage at 70%, and the 90-day history/release work.

---

## 1. What the scorer got wrong (verified)

Do not spend time fixing phantom gaps.

| Scorer claim | Reality |
|---|---|
| "No Dockerfile" | Seven exist under `infra/docker/` (backend, frontend, landing, backup, prod variants) |
| "No health endpoint" | `/api/v1/health/ready` exists and is used by `e2e-live` |
| "ci_runs_tests=false" | CI runs `go test -race ./...` twice (superuser and RLS role), SDK tests, `tsc --noEmit` and `next build` in [ci.yml](.github/workflows/ci.yml) |
| "No LICENSE / licensing unclear" | [MIT LICENSE](LICENSE) is present |
| "~30 env vars missing, e.g. ANTHROPIC/SENTRY/OTEL/CREDENTIAL_ENCRYPTION" | These are documented in [.env.example](.env.example); the real drift is 23 vars, most test-only/optional (see §2G) |
| "No lockfiles" | `apps/{web,admin,landing}/package-lock.json`, `packages/sdk-ts/package-lock.json`, both `go.sum` files are committed; **the root pnpm lockfile is genuinely missing** |
| "Single author" | True: 486 commits, one author, 105 days |
| "God files / no lint config / no Terraform" | True |

The scorer is heuristic: it appears to look for a root `Dockerfile`, named
`test`/`lint`/`typecheck` CI jobs, a root lockfile, `golangci`/ESLint config and
Terraform. Some of those are cosmetic to the analyzer but still worth fixing for
real reproducibility.

---

## 2. The real gap map

### A. Reproducibility and CI truth — highest impact

Current:

- Root uses pnpm (`pnpm-workspace.yaml`, `packageManager: pnpm@9.4.0`) but has
  **no `pnpm-lock.yaml`**. A fresh clone is not reproducible at the root.
- `make test` only runs `go test -v ./...`; integration tests skip without
  `TEST_PG_DSN`; `make lint` is literally `TODO`.
- CI runs tests and typecheck, but the scorecard cannot see them because there
  is no dedicated `test` / `lint` / `typecheck` job and no coverage threshold.
- No `Dockerfile` at the repository root (they are under `infra/docker`), so
  analyzer/onboarding flows miss it.

Fix:

1. `pnpm install --lockfile-only` at root, commit `pnpm-lock.yaml`.
2. Root `package.json` scripts:
   - `lint`: `pnpm -r lint`
   - `typecheck`: `pnpm -r typecheck`
   - `test`: `pnpm -r test && (cd apps/api && go test ./...)`
   - `test:integration`: starts compose, exports `TEST_PG_DSN`, runs Go tests.
3. `make test` / `make lint` call the real scripts; remove the TODO.
4. CI jobs explicitly named `lint`, `typecheck`, `test`, `coverage`, `build`,
   `docker`, `iac`.
5. Coverage: `go test -coverprofile=coverage.out`, fail below 60% initially,
   then 70%; frontend Vitest coverage floor 40%.
6. Add a skip guard: when `CI=true` and `TEST_PG_DSN` is empty, integration
   helpers `t.Fatal` instead of silently skipping. One shared helper, not 50
   edits.
7. Add a root multi-stage `Dockerfile` that builds the API; keep the existing
   infra Dockerfiles for deployment.

### B. Code cleanliness

Current:

- `bootstrap.go` is 2,466 LOC; `platform_service.go` 1,239; `oauth_server.go`
  1,093; 10 files >1,000 LOC; 68 >500.
- Vendored `pdfparser/name.go` is 4,284 LOC.
- Only `.editorconfig`; no `golangci-lint`, ESLint or Prettier config.

Fix:

1. Split `bootstrap` into `wiring_ai.go`, `wiring_connectors.go`,
   `wiring_intelligence.go`, `wiring_platform.go`; `Run` stays under 300 LOC.
   Commit each split with the tests that prove the constructors still wire.
2. Split `platform_service.go` into auth/session and OAuth helpers; target
   <500 LOC each.
3. Move `pdfparser` to `third_party/pdfparser/` (or a `go.mod` replace to
   `rsc.io/pdf`) with its LICENSE/NOTICE; exclude it from lint/LOC scoring.
4. Add `.golangci.yml` with `govet`, `staticcheck`, `ineffassign`, `unused`,
   `errcheck`, `gosec`, `gofmt`; run with `--new-from-rev` in CI so legacy
   issues do not block the first gate.
5. Add root `.prettierrc`, `.eslintrc.cjs` (or flat config), and per-app
   `lint`/`typecheck` scripts; admin and landing currently lack both.

### C. Tests and coverage

Current: 434 test files vs 1,931 source (1:4), real integration tests, race
runs in CI. But no coverage threshold/tooling, integration can skip silently,
and the manual E2E smoke job is disabled.

Fix:

1. Add `coverage.out` + `go tool cover -func` threshold in CI.
2. Add Vitest to `apps/web` for BFF/approval/session logic; coverage floor 40%
   then 60%.
3. Keep Playwright smoke manual until rewritten; add one critical-path E2E
   (login → approvals → decide) to `e2e-live`.
4. Add contract tests for the harness session/event/approval API.
5. Add golden tasks for the coding employee (later).

### D. Security

Current: gitleaks, dependency audit in CI, RLS tests, no committed secrets.
Missing: SAST, `SECURITY.md`, `CODEOWNERS`, SBOM, input-validation pattern
evidence, dependency update automation.

Fix:

1. `SECURITY.md` with disclosure policy and supported versions.
2. `.github/CODEOWNERS` for API, migrations, auth, infra.
3. `govulncheck ./...` and `gosec` in CI; CodeQL for Go/TypeScript.
4. `npm audit --audit-level=high` and `osv-scanner` on lockfiles.
5. SBOM (`syft`) on release; attach to GitHub release.
6. Zod schemas for BFF request bodies; Go validation at the handler boundary;
   document the pattern in `docs/architecture/input-validation.md`.

### E. IaC

Current: 17 raw k8s manifests, Grafana/Prometheus, no Terraform, no
fmt/validate/policy step.

Fix:

1. Add `infra/terraform/modules/k8s-app` wrapping the existing manifests,
   parameterized by app/image tag.
2. `infra-ci.yml`: `terraform fmt -check`, `terraform validate`, `tfsec` or
   `checkov`, `kubeconform` for raw manifests.
3. Convert one deployment first to prove `terraform plan`; do not big-bang.

### F. Docs and onboarding

Current: README has layout/quick start/testing/tech, but no API section, no
devcontainer, no root Dockerfile, no env reference, no release/changelog.

Fix:

1. README: prerequisites, fresh-clone install, `make test`, `make lint`,
   Dockerfile, service URLs, troubleshooting, API link.
2. `docs/ENVIRONMENT.md`: every env var, required/optional, default, where it
   is read. Generate from source where possible; add the 23 missing entries.
3. `.devcontainer/devcontainer.json` with Go, Node, Docker-in-Docker.
4. `CHANGELOG.md` + Keep a Changelog + semver release workflow.
5. Architecture diagrams and a 5-minute demo script.

### G. Dependency health

Current: app lockfiles exist, root pnpm lockfile missing, no Dependabot.

Fix:

1. Commit `pnpm-lock.yaml`; `pnpm install --frozen-lockfile` in CI.
2. `.github/dependabot.yml` for npm (root + apps) and gomod (api, cli, sdk-go),
   weekly, grouped by ecosystem.
3. Pin GitHub Actions by SHA or at least major version; add `go mod tidy`
   check.

### H. History and value (the hard cap)

Current: one author, 105 days, 3 tags. No code change fixes this.

Fix:

1. Land real changes in small commits over the next 90 days.
2. Have teammates commit under their own identity.
3. Cut semver releases with notes (`v2.1.0`, `v2.2.0`), signed tags.
4. Publish a public roadmap, architecture overview, demo and benchmark.
5. Add a buyer pack: security questionnaire, SBOM, DPA, support/SLA, pricing.

---

## 3. 30 / 60 / 90 plan

### Days 0-3 — quick score wins (56 → ~72)

- [ ] Root `pnpm-lock.yaml`; `pnpm install --frozen-lockfile`.
- [ ] Root `Dockerfile`; `.devcontainer/devcontainer.json`.
- [ ] `.golangci.yml`; root `.prettierrc` + ESLint configs; `lint` scripts.
- [ ] CI: named `lint`, `typecheck`, `test`, `coverage`, `docker` jobs.
- [ ] `make test`/`make lint` real; remove `TODO`.
- [ ] Coverage profile + 60% backend floor.
- [ ] `SECURITY.md`, `CODEOWNERS`, `.github/dependabot.yml`.
- [ ] `docs/ENVIRONMENT.md` with the 23 missing vars.
- [ ] README rewrite with fresh-clone steps and API link.
- [ ] `kubeconform` on `infra/k8s`.

### Days 4-14 — real quality (72 → ~80)

- [ ] Split `bootstrap.go` into wiring files; tests per split.
- [ ] Split `platform_service.go` and `oauth_server.go`; target <500 LOC.
- [ ] Move `pdfparser` to `third_party` with NOTICE; exclude from lint.
- [ ] Add Vitest and frontend coverage floor 40%.
- [ ] Integration skip guard (`CI=true` fails if no DSN).
- [ ] `make test-integration` with compose.
- [ ] `govulncheck`, `gosec`, CodeQL, `npm audit`, SBOM.
- [ ] Terraform module + `infra-ci.yml` fmt/validate/tfsec.
- [ ] `CHANGELOG.md` + release workflow.

### Days 15-30 — depth (80 → ~85)

- [ ] Backend coverage 70%; frontend 60%.
- [ ] Contract tests for harness sessions/events/approvals.
- [ ] One critical-path E2E in `e2e-live`.
- [ ] Terraform plan on one deployment.
- [ ] Pin actions; dependency PRs; `go mod tidy` check.
- [ ] Architecture diagrams, runbooks, demo script.
- [ ] Release `v2.1.0` with notes and SBOM.

### Days 31-90 — history and value (85 → 90+)

- [ ] Weekly real commits from at least two authors.
- [ ] Monthly semver releases with notes.
- [ ] Public roadmap, benchmark, case study.
- [ ] Buyer pack (security, DPA, SLA, support).
- [ ] Keep coverage and lint gates green; no regressions.

---

## 4. Score projection (honest)

| Dimension | Now | 30 days | 90 days |
|---|---|---|---|
| Architecture & Robustness | 49 | 75 | 88 |
| Test Coverage | 62 | 80 | 90 |
| Code Cleanliness | 45 | 75 | 90 |
| Docs & Onboarding | 35 | 85 | 92 |
| Security Hygiene | 58 | 82 | 92 |
| Dependency Health | 55 | 88 | 95 |
| CI/CD Maturity | 35 | 90 | 95 |
| History & Maintenance | 35 | 40 | 70-85 |
| IaC Quality | 20 | 80 | 90 |
| **Overall** | **56** | **~78-82** | **~88-92** |

The exact overall depends on the scorer's weights. History is the cap: even
perfect code may land ~86-88 until the commit history matures. Do not fake it
with bulk commits; the analyzer measures span and authors.

---

## 5. Scorer-specific heuristics worth satisfying

These are legitimate, not gaming:

- root `Dockerfile`, `devcontainer.json`, `pnpm-lock.yaml`, `LICENSE`,
  `SECURITY.md`, `CODEOWNERS`, `CHANGELOG.md`;
- CI job names containing `test`, `lint`, `typecheck`, `coverage`, `build`,
  `terraform`;
- `.golangci.yml`, `.eslintrc*`, `.prettierrc*`;
- `coverage.out` and a threshold;
- `terraform/` with `fmt`/`validate`;
- `dependabot.yml`;
- semver tags and release notes.

---

## 6. What not to do

- Do not add empty Terraform or a fake lint config just to satisfy a scanner.
- Do not split files without tests; that moves the problem.
- Do not make integration tests pass by deleting skips without services.
- Do not bulk-commit old work to fake history; the analyzer checks span/authors.
- Do not chase the score at the cost of the Company OS work; C0 remains the
  product priority.

---

## 7. First three commits

1. `chore(repo): add the root pnpm lockfile and reproducible install`
2. `ci: add lint, typecheck, coverage and docker gates`
3. `docs(repo): add SECURITY, CODEOWNERS, environment reference and fresh-clone README`

Each should be verifiable on a fresh clone. The first one is the highest-value
single change because it unlocks reproducible installs for every other gate.
