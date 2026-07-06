# Service Account Specification

## Company Brain — Phase 2.10

---

## 1. Machine Identities & Integration
Service Accounts bypass standard human authentication routes. They enable third-party connectors (Slack, GitHub, Notion, CI/CD pipelines) to authenticate programmatically:
- **No human credentials**: Service accounts carry no passwords or email verification paths.
- **Organization boundaries**: Every service account belongs strictly to one organization and is validated inside multi-tenant middlewares.

---

## 2. Granular Permissions Mapping
Unlike users who inherit global roles, service accounts have access mapped using dedicated join tables:
- `service_account_permissions` stores resource-based permission associations (e.g. `documents:read`, `search:query`).
- Middlewares query service account identities in O(1) time and enforce standard policy scopes.
