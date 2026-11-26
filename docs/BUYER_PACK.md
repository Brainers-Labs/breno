# Buyer Pack

The short version of what a security, legal or platform reviewer needs.

## What Breno is

A Company Operating System: a governed intelligence and memory layer that
connects company tools, understands people/knowledge/customers/decisions, and
runs a permissioned AI workforce.

## Deployment

- Self-hosted Docker Compose for evaluation.
- Kubernetes for production (`infra/k8s`), with an optional Terraform wrapper
  (`infra/terraform`).
- Single-tenant data plane; the control plane never reads customer content.
- BYO model keys, hosted models, or local models.

## Data and tenancy

- Postgres with row-level security; every request carries `app.current_org`.
- One shared read rule (`governance/access.DocReadPredicate`); one write rule.
- Object storage is S3-compatible (MinIO locally).
- Deletion: workspace purge cascades through org-scoped tables and writes an
  append-only deletion receipt; demo sandbox rows are the documented exception
  because they are the audit record, not tenant data.
- Backups: Postgres/Neo4j cron jobs with verification; restore is documented in
  `docs/runbooks/`.

## Security posture

- OIDC/Google/GitHub login, MFA, session revocation, API tokens with scopes.
- Argon2id password hashing; AES-256-GCM for stored connector credentials.
- CSRF, CSP, HSTS, rate limits at IP/user/org levels.
- Critical actions require human approval; coding employees can only open PRs.
- `govulncheck`: 0 reachable vulnerabilities at the current pin.
- CodeQL security-extended; SBOM on release; gitleaks in CI.

## Compliance

- GDPR DSR export/erase endpoints; audit export.
- Data-processing agreement template in `docs/legal/`.
- Subprocessors: model providers and object storage are named per deployment.
- SOC 2 is not claimed; controls are documented rather than certified.

## Support and SLA

- Self-hosted: community support, best-effort.
- Hosted/custom: support tier and SLA are part of the order form.

## Pricing

- Coins for individuals.
- Per-seat teams.
- Custom deployment.
- Number of AI agents is a pricing dimension.
