# ADR-011: One product — workspaces, roles and one plan ladder

**Status:** Accepted (2026-09-24) · **Source:** Breno Master Documentation ADR-009
("One product"), 01_PRODUCT_STRATEGY §2 · **Migrations:** 075, 076

## Decision

Breno has no Personal or Enterprise edition. Every tenant is a **workspace**
that starts with one member and grows into a team and an organization.

- **Plans:** one ladder — `solo → team → organization → enterprise`
  (`organizations.plan`). Feature flags gate on the ladder (`min_plan`).
  Price points carried over unchanged from the previous public ladder
  (Solo $0, Team $19, Organization $45 per user/month, Enterprise custom);
  they remain a hypothesis until validated with customers (Master
  Documentation §15).
- **Roles:** one membership vocabulary — `owner | admin | member | viewer` —
  with exactly one owner per workspace (unique partial index). Ownership moves
  only by explicit transfer. Viewers are read-only (enforced in the auth
  middleware, not per route).
- **Authorization:** permissions come from the caller's membership role *in the
  active workspace*, read per request. `user_roles` only contributes the
  platform Super Admin role; it is never used to authorize inside a workspace.
- **Memory visibility:** `private` (owner only) or `workspace` (all members),
  enforced in the memory repository. What a person asks Breno to remember is
  private until shared.
- **UI:** one minimal shell for every workspace; admin surfaces are revealed
  by role through a single Workspace hub.
- `organizations.account_type` is kept for history only; code must not branch
  on it.

## Consequences

- Removing a member ends that membership only — never the account.
- A removed member's token stops working on their next request.
- Tables holding memory, decisions, actions and connector credentials are
  under RLS (076); background work scopes itself per workspace with
  `postgres.ScopeToOrg` / `postgres.WithOrgID`.
