# ADR-020: An internal admin and monitoring portal

**Status:** Phases 1 and 2 built (2026-10-15): `apps/admin`, `internal/platformadmin`, migration 102. See [admin-portal.md](../runbooks/admin-portal.md). Phases 3 and 4 are not built.
**Scope:** an internal tool for the Breno team: monitoring, support and billing operations. It is deliberately not the
enterprise admin console that customers will get later; that comes after this has proved which controls matter.

## What the iSchool portal is (assessed 2026-10-15)

`~/Desktop/iSchool/apps/platform-admin` is a small Next.js app (about 1,400 lines: a login page and one 690-line
dashboard) over a handful of `/platform-admin/*` routes on iSchool's Go API.

**What it does:** sign in; list organizations with plan and status; onboard an organization; suspend or reactivate one;
list payments, record a manual payment, create a Paystack payment link; work an inbox of onboarding requests.

**What it gets right, and we should copy:**
- A **separate, parallel auth path**. Platform admins are their own table, with their own session table and their own
  cookie name, and are never routed through tenant RBAC. A tenant token can never satisfy an admin route.
- Session tokens are stored **hashed**; forced password change on first login; admins are created by a seed command, not
  a sign-up form.

**What it lacks, and a Breno portal must not:**
- **No monitoring at all.** No health, errors, queues, usage or cost. It is an operations form, not a monitor.
- **No audit trail of admin actions**, no MFA, no roles (every admin can do everything), no step-up for destructive
  actions such as suspending an organization or recording money by hand.
- The browser calls the API directly with cookies, so the API needs CORS for the admin origin and the cookie crosses
  origins. Breno's web app already avoids this with a server-side BFF; the portal should too.
- One page holds everything, with no tests.

## The constraint that shapes Breno's design

Breno enforces **Row-Level Security**: the API connects as `brainers_app`, and every query is scoped to one workspace.
A portal that lists workspaces and their usage has to read across tenants, and that must be done deliberately, not by
loosening RLS:

1. **Operators see metadata and aggregates, never knowledge.** The portal never reads document text, answers, chat or
   graph content. It sees counts, statuses, timestamps, sizes, error codes and money. This matches the product promise
   ("your knowledge stays with you") and keeps the portal out of scope for most data-protection questions.
2. Cross-tenant reads go through a **dedicated database role (`brainers_platform`) that can only `SELECT` from a fixed
   set of views**, each of which exposes only the columns the portal needs. No table grants, no write grants. Writes
   (suspend, grant coins) go through the API's existing services so the usual rules and the audit trail apply.
3. Support access to a workspace's content, if it is ever needed, is a separate **break-glass** feature: time-boxed,
   consented by the owner, loudly audited. Not in v1.

## Design

**Where it lives.** A new app, `apps/admin` (Next.js, same design tokens), deployed as a third Vercel project at
`admin.breno.ng`, anticipated by `docs/runbooks/vercel-deploy.md`. It uses a server-side BFF like `apps/web`: the browser
only talks to the portal's own origin, and the portal's server talks to the API. Not linked from the public site,
`noindex`, and behind Vercel's own deployment protection as a second gate.

**The API.** A `platformadmin` package under `/platform-admin/*`:
- tables `platform_admins`, `platform_admin_sessions` (hashed tokens, 8 h, 30 min idle) and
  **`platform_admin_audit`, append-only** by the same trigger approach as `audit_logs` (migration 101);
- **TOTP MFA required** (the API already has MFA code), login rate limiting, a seed command for the first admin;
- roles from the start, even if v1 has two: `viewer` (read-only monitoring) and `operator` (support and billing actions).
  Destructive actions need a **step-up** (re-enter password or TOTP) and a written reason, which goes in the audit row;
- every request that returns personal data (user lists) writes an audit row too.

**What it shows, in the order it is worth building:**

| Area | Answers | Source that already exists |
|---|---|---|
| **Overview** | Is it up? Error rate, p95 latency, queue depth, what changed today | `/health/deep`, `/metrics` and the Prometheus rules in `infra/monitoring`; `event_dlq`, `processing_jobs`, `sync_jobs` |
| **Workspaces** | Who is using it, how much, how recently; suspend or reactivate | `organizations`, `organization_members`, document and source counts, `usage_events`; needs a `suspended_at` column |
| **Billing** | Revenue by day, failed or stuck payments, coin balances, manual grants and refunds | `coin_wallets`, `coin_ledger`, `webhook_events`, the Paystack verify call; `Grant` already records a reason and who granted it |
| **Ingestion** | Which sources fail, how stale, which sync is stuck; Nango reachable | `connector_health`, `sync_jobs`, `sync_logs`, `event_dlq` |
| **AI usage and cost** | Cost per answer against what a coin buys, so the rate card can be tuned with real data (ADR-014) | `usage_events`, the metering package |
| **Security** | Failed sign-ins, locked accounts, unusual spikes | `authentication_events`, `mfa_challenges` |
| **Inbox** | Contact-form messages and sign-up questions | the contact form only emails today; persist it in a `contact_messages` table |
| **Switches** | Feature flags and system configuration | `feature_flags`, `system_configuration` |
| **Admin audit** | What every operator did | `platform_admin_audit` |

**The numbers to watch first** (the reason the tool exists): sign-ups per day; activation (a first item added within a day);
weekly active workspaces; items ingested; questions asked; answer latency p50 and p95; share of answers with a citation;
refusal rate; model error rate; sync success rate; coin purchases and conversion; cost per answer; gross margin.

**Alerts.** Prometheus rules already exist. The portal shows what is firing, and critical alerts also email the team
through Resend. An API that is down cannot report itself, so add an external uptime check (any free monitor) on
`/health/ready`; the portal is for diagnosis, not for noticing.

## Phasing

1. **Foundations and read-only monitoring.** Migration for the admin tables, auth with MFA, audit, the platform database
   role and views, `apps/admin` shell; Overview, Workspaces list and detail, Users list, Billing ledger.
2. **Operations.** Ingestion and queue monitors, usage and cost, payment reconciliation and stuck-payment recovery,
   manual coin grants with reason, suspend and reactivate, Inbox.
3. **Support depth.** Resend verification and password-reset emails, deletion and export request queues, feature
   flags, alert feed.
4. **Enterprise readiness, only when a customer asks.** Per-customer roles and SSO, owner-consented support access,
   SLA reporting, per-workspace usage exports.

## Consequences

- The portal costs one new Vercel project and one small API package; no new datastore.
- Because it reads through views, adding a screen means adding a view: slower than a superuser query, deliberately.
- Keeping content out of the portal means some support questions ("why did this answer say that?") cannot be answered
  from it. That is the cost of the promise, and the break-glass feature is the future answer.

## Open decisions for the owner

1. Who gets access at first (names), and whether TOTP is enough or a hardware key is wanted.
2. Whether operators may suspend a workspace unilaterally, or need a second person.
3. Whether the contact form should start persisting messages now.
