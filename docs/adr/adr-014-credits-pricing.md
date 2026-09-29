# ADR-014: Credits ("coins") pricing

**Status:** Accepted in principle (2026-09-25); wallet/ledger, payment rails and rate-card metering all implemented (2026-09-29, see addenda below).
**Supersedes:** the per-seat price points in ADR-011.

## Decision (product owner)

- Breno is paid for with **coins** instead of per-seat subscriptions.
- The minimum purchase is **US$5**.
- **Coins never expire.**
- Coins are consumed according to actual usage.

The Master Documentation doesn't set a pricing model; it only warns that usage should
reflect value and not *only* tokens (02 §Usage). The rate card below follows that: it
prices outcomes people recognise (an answer, an agent run, a sent action) and keeps model cost
as the floor, not the headline.

## Design

**Unit.** 1 coin = US$0.01, so the $5 minimum buys 500 coins. Coins are integers, so there's
no fractional-coin rounding. Packs are linear to start ($5, $20, $50, $100 and a custom amount); a
bonus for bigger packs is a later pricing call.

**Wallet.** A wallet belongs to a **workspace**: a team spends from one balance.
- Owners and admins buy coins.
- Every member's usage draws from it.
- A Solo workspace is simply a wallet of one.

**Ledger, not a counter.** `coin_ledger` is append-only:

| Entry | Sign | Source |
|---|---|---|
| `purchase` | + | Stripe Checkout (one-time payment), keyed by the Stripe event ID |
| `grant` | + | Promotions or a support credit, with a reason and who granted it |
| `usage` | − | A metered event (below), keyed by the event's idempotency key |
| `refund` / `reversal` | ± | A failed operation or a Stripe refund |

- The balance is the sum of the ledger, cached on the wallet row and updated in the same
  transaction.
- Every entry is idempotent, so a replayed webhook or retried job never double-charges.
- Purchases have no expiry field: coins never expire.

**What consumes coins (initial rate card, to be tuned with real cost data).**

| Usage | Price | Why |
|---|---|---|
| An answer (Ask), briefing or document summary | 1 coin, plus model cost above a threshold | Everyday value; cheap enough to use freely |
| An agent run | Model tokens at cost × margin, minimum 2 coins | Varies widely with the task |
| An executed connector action | 1 coin | Priced per outcome (a sent message or a filed issue) |
| Voice transcription | Per minute at cost × margin | Pass-through cost |
| Document ingestion and embedding | Per MB or per page at cost × margin | Pass-through cost |
| Reading, search, viewing memory and approving | Free | Using what you already own must never be blocked |

**Metering → charging.**
- The existing metering package already records events (`agent_run`,
  `agent_cost_micro`, …); it becomes the single place usage turns into `usage` ledger entries.
- Expensive operations (agent runs) **reserve** an estimate before starting and **settle** at the actual
  amount, so a workspace can't go negative mid-run.
- Cheap operations charge after they succeed.
- A failed operation is not charged.

**Zero balance.**
- Coin-consuming operations are refused with a clear message and a link to buy coins.
- Free operations keep working.
- Approvals already granted still execute: the coin was reserved when the action was proposed.

**Visibility.** A wallet page shows the balance, purchases and usage by person, agent and day.
Agent runs and approvals show their coin cost, and a low-balance notification goes to owners and admins.

## Open questions (product owner)

1. Do new workspaces get free starter coins, and how many?
2. Do the Solo, Team and Organization plans remain as limits tiers (seats, storage, SSO) with coins on
   top, or does every workspace become the same product paid only in coins?
3. Should individual members be able to have a personal spending cap inside a workspace wallet?
4. ~~Currency and tax handling beyond USD (Stripe Tax?).~~ **Resolved for Nigeria, 2026-09-29** — see
   the addendum below. Other currencies beyond USD/NGN remain open.

## Consequences

- The per-seat price points in ADR-011 and on the pricing page are superseded. The pricing page and
  the metering caps (currently "Solo plan limits") change when this is built.
- Coins are a liability until spent: purchases are recorded as deferred revenue and usage as recognised
  revenue, which the ledger supports directly.

## Addendum: Nigeria pricing and payment rail (2026-09-29)

Researched before deciding, not assumed:

- **Stripe doesn't reliably process Nigerian cards.** This is the actual blocker, not a nice-to-have —
  it's the exact friction OpenAI's Nigerian ChatGPT customers hit, forcing a workaround via USD virtual
  cards. **Paystack** is the standard fix for Nigerian SaaS specifically: native NGN settlement to
  Nigerian banks, developer-friendly, and supports one-time payments (matching the coin-purchase model
  directly, no subscription machinery needed).
- **PPP-adjusted pricing, not a raw FX conversion.** SaaS pricing research consistently places Nigeria
  in a "Tier 3" (~50%) discount bracket. A Naira coin pack should be a genuinely cheaper product, the
  way OpenAI's ChatGPT Go (~$4.50–5/mo, NGN-billed) undercuts ChatGPT Plus rather than just converting
  its price — not ₦5 × today's exchange rate.
- **Nigeria's VAT-on-digital-services law is now in force.** The NRS began enforcing 7.5% VAT on
  non-resident digital service providers (SaaS named explicitly) from 2026-01-01 — the same rate
  OpenAI now adds to Nigerian invoices. Paystack checkouts add this on top of the pack price as its own
  line, never folded in silently.
- **The naira is calmer than 2023–2024 but still not something to lock in indefinitely** — it traded
  roughly ₦1,350–1,430/$1 through 2026 after a severe prior devaluation. NGN pack prices should be
  revisited periodically (quarterly is a reasonable cadence), not set once and forgotten.

### Delivered

`internal/billing` (migration 086, `coin_wallets`/`coin_ledger`): an append-only ledger is the source
of truth, with the wallet's cached balance kept in sync in the same transaction as every ledger
insert. Every write (`Purchase`/`Grant`/`Debit`/`Refund`) is idempotent by `(org_id,
idempotency_key)`, so a retried webhook or job can never double-post. `Debit` checks the balance under
a row lock (`SELECT ... FOR UPDATE`) inside the same transaction as the write, so concurrent spenders
can never overspend a wallet — verified with a real concurrency test (20 concurrent debits against a
balance that can only satisfy 10 of them; exactly 10 succeed, balance lands at exactly 0, never
negative).

- **Stripe** (USD/global): one-time Checkout Sessions via the official `stripe-go` SDK — added as a
  real dependency rather than hand-rolled, since Stripe's webhook signature scheme (timestamped
  HMAC-SHA256 with a tolerance window) is exactly the kind of security-critical wire format better
  handled by a vetted library than reimplemented.
- **Paystack** (NGN/Nigeria): a thin hand-written REST client — Paystack has no official Go SDK, and
  its API (`transaction/initialize`, `x-paystack-signature` webhook header) is a small enough surface
  that hand-writing it and verifying the signature scheme with a real HMAC round-trip test was more
  certain than trusting an unfamiliar third-party wrapper.
- Both rails are entirely optional: no keys means that currency's checkout is unavailable (`GET
  /billing/packs` simply omits it, `POST /billing/checkout` returns 503 `PAYMENTS_NOT_CONFIGURED`
  rather than failing oddly), not a startup failure — same degrade pattern as every other integration
  in this codebase.
- `POST /devices`-style registered-but-inert webhook routes (`/billing/webhooks/stripe`,
  `/billing/webhooks/paystack`) so the URLs are stable once real keys and dashboard webhook
  configuration exist.
- `POST /billing/checkout` is owner/admin-only — spending the workspace's money is an administrative
  act, the same reasoning `agentdefs` already uses for granting an agent authority.

### Not delivered as of the first pass (2026-09-29) — closed by the addendum below (also 2026-09-29)

~~The metering→ledger wiring for the rate card~~, ~~reserve/settle for agent runs~~ and ~~zero-balance
enforcement~~ are now done — see "Addendum: rate-card metering" below.

### Still not delivered

- **Web/mobile wallet UI** — the backend (`GET /billing/wallet`, `GET /billing/packs`, `POST
  /billing/checkout`) is ready to build against; no page or screen calls it yet.
- **Starter coins, plan-tier interaction, personal spending caps** — open questions 1–3 above, still
  unanswered.
- **Real payment delivery** — needs the product owner's actual Stripe and Paystack accounts (see
  `.env.example`'s "Coin wallet billing" section for exactly which keys and where to get them).
  Everything short of that — ledger correctness under concurrency, webhook signature verification
  against real HMAC computations, checkout request shape against real HTTP test servers, the reserve/
  settle/refusal logic under a real wallet, the full backend test suite (93 packages) — was verified for
  real.

## Addendum: rate-card metering, reserve/settle and zero-balance enforcement (2026-09-29)

Closes the gap the first addendum flagged. Every operation on ADR-014's original rate card now debits
the ledger for real, through each service's own narrow `Billing` interface (structurally satisfied by
`*billing.Service`, so none of these packages take a dependency on the billing package itself — the
same pattern this codebase already uses for `Notifier`, `Roles`, and every other optional integration).
All six `SetBilling` calls are wired in one place in `bootstrap.go`, each individually optional.

| Operation | Charge | Where | Enforcement |
|---|---|---|---|
| An answer (Ask, streaming or not) | 1 coin, charged after success | `answer_service.go`, both the full pipeline and the conversational-reply path | Refused *before* generation starts if the wallet can't cover even 1 coin — `search_handler.go`'s `Ask`/`AskStream` check balance first, so a broke workspace never burns a real model call on a request it can't pay for. `402 INSUFFICIENT_COINS` |
| An agent run | **Reserve/settle**, per the original design: 2 coins reserved *before* the task is even saved (`orchestrator.submit`); settled once actual cost is known (`runTask`) — extra debited if `cost × margin` exceeds the reserve, nothing extra if it doesn't (the reserve is a floor), full reserve **refunded** if the run fails ("a failed operation is not charged") | `orchestrator.go` | A workspace that can't cover the 2-coin reserve never gets a task queued at all — `SubmitTask`/`SubmitGovernedTask` return an error before `SaveTask` runs, so there's no ghost task left behind |
| A connector action | 1 coin, charged after successful execution | `actions/service.go`'s `execute()` | **Not** refused for insufficient balance — the action was already approved by a person, and ADR-014 is explicit that "approvals already granted still execute." Charging is best-effort/logged instead |
| Voice transcription | 1 coin/minute (`⌈duration/60⌉`, min 1), charged after success | `voice_handler.go` | Refused before transcribing if balance is 0. Known gap: no persisted transcription record exists to key an idempotency check off, so unlike every other charge in this codebase a client-side retry after a lost response can double-charge — accepted for now (single-minute charges), flagged in the code rather than silently present |
| Document ingestion | 1 coin/page (min 1), charged after success | `document_ingestion_service.go` | Not gated on a pre-check (page count isn't known until after extraction); charged post-success, best-effort |
| Reading, search, viewing memory, approving | Free | (nothing to wire — no charge exists) | — |

The per-answer and per-agent-run and per-page prices, and the `agentRunMarginMultiplier` (currently
2×), remain exactly as provisional as the rest of the rate card — ADR-014 flagged all of it as "to be
tuned with real cost data" from the start, and nothing here changes that; this closes the *wiring* gap,
not the *pricing* one.

### Testing

New tests for the two genuinely novel pieces of logic (not just "call Debit somewhere" — the reserve/
settle/refusal state machine and the pre-generation balance gate):

- `orchestrator_billing_test.go` (4 tests, real `Orchestrator` + a wallet-backed fake): a run costing
  more than the reserve settles the extra; a run costing at or under the reserve settles nothing extra;
  a failed run refunds the full reserve; a workspace that can't cover the reserve gets no task at all
  (verified nothing was persisted, not just that an error came back).
- `search_handler_test.go` (4 tests): an empty wallet gets a 402 before either `Ask` or `AskStream`
  reaches the answer service; a funded wallet and an unconfigured-billing handler both let the request
  through (proven by reaching the — deliberately nil in this test — answer service, not just by
  inspecting a status code that a refusal would also have skipped past).

Full backend suite (93 packages) + `go vet` + `gofmt` clean on a fresh throwaway DB, including the 8 new
tests above.
