# Breno Security Architecture

## 1. Security objective

Breno should be designed so that an AI agent cannot bypass organizational authorization simply because the model can reason about an action.

## 2. Security layers

```text
Identity
  ↓
Tenant isolation
  ↓
Role / Permission
  ↓
Memory authorization
  ↓
Tool authorization
  ↓
Risk policy
  ↓
Approval
  ↓
Execution
  ↓
Audit
```

## 3. Multi-tenancy

Every data object should be tenant-aware.

Minimum boundary:

`organization_id`

Where needed:

`workspace_id`

Use database-level controls such as PostgreSQL Row Level Security for sensitive tenant and role boundaries.

## 4. RBAC and ABAC

Use RBAC for broad roles:

- owner
- admin
- manager
- member
- viewer

Use attribute-based rules for context:

- team
- project
- data classification
- employment role
- geography
- environment
- action risk

## 5. Memory permissions

Memory should carry a sensitivity classification.

Examples:

- public
- internal
- confidential
- restricted
- highly restricted

Access decisions should consider:

`user + workspace + team + role + memory sensitivity + purpose`

## 6. Secrets

Do not store raw OAuth secrets in ordinary application tables.

Use a dedicated secret-management system or encrypted secret store with KMS-backed encryption.

## 7. Audit

Audit every meaningful action:

- actor
- agent
- tenant
- timestamp
- source
- tool
- action
- arguments hash or safe representation
- policy decision
- approval
- result
- error

Do not log sensitive raw payloads unnecessarily.

## 8. Data lifecycle

Support:

- retention policies
- deletion
- export
- correction
- archival
- tenant offboarding

## 9. Model security

Treat model output as untrusted input.

Defend against:

- prompt injection
- tool poisoning
- malicious documents
- indirect prompt injection
- data exfiltration
- over-permissioned agents

## 10. Connector security

Every connector must specify:

- scopes
- allowed operations
- risk
- data classification
- token lifetime
- revocation behavior

## 11. Policy engine

OPA is a strong candidate for policy-as-code.

Use it for decisions such as:

- can this user access this memory?
- can this agent call this tool?
- does this action require approval?
- is this action permitted in this workspace?

Enforcement must happen at the actual service and data boundaries too.

## 12. Enterprise roadmap

Future requirements may include:

- SSO/SAML
- SCIM
- customer-managed keys
- regional data residency
- advanced audit export
- retention controls
- compliance evidence
- private deployment options

Do not claim certifications before they actually exist.
