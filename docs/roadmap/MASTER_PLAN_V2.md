# Master Plan V2 — From Second Brain to Global Knowledge Coworker

**Status:** Draft for founder ratification · 2026-07-14
**Premise:** Master Plan V1 delivered 100% of the Second Brain blueprint
(P0–P8, gates G0–G6, tags `plan-p0…p8-complete`). V2 turns a gate-proven
platform into a global product: one brain, two audiences (individuals and
organizations), on every screen, governed by rules the org sets for itself.

The V1 disciplines are non-negotiable and carry over verbatim: hard gates in
strict order, live proof for every claim, one-fix-one-PR, honest labels on
anything unverified, ledger + tags per phase.

## The one-line thesis

**Claude showed the world what a brilliant coworker feels like. Brainers is
the coworker that never forgets — grounded in *your* organization's memory,
governed by *your* rules, on every device you work from.**

## What we take from the Claude/Cowork playbook (and what we don't)

We are unashamedly inspired by how Claude works with people. These are the
patterns worth stealing as *product features*, mapped to what we already own:

| Cowork pattern | Brainers feature (V2) | Foundation we already shipped |
|---|---|---|
| Named agents you delegate to | **Coworkers**: named, persistent agent teammates per org/space (e.g. "Digest", "Onboarder", "Analyst") with inboxes, schedules, and @-mentions | P5 agent roles + workflow engine + approval gates |
| Background tasks + review chips | **Delegations**: fire-and-forget asks that return as reviewable results in the decision queue | Decision surface (P7), suspended workflows |
| Artifacts (living documents) | **Briefs**: agent-produced documents with provenance links, versioned, shareable into spaces | Digest pipeline (publisher→ingestion), knowledge_comments |
| Skills / slash commands | **Playbooks**: org-defined reusable procedures ("run our QBR prep") stored as procedural memory, invoked from the palette | Command palette, ExecutionMemory tier, prompt registry |
| Memory that carries across sessions | already our core — extend to per-user personal memory alongside org memory | G3/G4 memory tiers + corrections |
| Approval before consequence | already ours (HumanApproval suspension) — surface it everywhere | G5 |
| MCP everywhere | **Brainers as a tool**: our MCP server means Claude/other agents can query an org's brain with its permissions | H4.5 MCP conformance + tenant binding |
| Checkpoint/rewind | **Time travel** (shipped) + run-level replay for agent workflows | Temporal edges, workflow crash recovery |

What we deliberately do NOT copy: being a general-purpose assistant. Brainers
answers *from the organization's knowledge or not at all* — the trust layer
is the moat, not eloquence.

## Two audiences, one platform

- **Individuals** (self-serve): a personal second brain — private org-of-one,
  capture-first clients, personal spaces, personal coworkers. Free tier +
  Pro. The funnel: individuals bring it to work.
- **Organizations** (the business): everything above, plus **Knowledge
  Governance** — admin-defined access rules (see ACCESS_CONTROL_MODEL.md:
  "staff cannot see salary; HR can"), SSO/SCIM, audit, on-prem. Team and
  Enterprise tiers. Usage metering (H5.4) becomes billing.

## Phases and gates

| Phase | Scope | Gate (live-proof required) |
|---|---|---|
| **V0 — Identity & tiers** | Social login (Google, GitHub; Apple deferred), transactional email (reset finally sends), personal-org signup flow, plan flags | **GV0:** a stranger self-serves from landing → Google login → private brain → first grounded answer, unassisted |
| **V1 — Knowledge access policies** | Sensitivity labels, role↔label grants, admin rules UI, answer-time enforcement + redaction audit (ACCESS_CONTROL_MODEL.md) | **GV1:** the salary test — same question, HR gets the cited answer, staff gets a clean refusal, admin sees both events in audit |
| **V2 — Coworkers & playbooks** | Named agents, delegations inbox, briefs with provenance, playbooks in palette | **GV2:** a non-technical user delegates a weekly brief to a named coworker; it arrives on schedule, cites sources, and pauses for approval before publishing |
| **V3 — Clients** | Desktop (Tauri: Mac/Win/Linux) and mobile (React Native: iOS/Android) per CLIENTS_AND_PLATFORMS.md | **GV3:** capture on phone → answer on desktop → approve on phone, same brain, <5s propagation |
| **V4 — Integration depth** | Google Workspace (web-first), Microsoft 365 (desktop-first), social/brand connectors — per CLIENTS_AND_PLATFORMS.md | **GV4:** a real org connects Workspace or M365 and Ask Brain cites a document nobody manually uploaded |
| **V5 — Global & GTM** | Landing page (LANDING_PAGE_BRIEF.md), pricing/billing, i18n foundation (EN + FR/PT for African expansion), SOC2 program start, marketplace listings | **GV5:** first paying organization onboarded end-to-end with zero founder intervention |

Sequencing rationale: V0/V1 before clients (V3) because every client
multiplies whatever access model exists — governance must precede reach.
V2 before V4 because coworkers make integrations *valuable* (a connector
without an agent reading it is plumbing).

## Carried from V1 (unchanged commitments)

The declared frontier (MASTER_PLAN.md §declaration), the six held connector
PRs (#55–#60), the catalog honesty sweep for 2.11 stubs, discovery precision
at n≥20, and the Hackaholics submission kit — which draws from V2 plans but
does not wait for them.

## Explicit risks, named now

1. **Ambition vs. team size.** Six phases across five platforms is a
   multi-quarter program for a team of founder + AI leadership. Gates keep us
   honest; nothing ships claimed-but-unverified.
2. **Apple/Google store review** timelines are outside our control — mobile
   betas via TestFlight/internal tracks first.
3. **X/Twitter API pricing** makes social connectors economically marginal —
   LinkedIn + YouTube first, X only on customer demand.
4. **Design inspiration ≠ imitation.** The landing page takes Claude's
   *virtues* (clarity, warmth, restraint), never its assets, copy, or
   likeness — see the brief's legal note.
