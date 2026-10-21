# The internal admin portal (Breno Console)

The tool the Breno team uses to see how the platform is doing and to help customers. Design and reasoning:
[ADR-020](../adr/adr-020-internal-admin-portal.md). It is internal: customers never see it, and it is a separate
site from the product and the marketing site.

| | |
|---|---|
| Frontend | `apps/admin` (Next.js), its own Vercel project, at `admin.breno.ng` |
| Backend | the same Go API as the app, under `/api/v1/platform-admin/*` (package `internal/platformadmin`) |
| Data | a read-only database role that sees **metadata and aggregates only**; never document text, answers or chat |

## What it shows

| Page | What you learn |
|---|---|
| **Overview** | Is the API up; Postgres, Neo4j and Redis status; requests, errors and p95 latency per minute; answer outcomes; headline totals; queue depths; **alerts** derived from all of it. Refreshes every 30 seconds. |
| **Workspaces** | Every workspace with members, documents, sources, coin balance, questions in 30 days, last activity. One workspace in full: members, usage, sources, recent syncs, coin ledger. |
| **Users** | Accounts: status, email verified, 2FA, sign-ins, last sign-in. |
| **Billing** | Revenue by day and currency, coins purchased, spent, granted and refunded, wallets that are empty or low, and the whole ledger. |
| **Ingestion** | Sources that are failing or stale, failed syncs, document jobs stuck over an hour, dead-letter events, failed exports, and health by app (Slack, Drive and the rest). |
| **Usage** | Sign-ups per day, questions per day, model tokens, top workspaces. |
| **Security** | Failed and successful sign-ins by day, recent failures, and addresses with repeated failures. |
| **Inbox** | Messages from the website's contact form, saved here as well as emailed. |
| **Admin audit** | Everything every administrator did, sign-ins included. |

**What it cannot tell you, honestly:** request and latency figures are counted in the API process since it last
started (one sample a minute), not kept across restarts or replicas; for that history point Grafana at `/metrics`
(`infra/monitoring`). A Paystack payment that never reached Breno does not appear anywhere, because there is no
record of the attempt; reconciling against Paystack's own dashboard is still manual. Model **cost** is not shown,
only tokens, because the portal does not know prices yet.

## Using the console

- **Look.** The product's palette and type (Inter and Inter Tight) on a flat canvas: no gradient and no aurora anywhere in this
  app, those belong to the marketing surfaces. Status is always an icon and a word, with the colour only reinforcing it.
  Colours come from `packages/design-tokens` and nothing else; `scripts/check-colors.mjs` now covers this app too.
- **Light or dark.** The moon/sun button in the sidebar (top bar on a phone) switches and remembers the choice in that
  browser. With no choice saved it follows the system.
- **Jump to a page.** `Ctrl K` (`Cmd K` on a Mac) opens a box: type part of a page's name, `Enter` goes there. It only
  navigates; it reads and changes nothing.
- **Export CSV.** The workspace list and the billing ledger have an *Export CSV* button that saves the rows on screen,
  as shown. Tables of personal data (users, security, inbox) deliberately do not: opening those pages is recorded in the
  admin audit, and a download would not be.

## Who can do what

- **viewer**: everything above, read-only.
- **operator**: also **suspend and reactivate a workspace**, **grant coins**, and mark inbox messages handled.
  Each action needs a written reason (10 characters or more) **and a fresh code from the operator's authenticator**,
  and is recorded in the audit with who, what, which workspace and why.

A suspended workspace's members and API tokens are refused (`WORKSPACE_SUSPENDED`) until it is reactivated.
Members can still sign out and switch to another workspace. Coin grants name the operator in the ledger entry.

## Security model

- Administrators are their own accounts: not workspace members, no workspace token, never routed through
  workspace permissions.
- **Sign-in is password then a second factor, always.** The first sign-in must change the one-time password and enrol
  an authenticator app (and shows ten recovery codes once). Five wrong passwords lock the account for 15 minutes;
  a challenge allows five tries.
- Sessions last 8 hours and end after 30 minutes without use; changing a password signs out every other session.
- The browser never talks to the API. The portal's server does, with the session in an httpOnly, same-site-strict
  cookie. The site is not framed, not indexed and not cached.
- Reads go through views (`platform_*_v`, migration 102) owned by the migrating superuser, read by the role
  `brainers_platform`, which has no grant on any customer table. A test pins that.
- Pages that hold personal data (users, security, inbox, a workspace's members) write an audit row when opened.
- The audit is append-only in the database: updates, deletes and truncation are refused for every role.

## Set it up

**1. API side (once).** The backend deploy already handles it: `./deploy.sh init` generates `PLATFORM_DB_PASSWORD`,
and `./deploy.sh up` runs migration 102 and gives the role its password. Without that password the API leaves the
portal off (the log says so).

**2. Create the first administrator** (there is deliberately no sign-up page):

```bash
cd breno/infra/deploy
./deploy.sh admin-create you@breno.ng "Your Name" operator    # or: viewer
```

It prints a one-time password, once.

**3. The frontend**, a third Vercel project:

```bash
npx vercel@64.0.2 project add breno-admin
# Settings, General: Root Directory = apps/admin ; framework Next.js
```

Environment variable on that project: `ADMIN_API_URL=https://api.breno.ng`. Domain: `admin.breno.ng`. Then add the
repository secret `VERCEL_PROJECT_ID_ADMIN`; until it exists the deploy workflow skips the admin app.
Also turn on **Deployment Protection** for the project (Vercel's own login in front of ours): it is a second gate.

**4. First sign-in** at `https://admin.breno.ng`: email and the one-time password, set your own password, scan the
QR code with an authenticator app, enter the code, save the recovery codes.

## Adding people

```bash
./deploy.sh admin-create colleague@breno.ng "Colleague" viewer
```

Give people `viewer` unless they need to act. To remove someone, set `disabled_at` on their row
(`./deploy.sh psql`); their sessions stop working immediately.

## Local development

```bash
# an API running with migration 102 applied; then
npm --prefix apps/admin install
ADMIN_API_URL=http://localhost:8080 npm --prefix apps/admin run dev      # http://localhost:3333
go run ./apps/api/cmd/seed-platform-admin -email you@example.test -role operator   # from apps/api
```

Outside production, the API reads through its own pool when `PLATFORM_DB_PASSWORD` is unset, so a developer stack
works without extra setup (the views still limit what is read).

## What was verified

Against a stack brought up in production mode: the whole sign-in (password, QR enrolment, recovery codes, forced
password change), every console page rendering real data, a suspension made from the UI **and then enforced by the
real API** (the customer got `WORKSPACE_SUSPENDED`), and the audit recording it. Automated tests cover the sign-in,
lockout, recovery codes, idle expiry, the append-only audit, the read role's limits, the views holding no content
columns, role gating, the reason-and-code requirement, coin grants (once, naming the operator), and the contact
form. Each security rule was broken on purpose to confirm its test fails.
