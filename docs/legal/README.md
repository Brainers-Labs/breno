# Legal pages

Three public documents live in the web app:

| Route | File |
| --- | --- |
| `/privacy` | `apps/web/app/privacy/page.tsx` |
| `/terms` | `apps/web/app/terms/page.tsx` |
| `/cookies` | `apps/web/app/cookies/page.tsx` |

They share one layout — `apps/web/components/legal/legal-document.tsx` — so they cannot
drift apart in tone, spacing, or the date they claim. Sections are numbered in the text
rather than by the component, so reordering a section means renumbering it by hand.

## This text has not been reviewed by a lawyer

It was written by an engineer against what the code actually does. It is a truthful
description of the product's behaviour, and it is **not** legal advice. Before an instance
is offered to anyone outside the organization that built it, a qualified person should read
these pages, and the operator should satisfy themselves that they are adequate for the
jurisdiction and the customers they apply to.

Two things in particular are placeholders that only the operator can fill in, and an
unfilled bracket is meant to be conspicuous — it is a bug in the storefront, not a variable.

## Placeholders

Every `[BRACKET]` in the three pages, and what it needs:

| Placeholder | Where | What it needs |
| --- | --- | --- |
| `[LEGAL ENTITY]` | privacy §1 | Registered name of the entity operating a hosted instance |
| `[REGISTERED ADDRESS]` | privacy §1 | Its registered address |
| `[PRIVACY CONTACT EMAIL]` | privacy §7, §11; cookies §6 | A monitored inbox for data-protection requests |
| `[HOSTING REGION]` | privacy §8 | Where a hosted instance runs |
| `[JURISDICTION]` | terms §12 (twice) | Governing law and the courts that hear disputes |
| `[LEGAL CONTACT EMAIL]` | terms §13 | A monitored inbox for contract questions |

For a **self-hosted** instance the entity, address, region and contacts are the operator's,
and it is the operator's copy of these pages that its users read. The upstream text keeps
the brackets.

## How they are wired

- `apps/web/middleware.ts` lists `/privacy`, `/terms` and `/cookies` in `PUBLIC_ROUTES`.
  Without that they redirect to `/login`, and a policy only signed-in users can read is not
  a policy — the person who needs it most is the one deciding whether to sign up.
- The login and register footers link to all three. Those footers previously carried
  `href="#"` links — *Documentation*, *Security & Privacy* and *Status* on the login page,
  *Documentation*, *Security* and *Terms* on register. None of those targets existed, so they
  were replaced rather than left as controls that do nothing. If a status page or a
  documentation site is ever published, it can be added back with a real `href`.
- The pages themselves cross-link, so a reader who arrives at one can reach the others.
- `apps/landing` is an empty scaffold on this branch (directories only; no source files), so
  there is no landing footer to wire. When it acquires source, it needs the same three links.

## What the wording is grounded in

The text does not describe intentions; it describes behaviour that can be re-checked. If a
claim here stops matching the code, the code is right and the page is a bug.

| Claim | Where it comes from |
| --- | --- |
| Two cookies, `token` (HttpOnly, SameSite=Lax, 24h) and `refresh_token` (HttpOnly, Path=`/api/auth`, 14d) | `apps/web/lib/server/backend.ts` |
| `sirmx_edition` is never set, only cleared on logout | `clearEditionCookie`, same file |
| The session token never touches `localStorage` | grepped — no writer exists |
| The browser storage keys named in the cookie notice | `lib/auth.ts`, `components/providers/theme-provider.tsx`, `components/layout/settings-modal.tsx`, `components/shell/sidebar.tsx`, `app/(dashboard)/library/page.tsx`, the PWA components |
| Trashed items purged after 30 days, with everything derived from them | `internal/application/hygiene/service.go` (`graceDays = 30`) |
| Sync history 30 days, finished sync jobs 90 days | `internal/connector/infrastructure/sync_queue.go` `Sweep`, called by `scheduler.go` |
| Credentials encrypted with AES-256-GCM | `internal/connector/infrastructure/credential_*` |
| Row-level security enforces tenancy in the database | `migrations/postgres/100_rls_everywhere.sql`, `postgres/rls_pg_test.go` |
| Export and account deletion are self-service | the export worker and `DELETE /me` exercised by `apps/web/e2e-live/lifecycle.spec.ts` |
| Search history, reasoning traces and memory records are not swept on a timer | `hygiene.PurgeExpired` touches only trashed documents |

## What the operator still has to produce

These pages are the reader-facing half. They are not a compliance programme, and they
deliberately do not invent documents that do not exist:

- A **subprocessor list**, if the instance is hosted — the privacy policy points at it
  rather than naming vendors the operator may not use.
- A **data processing agreement** for business customers.
- A **security page** describing controls in more depth, if one is wanted.
- A **cookie table update**: if anyone adds analytics, advertising or any third-party embed,
  the cookie notice stops being true and a consent mechanism becomes necessary. Today there
  is nothing to consent to, which is why the product shows no banner.
- A **DPIA / records of processing**, if the operator's jurisdiction requires them.
