# Connector sync request budgets

Every connector manifests a `RateLimits` block declaring its provider's
published request limit. Until Phase 9A nothing read it: the sync path found out
about a provider's limit the way any other client does, by being refused. That
costs a round trip that could never have succeeded, burns one of the job's five
attempts, and hands the connection's schedule to the provider's `Retry-After`.

The sync engine now books a token against that declaration **before** it calls
out. When the budget is spent the job is deferred (`next_attempt_at`) instead of
the worker sleeping on it, and the deferral is `progressed=true` — it does not
consume an attempt. A busy provider therefore slows a sync down rather than
failing it.

## The two buckets

| bucket | key | rate | what it is for |
|---|---|---|---|
| workspace | `cb:rl:budget:org:<provider>:<org>` | the declared limit, **as published** | the provider's own limit for that workspace |
| deployment | `cb:rl:budget:global:<provider>` | workspace limit × `SYNC_BUDGET_GLOBAL_FANOUT` (default 8) | a ceiling across all workspaces |

The workspace bucket carries the published number unchanged, because that is
what the number *is*: 18 of the 20 providers meter per workspace, per user or per
token, not per app. A single global bucket sized at the published limit would
have given every workspace `1/N` of one workspace's allowance and throttled
paying deployments long before any provider complained.

The deployment bucket is the opposite — an assumption, not a published figure.
The fan-out says "assume up to eight workspaces sync this provider at once". It
exists for the two providers that genuinely have an app-level quota (Jira and
Confluence meter a points pool shared across every tenant) and as a backstop for
the rest. It is deliberately sized never to bind merely because many workspaces
are configured. `SYNC_BUDGET_GLOBAL_FANOUT=0` removes it.

Both are consulted, and a call needs a token in both. The refusal names the
bucket that is actually short: `org` means the workspace hit its provider limit,
`global` means the deployment collectively outran its allowance.

## Granularity, stated honestly

One unit is **one provider `Sync*` call** — one object kind in one batch — not
one HTTP request. Most providers fetch a single page per call, so the two are
close. A provider that fans out inside one call (Slack walks every member channel
in a single `SyncMessages`) consumes one unit for the whole fan-out. This is
job-admission control that keeps our request rate near the provider's limit, not
an exact per-request accountant.

## The table

`RequestsPerMin` is the value in each provider's `Manifest()`, and it is
per-workspace. The "published" column is what that number was checked against.

| provider | per-workspace / min | burst | published limit | verdict |
|---|---|---|---|---|
| slack | 50 | 10 | Tier 3 = 50/min per method per workspace | matches (conservative: one bucket shared across methods under-uses Tier 4) |
| notion | 180 | 10 | 180/min (3 rps) per connection | matches |
| github | 83 | 5 | core 5,000/hr per user = 83/min | matches core; search's 30/min is lower and not separated here |
| google_drive | 300 | 50 | 325,000 quota units/min per user; `files.list` = 100 units | conservative (≈3,250 list/min available) |
| google_calendar | 300 | 50 | 600/min per user | conservative (2× under) |
| jira | 500 | 10 | 65,000 pts/hr ≈ 1,083 core-read/min; burst 100 rps | conservative |
| confluence | 500 | 10 | same points model as Jira | conservative |
| microsoft_teams | 600 | 10 | 20 rps per app per tenant for message reads | respects the 1 rps per-resource floor |
| onedrive | 500 | 10 | 1,250 RU/min per app per tenant ÷ 2 ≈ 625 | conservative |
| sharepoint | 500 | 10 | same as OneDrive | conservative |
| outlook | 500 | 10 | 10,000 requests/10 min per mailbox = 1,000/min | conservative; the 4-concurrent cap is the real limiter |
| dropbox | 150 | 20 | **no number published** | unverified — a guess, and the one to watch |
| gitlab | 60 | 10 | Free 5,000/hr = 83/min; paid tiers far higher | deliberately conservative for the free tier |
| linear | 83 | 20 | OAuth app 5,000/hr per user = 83/min | matches (120 would have guaranteed 429s: 7,200/hr > 5,000/hr) |
| gmail | 250 | 50 | 6,000 units/min; `messages.get` = 20 units ≈ 300/min | conservative for list, near the limit for get |
| salesforce | 69 | 10 | no per-minute limit; rolling 24 h per org (Enterprise base 100,000) | 100/min would have been 144,000/day and exhausted a small org in ~17 h |
| hubspot | 600 | 10 | 110 requests/10 s per installing account = 660/min | conservative |
| zendesk | 200 | 20 | Team 200, Enterprise 700, Enterprise Plus 2,500 per min | matches the Team tier |
| asana | 150 | 20 | 150/min Free, 1,500/min Paid, per token | matches the Free tier |
| clickup | 100 | 15 | 100/min Free/Unlimited/Business, per token | matches |

Sources: Slack (`docs.slack.dev/apis/web-api/rate-limits`), Notion
(`developers.notion.com/reference/request-limits`), GitHub
(`docs.github.com/rest/using-the-rest-api/rate-limits-for-the-rest-api`),
Google Drive / Calendar / Gmail (`developers.google.com/workspace/*/api/...`
quota guides), Atlassian
(`developer.atlassian.com/cloud/{jira,confluence}/platform/rate-limiting`),
Microsoft Graph (`learn.microsoft.com/graph/throttling-limits`), GitLab
(`docs.gitlab.com/ee/user/gitlab_com/rate_limits.html`), Linear
(`linear.app/developers/rate-limiting`), Salesforce, HubSpot, Zendesk, Asana,
ClickUp rate-limit pages.

### Raising a limit without a release

The declared numbers are deliberately conservative — most are set at a
provider's entry tier, so a deployment on a higher plan is throttled well below
what it is paying for. `SYNC_BUDGET_LIMITS` overrides any of them:

```
SYNC_BUDGET_LIMITS="github=200,gitlab=250,linear=250"
```

The override replaces the rate and keeps the provider's declared burst, which
belongs to the provider's own shape rather than to how generous this deployment
is allowed to be. A malformed entry is logged and skipped rather than dropped
silently, because an override that does not take effect is a limit an operator
believes they raised.

## Metrics

`company_brain_connector_sync_request_budget_total{provider,scope,outcome}`
counts every booking by outcome (`granted`, `waited`, `error`) and scope
(`global`, `org`); `company_brain_connector_sync_request_budget_wait_seconds`
records how long a call had to wait. A rising `waited` share for one provider
means the deployment is asking for more than its allowance — raise the limit or
spread the load — and it says so before the provider starts refusing.

## Failure behaviour

A Redis error is **fail-open**: the call is allowed, the event is logged and
counted as `outcome="error"`. A budget protects the provider from us; it is not a
correctness gate on our own sync, and failing closed would turn a cache outage
into a data-freshness outage across every workspace.

`SYNC_REQUEST_BUDGET=false` disables budgeting entirely, and the engine also
warns and stays unbudgeted if no Redis client is wired.

## Not covered

- **`RateLimitConfig.RequestsPerDay` is set by three providers and read by
  nothing.** It is documentation, not a limit. GitHub's 5,000 is a per-*hour*
  figure, so wiring it in as a daily cap would be 24× stricter than the API it
  describes.
- **Fan-out inside a single provider call is undercounted** (see Granularity).
- **Dropbox publishes no rate limit**, so 150/min cannot be verified and is the
  number most likely to be wrong in either direction.
- **No per-provider search dimension.** GitHub search (30/min, 10/min for code)
  is far below the core limit and shares the one bucket.

## Test coverage

- `internal/connector/ratelimit/bucket_test.go` — the refill arithmetic on a fake
  clock, including the millisecond round-up and a backwards clock.
- `internal/connector/ratelimit/limiter_test.go` — burst, refill, one
  workspace's allowance not spending another's, the global ceiling binding
  across workspaces, an unbudgeted provider, and fail-open on a store error.
- `internal/connector/ratelimit/redis_store_test.go` — drives the Redis script
  and the reference implementation through one scripted sequence on one clock and
  requires them to agree at every step. Skipped without `TEST_REDIS_ADDR`.
- `internal/connector/application/engine_budget_test.go` — an exhausted budget
  defers via `next_attempt_at` with `progressed=true` and calls the provider not
  at all; a short wait is absorbed inline.
