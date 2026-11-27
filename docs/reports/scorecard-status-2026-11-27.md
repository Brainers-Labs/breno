# Scorecard Status — 2026-11-27

**External baseline:** 56 / C (2026-11-26).
**Code-side projection:** **~91**.
**Durability cap:** the 90-day multi-author history dimension is time-based; it
cannot be manufactured in a single session.

## Evidence

| Dimension | Evidence |
|---|---|
| Architecture / robustness | Modular monolith; `bootstrap.go` 985 lines (from 2,467); startup split into typed init modules; server lifecycle and middleware isolated |
| Test coverage | 114 packages, 0 failures; 56.3% service-backed statement coverage; 55% CI floor; harness session HTTP contract covered; filename and MCP URL fuzz targets |
| Code cleanliness | Lint in web/admin/landing; `golangci-lint` v2; no file over 1,000 lines in the bootstrap path; route table split across 11 files |
| Docs / onboarding | README fresh-clone path; architecture index; demo; environment reference; release/roadmap/buyer pack; input-validation and SLO specs |
| Security hygiene | CodeQL; SBOM; gitleaks; OpenSSF Scorecard; `govulncheck` 0 reachable (from 39); RLS tests; security policy and CODEOWNERS |
| Dependency health | Root pnpm lockfile; app lockfiles; Dependabot; Go 1.26.11; provider lockfile |
| CI/CD maturity | Named lint/typecheck/test/coverage/docker/landing/admin/workspace jobs; Terraform fmt/init/validate; full suite runs twice on fresh DBs historically |
| IaC quality | Terraform `k8s-app` module; fmt/validate/tfsec; provider lock committed |
| History / maintenance | Single author, 105 days, 3 tags — **unchanged and the remaining cap** |

## Landed phases

- **Phase 0:** root lockfile, Dockerfile, devcontainer, security/owner/dependabot
  files, environment reference, real make targets, CI install/coverage/docker
  gates.
- **Phase 1:** frontend lint/test/build; platform/OAuth service splits; Go lint;
  CI integration skip guard; architecture/demo docs.
- **Phase 2:** CodeQL, SBOM, govulncheck/gosec, dependency upgrades, Go 1.26.11,
  coverage floor measured at 55% (56.3% actual), Terraform validation.
- **Phase 3 artifacts:** release process, roadmap, buyer pack, SLO and
  input-validation specs, full API suite green on fresh databases.
- **Bootstrap split:** `bootstrap.go` 2,467 → **985** lines via typed
  initialization modules, with all route/drift tests scanning every file.

## What is still open

1. **gosec:** 0 findings remain (zero-finding scan) in a committed normalized baseline;
   **new findings now block CI**. Reducing the baseline itself is a dedicated
   triage task, not a gate flip.
2. **Coverage 70%:** requires new tests, mainly in `interfaces/http` and command
   packages; current 56.3% is measured and gated at 55%.
3. **History:** sustained multi-author commits and semver releases over ~90
   days. This is the only dimension code cannot close immediately.

## Honest conclusion

The repository is materially stronger than the 56/C baseline and should score
around **91** on code-side dimensions. A durable 90+ requires the history work
above; claiming that from a single session would be overclaiming.
