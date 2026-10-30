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

## High priority — set by the owner (2026-10-26)

### Connect AI closure — models reading Breno, writing compacted knowledge back approved in-AI

Owner decision from the 2026-10-27 digest. Full plan:
[`proposals/connect-ai-integration-closure.md`](proposals/connect-ai-integration-closure.md)
(decisions recorded there). Six threads: live OAuth proof against claude.ai/ChatGPT/Inspector;
two-phase MCP capture drafts (`capture_note` proposes → user approves in the Claude
conversation → `capture_confirm` executes; drafts also visible in the approvals machinery);
routines firing the seeded digest workflow + critic fails honest (not open) + `fetch`
returns the per-item summary; a small MCP prompts library; the CLI renamed `breno` with
real ask/search/capture/token commands, loopback OAuth sign-in and a goreleaser pipeline;
registry/one-click/SDK publishing last.

**What is verified to align (do not rebuild):** the OAuth 2.1 + DCR + consent server and
all 9 MCP tools (`interfaces/mcp/`); the Researcher→Writer→Critic→human-approval→Publisher
digest chain (`agent/application/agents/digest_agents.go`); the
prepare→confirm→execute idiom (`internal/actions`) the capture drafts reuse; the CLI's
stdio↔HTTP bridge with session replay (`apps/cli`); Go/TS SDKs covering the full token
surface.

**Blocking unknowns:** none hard — OAuth live proof is expected to surface small packet
discoveries; custom-scheme redirect URIs (`cursor://`, needed for deep links) are currently
rejected and need an explicit policy decision in Thread B.

Ordering: Thread B (prove live) → A (approval drafts) → C (digest trigger) → D → E → F.

### Social media / messaging handling (posting, commenting, replying, DMs)

Owner decision from the 2026-10-26 digest: social handling is high priority. This is
an extension of the governed **actions** layer, not a social scheduler — and one
platform (WhatsApp, Cloud API) is already ~80% wired.

**What is verified to align (do not rebuild):** the full
propose-→-policy-→-approval-→-execute-→-audit-→-coins lifecycle in `internal/actions`
(1-coin charge, risk registry, `observe|supervised|trusted` agent presets, four-eyes
for critical actions, append-only audit), plus drafting via `POST /actions/prepare`,
plus the connector-manifest honesty gate (`catalog_ingest_honesty_test.go`) for ingest
claims. Social verbs slot into these named patterns.

**What must be built first (blocks everything reactive/interactive):**

1. **Event triggers must actually execute.** The router matched triggers
   (`internal/events/router.go`) but only logs — matched entries launch nothing. No
   `Comment.Received` / `Mention.Received` / `Message.Received` event kinds exist; provider
   webhooks route to sync only, never the event bus. This same fix benefits every agent.
2. **Threaded replies.** No reply-to anywhere: Slack posting is channel+text (no
   `thread_ts`), Gmail send has no thread id, WhatsApp send has no reply context. The
   action schema and executors need a `reply_to`/thread field before " commenting" or
   "replying to message" is possible.
3. **Social connectors at zero.** Provider registry has no X, LinkedIn, Meta/Facebook,
   Instagram, Reddit, Discord, Telegram, Mastodon, Threads or Bluesky support. Only
   WhatsApp exists partially (signed inbound webhooks, link-code flow, `SendText` used
   for confirmations) — and even its `whatsapp_send` action is **registered without an
   executor binding**, so an approved action would fail honestly.
4. **Durable posting queue.** Executions are synchronous with no transport idempotency —
   acceptable for today's verbs, unacceptable for social where a retry must never
   double-post. Use the processing-jobs lease idiom (like `export_jobs`) and attach the
   post's provenance to the item on success.
5. **Rate card naming.** "AI reply/blog generation" has no cost category today (only
   agent runs and Ask are metered); name draft+send prices explicitly per ADR-014.

**Platform reality (official APIs only; personal-account automation is out):** X paid
tiers, LinkedIn page posting/comments, Meta Pages/Instagram Business after app review,
Reddit/Discord/Telegram/Mastodon/Bluesky open APIs. Respect global per-app rate limits —
the existing Redis token buckets already have the right (provider, org)+(provider,
global) shape.

**Stance (aligned with the product's honesty bar):** Social actions start **supervised**
and never ship `trusted` — public blast radius. Default is ingest + draft-first
(mentions/comments and DMs become knowledge; replies drafts for approval), not autonomous
publishing.

**What unblocks it:** owner decisions — platforms and order (recommend WhatsApp first,
then one of X/LinkedIn pages), scope (ingest+draft first vs publish first), and surfacing
decision for an agent trigger in the UI. The trigger wiring (1) is the first engineering
item and benefits all agents regardless of social.

**Related proposal:** [`proposals/connect-ai-knowledge-backflow.md`](proposals/connect-ai-knowledge-backflow.md)
— the same propose-capture thread on the inbound side (preserve AI conversations as
knowledge with provenance).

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
