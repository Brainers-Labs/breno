---
title: The admin portal
url: /
---

## What the admin portal is

The admin portal is Breno's internal monitoring and support tool, used by the Breno team and not by customers. It is a separate site with its own sign-in (password plus a time-based one-time code), its own sessions and its own audit trail. Signing in to the customer app does not give access to it.

## What each screen is for

- **Overview**: whether the platform is up, error rate and latency, queue depth, what changed today, and which alerts are firing.
- **Workspaces**: who uses Breno, how much and how recently. A workspace page shows counts, sources and billing. Operators can suspend or reactivate a workspace.
- **Users**: accounts, shown as metadata only.
- **Billing**: revenue by day, payments, coin balances and the ledger. Operators can grant coins with a written reason.
- **Ingestion**: which sources fail, how stale they are and which sync is stuck.
- **Usage**: model usage and cost against what a coin buys.
- **Security**: failed sign-ins and locked accounts.
- **Inbox**: messages sent from the website's contact form, which can be marked handled.
- **Audit**: everything an administrator did.

## Rules

Administrators see counts, statuses, timestamps and money, never the content of anyone's knowledge. Viewers can only look. Operators can act, but every action asks for a reason and a fresh one-time code, and is written to the audit trail. Suspending a workspace blocks its people and its API tokens at once.
