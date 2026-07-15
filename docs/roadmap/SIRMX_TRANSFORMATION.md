# sirmX Transformation Plan — the Eight Promises, Engineered

**Status:** Ratified by founder 2026-07-15 (supersedes the V1/V2 split in
MASTER_PLAN_V2.md — the coworker/playbook work moves INTO V1 by founder
decision; clients (V3) and integration depth (V4) keep their places).
**Product name:** **sirmX** — always written exactly so (lowercase s,
capital X), even at sentence start. Brainers Labs remains the company;
"BrainOS"/"Company Brain" are retired internal codenames.

Every promise below ships with the house rule: **live proof or it isn't
claimed.** Each workstream has a gate in the G0–G6 tradition.

## The consolidation (from the sincerity review)

The founder's eight claims collapse into six workstreams: claims 3, 4 and 5
(custom skills, task prompts, pre-defined skills) are one feature —
**Playbooks** — and claim 1's percentage is not a feature but a measurement
we must produce. Claims 6 and 7 are reframed to the versions that survive
legal and technical scrutiny (ratified in the 2026-07-15 discussion):
- #6 "forever" → **"Nothing is forgotten by accident; forgetting is a
  governed, audited act."** (GDPR erasure and retention policies exist and
  must — see H5.5, hygiene.)
- #7 "unlimited context window" → **"Context that grows with your company,
  not with the model."** (DD-4 is the engineering contract; load-ladder
  numbers are the proof.)

## V1 workstreams (in build order)

### T0 — Identity & self-serve (unchanged prerequisite, from V0)
Google + GitHub login, transactional email (Resend), personal-org signup.
**Blocked on founder credentials** (API_CREDENTIALS.md has console paths).
**Gate GT0:** a stranger reaches a grounded answer unassisted.

### T1 — Measured token savings (claim 1)
BYO keys shipped (#73/#74). The work is the *measurement*:
1. Define the baseline in writing: tokens a question would cost with the
   cited source documents pasted raw into the prompt (computable from the
   chunks' parent documents at answer time).
2. Record `baseline_tokens` vs `actual_tokens` per ask in usage metering
   (H5.4 already meters actuals).
3. Usage dashboard gains a live **"Token savings"** figure per org; the
   methodology is published in docs/baselines/token-savings.md.
4. Marketing may quote ONLY the measured distribution (e.g. "median X%
   across our eval set and live orgs"), never an invented range. If the
   real number is 72–90%, we say it because the dashboard says it.
**Gate GT1:** the demo org shows a live savings figure whose arithmetic an
auditor can reproduce from the metering rows.

### T2 — Agent trust completion (claim 2)
Shipped: grounding auditor, critic verdicts, approval suspension, per-step
governance, per-task model/token traces (#74). The two declared gaps close:
1. **Critic regeneration observed live** — build a harness prompt that
   reliably fails first-draft verification; capture the regen in a trust
   trace (kills the oldest carried gap, from P4).
2. **Agents act as the requesting user** — delegation carries the
   requester's identity into retrieval (spaces + labels predicate), so a
   coworker can never read what its requester cannot. Depends on T5 labels.
3. Surface: every agent answer/brief shows its trace (model, tokens, tools
   touched, evidence cited) — UI exists (#74), extend to briefs.
**Gate GT2:** a staff-scoped delegation provably cannot surface
HR-labeled content that an HR-scoped identical delegation can.

### T3 — Playbooks (claims 3 + 4 + 5, one feature)
A playbook = task-shaped system prompt + procedure (workflow definition) +
optional tools + output contract.
1. **Schema & registry:** `playbooks` table (org-scoped, versioned, RLS);
   pre-defined rows seeded by us, custom rows authored by orgs. Builds on
   prompt registry (H3.6) + workflow versions.
2. **Pre-defined library at launch (5):** Weekly Digest (live since G5),
   Meeting Debrief, New-Joiner Onboarding Brief, QBR Prep, Incident
   Retro. Each with prompt + procedure + eval fixture.
3. **Custom authoring UI:** the #74 workflow authoring surface plus prompt
   editing with preview-against-eval.
4. **The model-lift table (claim 4, honest version):** run the eval harness
   per playbook across ≥3 providers via the registry (qwen-plus, a smaller
   qwen, Claude). Publish docs/baselines/playbook-model-lift.md: task score
   with and without the playbook scaffold per model. The claim becomes a
   table. If a small model with scaffold beats a big model without it —
   which is the expected result — THAT is the marketing line.
**Gate GT3:** a non-technical user runs a pre-defined playbook and authors
a working custom one, unassisted; the lift table is published with real runs.

### T4 — Knowledge access policies (from the old V1 — unchanged)
Sensitivity labels + role grants on the proven predicate seam
(ACCESS_CONTROL_MODEL.md). Also carries **retention policies per label**
(the governed-forgetting half of claim 6).
**Gate GT4:** the salary test, plus an admin-set retention policy visibly
enforced by the hygiene sweep with an audit event.

### T5 — Continuity (claim 8)
1. **Durable threads:** conversations persist as named threads (schema on
   search_history's session dimension); reopen days later with the
   orchestrator rehydrating thread context via episodic summaries — this
   also advances DD-4 §program-2 (session-length independence).
2. **Resume surface:** "Continue where you left off" rail on the dashboard
   (last threads, suspended approvals, running delegations).
3. Cross-device handoff arrives with clients (V3) — not claimed sooner.
**Gate GT5:** ask three related questions, close everything, return the
next day, ask a follow-up using "it" — the answer resolves the referent
from the thread, with citations.

### T6 — Language & claims adoption (claims 6 + 7 + guarantee hygiene)
A sweep, not a build: product copy, README, docs, landing brief and pitch
materials adopt the ratified formulations; "forever", "unlimited context
window", and un-measured percentage guarantees are banned strings in
public-facing copy (docs-lint gains a claims check).
**Gate GT6:** docs-lint fails CI on banned claims; sweep merged.

## Order & dependencies

T0 (credentials-blocked, founder) → T4 (labels precede agent-identity) →
T2 → T3 → T5, with T1 and T6 parallel at any time. Branding transition
(SIRMX_BRAND.md) runs as its own parallel track.

## What stays out of V1 (explicitly)

Desktop/mobile clients (V3), Workspace/M365 depth (V4), landing/pricing
(V5) — unchanged. Pulling coworkers forward does NOT pull the world in
with it; the gates keep the scope honest.
