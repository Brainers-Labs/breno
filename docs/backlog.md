# Backlog

Deferred work, with why and what unblocks it. Newest first within each group; remove items
when done.

> **Plan of record:** [`mvp/feature-inventory-and-milestones.md`](mvp/feature-inventory-and-milestones.md),
> built out in [`mvp/IMPLEMENTATION_GUIDE.md`](mvp/IMPLEMENTATION_GUIDE.md).
>
> The 2026-10-06 MVP pivot narrowed the product to **Knowledge Preservation & Portability**.
> Much of what follows is therefore **out of MVP scope but not cancelled** — most visibly the
> agents, routines, workflows, skills and Teach Breno surfaces, which remain in the code,
> hidden, until the owner surfaces them again (see `AGENTS.md` §2).
>
> Work that is already scheduled lives in the phase plan, not here; the entries below are
> genuinely unscheduled. Items since picked up by a phase are marked inline.

Plan: [`mvp/feature-inventory-and-milestones.md`](mvp/feature-inventory-and-milestones.md). The earlier audit (2026-09-24) was removed on 2026-10-18 and is in git history.

## Needs the product owner

| Item | Needed | Notes |
|---|---|---|
| Real app connections (Google, Slack, GitHub App, Atlassian, Linear, Notion) | Developer-app keys in `infra/docker/nango/.env`, then `infra/docker/nango/setup-integrations.sh` | Redirect URL `<Nango server>/oauth/callback`. Until then only token-based GitHub can connect for real |
| Gmail sync in production | Decide on `GOOGLE_MAIL_READ` | `gmail.readonly` is a Google restricted scope: security assessment (CASA) before production |
| Mobile push real delivery | Apple Developer APNs key (.p8) → `APNS_KEY_ID`/`APNS_TEAM_ID`/`APNS_PRIVATE_KEY_PATH` in `.env`; Firebase project → `FCM_PROJECT_ID`/`FCM_SERVICE_ACCOUNT_JSON_PATH` in `.env`, plus `apps/android/app/google-services.json` | Device registry, real APNs/FCM senders, dispatch on approvals and routine failures, registration in both apps — all built (report §31). Silent no-op until these are filled in; every other feature works either way |
| Billing real payment delivery | A Stripe account → `STRIPE_SECRET_KEY`/`STRIPE_WEBHOOK_SECRET` in `.env`; a Paystack account → `PAYSTACK_SECRET_KEY` in `.env` | Coin wallet, both payment rails, checkout and webhook endpoints — all built (report §32). Silent 503 until these are filled in; wallet/ledger reads work either way |
| Billing product decisions (ADR-014's remaining open questions) | Starter coins? Plan tiers stay as limits on top of coins, or coins-only? Personal spending caps? | Currency/tax is resolved for Nigeria (ADR-014 addendum); other currencies beyond USD/NGN still open |
| Elastic License 2.0 legal read for Nango | Legal review before GA | Not blocking development (ADR-015) |

## Phase 5 (mobile) remainder

Fully built. Realtime voice (LiveKit) is deliberately deferred by the plan itself ("only after push-to-talk proves value"), not unfinished.

## Phase 6 (skills) remainder

- Bulk teaching: draft one skill from several recordings/sessions together.
- Detect overlapping or conflicting skills (two procedures for the same trigger).

## Phase 7 (enterprise/billing) — closed 2026-09-29

The billing core is built and tested: coin wallet, ledger, Stripe + Paystack rails, and real rate-card metering with reserve/settle and zero-balance enforcement (reports §32–33). Closed at that scope deliberately — the rest of Phase 7 is either blocked on the product owner or genuinely separate feature work, not a gap in what shipped:

- Web/mobile wallet UI — backend's ready (`GET /billing/wallet`, `GET /billing/packs`, `POST /billing/checkout`), no page or screen calls it yet.
- Rate card tuning (every price is still a provisional placeholder) — needs real cost data, not more wiring.
- Voice transcription has no real idempotency key (no persisted record to anchor one to) — a lost-response client retry can double-charge. Low priority.
- Real payment delivery and the remaining ADR-014 product questions — see "Needs the product owner" above.
- Custom roles + permission-matrix UI, 2FA enforcement, sessions UI, outcome analytics, OpenTelemetry end-to-end traces, credential re-seal job and rotation, load tests, threat-model refresh — none of this is started; pick it up as its own effort when it's next.
  *Since scheduled:* OpenTelemetry end-to-end traces → Phase 10E; credential re-seal job and rotation → Phase 10F; the 1,000-connection load test → Phase 9C. Custom roles, sessions UI and outcome analytics remain unscheduled. (MFA and session revocation themselves shipped — MVP inventory M8.)

## Engineering follow-ups

- `apps/web/e2e/settings-smoke.spec.ts` registers users on whatever answers at `localhost:8080`: make it opt-in (an explicit `E2E_API_URL`).
- Retire native OAuth adapters app by app once real Nango connections replace them (the syncing code stays; only its auth goes).
- Bulk review for large MCP servers (suggested risk from tool verbs, applied only on confirmation).
- MCP: resources and prompts; OAuth dynamic client registration for servers Nango doesn't cover; session reuse.
- Routines: delivery beyond notifications, calendar view of upcoming runs, event triggers (for example "after a meeting ends").
- Temporal for long-running multi-step workflows (05 §Workflow strategy); routines and connector scheduling stay DB-driven until then.
- Context engine (Phase 3 remainder): contradictions across different keys; a verification workflow; "what changed" over documents and graph; persisting packets with workflow runs; version history on the web Memory page.
- Knowledge decay (07 §9): stale policies, unused procedures, revalidation requests.
- MCP servers as knowledge sources (ingest MCP *resources*, not just call tools) — post-MVP unless the 1,000-source target needs it (MVP inventory M3).
