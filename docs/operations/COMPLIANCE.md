# Compliance Posture & Control Mapping

This maps BrainersOS controls to SOC 2 Trust Service Criteria and GDPR
articles, with pointers to the implementing code/tests. It is evidence for an
audit, not a certification.

## GDPR

| Requirement | Article | Implementation | Evidence |
|-------------|---------|----------------|----------|
| Right of access | Art. 15 | `GET /api/v1/compliance/users/{id}/export` gathers profile, auth events, sessions, notifications | `compliance/dsr.go` · `compliance_integration_test.go` |
| Right to erasure | Art. 17 | `DELETE /api/v1/compliance/users/{id}` anonymizes PII (email/name scrubbed, status=erased), deletes sessions/notifications, scrubs auth-event PII | same |
| Data minimization / retention | Art. 5(1)(e) | retention CronJob purges expired sessions and old auth events (`infra/k8s/cronjob-retention.yaml`) | — |
| Security of processing | Art. 32 | RLS (023), TLS enforcement (H1.4), JWT/RBAC, at-rest via managed DB | migrations, `config` tests |
| Records of processing / audit | Art. 30 | `audit_logs`; `GET /api/v1/compliance/audit-export` | `dsr.go` |

Erasure uses **anonymization over destruction**: rows are retained for
referential integrity and security forensics with all personal identifiers
scrubbed — the accepted GDPR approach where a legal basis (audit, security)
requires retaining the record shell.

## SOC 2 Trust Service Criteria

| Criterion | Control | Implementation |
|-----------|---------|----------------|
| CC6.1 Logical access | RBAC role→policy→permission chain; deny-by-default | migration 017, `middleware/auth.go` |
| CC6.1 Tenant isolation | app-layer org scoping + Postgres RLS | Fix 4, H1.1/H1.2 |
| CC6.6 Boundary protection | TLS enforced, rate limiting, webhook HMAC | H1.4, H0.6, connector webhooks |
| CC6.7 Credential mgmt | golang-jwt, no fallback secret, bcrypt | H0.5-ish, `security/jwt.go` |
| CC7.2 Monitoring | Prometheus metrics + alerts + SLOs | H5.1 |
| CC7.2 Anomaly detection | audit-write-failure & webhook-rejection alerts | `brainers_alerts.yml` |
| CC7.3 Incident response | on-call runbook per alert | `RUNBOOK.md` |
| A1.2 Availability / recovery | tested backup + DR drill, crash recovery | H2.5, H2.3 |
| PI1 Processing integrity | grounding audit, injection defense, evidence-first refusal | H3.3, RAG eval |
| C1 Confidentiality | RLS, TLS, org-scoped everything | H1.x |

## Gaps (honest)

- Encryption at rest depends on the managed DB configuration (not enforced in
  code); document per deployment.
- SOC 2 Type II requires an observation period with collected evidence over
  time — this mapping is the control inventory, not the audit itself.
- HIPAA is out of scope until a BAA and PHI-handling review are done.

## Error tracking & data egress (R2)

Client/server error tracking (Sentry SDK) is **opt-in via DSN** — with no
`SENTRY_DSN`/`NEXT_PUBLIC_SENTRY_DSN` configured, the SDK never initializes
and nothing leaves the platform. When enabled, a `beforeSend` scrub strips
request cookies, headers, bodies, and query strings from every event, so
tenant documents, queries, and credentials cannot reach the vendor. Errors
only: `tracesSampleRate` is 0 and session replay is not installed.
