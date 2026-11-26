# Release Process

Breno follows [Semantic Versioning](https://semver.org/). Releases are cut from
`main` after the full gate passes.

## Before a release

1. `main` is green:
   - API: `go test -race ./...` with Postgres and Redis;
   - web/admin/landing: lint, typecheck, build;
   - `govulncheck ./...` reports 0 reachable vulnerabilities;
   - Terraform `fmt -check`, `init -backend=false`, `validate`;
   - `e2e-live` smoke, when the stack is available.
2. `CHANGELOG.md` has an entry under the new version.
3. Migrations are applied to a copy of production and are safe on existing data.
4. The provider lockfile (`.terraform.lock.hcl`) and dependency lockfiles are
   committed.
5. The release notes name the user-visible change, migrations, and any
   configuration change.

## Cut the release

```bash
git switch main
git pull --ff-only
git tag -s vX.Y.Z -m "vX.Y.Z"
git push origin vX.Y.Z
```

The tag triggers:

- the release workflow;
- the SPDX SBOM attachment;
- the image build with the tag and `latest` only for stable releases.

## Version rules

| Change | Version |
|---|---|
| Breaking API/DB/config change | major |
| New capability, backward compatible | minor |
| Fix, docs, dependency patch | patch |

Pre-1.0 modules may move faster, but the API and migrations still carry a
compatibility note.

## Rollback

- Application: redeploy the previous image tag; migrations are forward-only, so
  a rollback that depends on a schema change is not supported without a
  compensating migration.
- Runtime: pin the previous runtime image and disable the affected employee
  definition.
- Data: restore from the backup verified by `cronjob-backup-verify`; the
  deletion-receipt and audit tables are append-only.

## Cadence

- Patch releases as needed.
- A minor release at least monthly while the Company OS phases are shipping.
- Every release gets a short note in `CHANGELOG.md` and a GitHub release.
