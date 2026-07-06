# Tenant Isolation Specification

## Company Brain — Phase 2.10

---

## 1. Context Boundaries & DB Isolation
To ensure strict security and prevent data leaks between corporate tenants:
- Every table carrying organizational data carries an `org_id` foreign key.
- DB queries always bind on `org_id` extracted from the verified identity context.
- Soft-deletions operate by flagging `deleted_at` so records remain in context but bypass active index maps.

---

## 2. API Level Tenant Contexts
The unified `AuthMiddleware` verifies that the active token's `org_id` matches request constraints:
- `RequestContext` binds the verified tenant context to the HTTP Request.
- User invitations, audits, and settings configurations operate exclusively within the bound `org_id` boundary.
- Cross-tenant requests immediately trigger a `403 Forbidden` response.
