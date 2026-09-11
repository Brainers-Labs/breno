# Breno — Vision, Product Split & Refactor Directive

**Status:** Founding strategy document — ratified for refactor planning
**Audience:** AI coding agents (Claude Code / engineering agents) and the founding team
**Supersedes:** Any prior framing of "one product for individuals and companies"
**Source:** Founder strategy discussion, distilled and structured for implementation

---

## 0. How to use this document

This file is written to be **consumed by an AI coding agent** doing a refactor pass on the
`Brainers` / BrainOS codebase. Every feature below is tagged:

- `[MVP]` — build now, part of the initial focused product
- `[PRE-MVP]` — real, roadmapped, but explicitly **not** built yet — do not scope-creep into this
- `[SHARED CORE]` — belongs in the underlying intelligence engine, not in either product surface
- `[EXISTS]` — already implemented in the current codebase (verified against `Brainers-main`)
- `[GAP]` — named in this vision but not yet present in the codebase; needs new modules

When refactoring, the guiding rule is: **one intelligence engine, two products.** Do not fork
the memory/reasoning/agent core. Do fork (or clearly namespace) the product-facing surfaces,
permission models, and UX.

---

## 1. North Star

> **From memory to intelligence. From intelligence to action.**
> *(Company-level philosophy — keep this as the umbrella tagline.)*

Two products sit on top of one engine:

| | **Breno Personal** | **Breno Enterprise** |
|---|---|---|
| One-line pitch | "An AI that knows me and acts for me." | "An AI that knows the organization and makes its knowledge actionable." |
| Wedge message | *Breno remembers what matters and helps you stay on top of everything you said, saw, scheduled and committed to.* | *Breno gives growing teams one persistent organizational memory across their scattered tools.* |
| Core | Personal intelligence | Organizational intelligence |
| Memory scope | Me | Organization |
| Primary user | Individual | Teams / companies |
| Interface | Voice-first | Search + chat + voice |
| Context | Personal life/work | Company knowledge |
| Actions | Personal apps | Enterprise workflows |
| Autonomy | User-controlled | Policy-controlled |
| Identity | Individual | Employees / roles |
| Memory boundary | Private | Tenant / department / user |
| Knowledge | Personal | Institutional |
| Workflow | Personal automation | Business automation |
| Main value | Save my time | Improve organizational intelligence |
| Long-term | Digital chief-of-staff | Digital organizational brain |

**Do not build one product that tries to be both.** Do not build two separate intelligence
stacks either. Split at the product/UX/pricing/permissions/GTM layer; share the engine.

---

## 2. The shared architecture: `[SHARED CORE]`

```
                    BRENO INTELLIGENCE CORE
                              │
          ┌───────────────────┴───────────────────┐
          │                                         │
   BRENO PERSONAL                          BRENO ENTERPRISE
          │                                         │
   Personal Memory                          Org Memory
   Personal Context                         Org Context
   Personal Agents                          Business Agents
   Personal Automations                     Enterprise Workflows
          │                                         │
          └───────────────────┬───────────────────┘
                              │
                     BRENO CONTEXT API
                              │
              ┌───────────────┼───────────────┐
              ↓               ↓               ↓
           Models           Agents          Apps
```

### 2.1 The universal loop `[SHARED CORE]`

Every feature, in either product, is an instance of this loop. When adding a feature, an
agent should ask "which stage of this loop does this belong to?" before writing code.

```
PERCEIVE → REMEMBER → UNDERSTAND → REASON → ACT → LEARN
```

- **Personal instance:** Screen/app/message event → Personal Memory → Context → Reasoning → Reminder/action → Learn.
- **Enterprise instance:** Slack/Drive/Jira event → Organizational Memory → Context → Reasoning → Workflow → Execution memory.

`[EXISTS]` The current codebase already implements a version of this loop for the enterprise
side: `apps/api/internal/connector` (perceive), `apps/api/internal/intelligence/memory`
(remember), `apps/api/internal/intelligence/reasoning` + `planning` + `decision` (understand/reason),
`apps/api/internal/agent` + `workflow engine` (act), `apps/api/internal/intelligence/reflection`
(learn). **This module structure should be generalized, not duplicated**, so Personal can plug
into the same pipeline with a different memory boundary and different agents.

### 2.2 Breno should never try to be the LLM `[SHARED CORE]`

> "Models are replaceable intelligence engines. Breno owns the context."

`[EXISTS]` The codebase already supports multiple model providers (`apps/api/internal/ai/providers/{anthropic,glm,qwen,gemini}` + `apps/api/internal/ai/llmrouter`). This is correct and should be preserved and generalized — Breno's moat is the context layer (memory + graph + provenance), not any single model. Do not build proprietary model training; do continue to make the router pluggable.

### 2.3 Knowledge/context portability `[PRE-MVP]` `[GAP]`

Long-term differentiator: expose the context layer itself, not just chat answers.

```
Company → Breno Context Layer → authorized AI/tools/agents
```

Instead of each of ChatGPT / Claude / Gemini / an internal chatbot separately re-learning the
company, they all draw on the same Breno context layer via API/MCP/SDK.

`[EXISTS]` MCP server and TS/Go SDKs already exist in the repo (`apps/api/internal` MCP
surface, `packages/sdk-ts`, `packages/sdk-go`) — this is the seed of "Knowledge Portability."
Treat this as a **Pre-MVP amplification path**, not a new build: harden and document the
existing MCP/SDK surface rather than inventing a new one.

---

## 3. Breno Personal

### 3.1 Positioning

Not "an AI assistant with memory." Frame internally as:

> *A persistent digital chief-of-staff that remembers your life, understands your context, and can act on your behalf — with your permission.*

Eventually: *a second human layer between you and your digital life.* Combines what Siri
(answers), ChatGPT (reasons), Recall (remembers), and an automation tool (executes) each do
separately.

### 3.2 Architectural layers

#### Layer 1 — Perception `[PRE-MVP]` `[GAP]`

Breno should continuously receive events, not just wait for prompts. Target surfaces
(build incrementally, not all at once):

- Screen / screenshots (OCR → entity/date/action extraction)
- Documents, browser activity, files
- Meetings, voice, calls
- Email, calendar, WhatsApp, messages, social media, notifications
- Location/context (permission-gated)

`[EXISTS]` `apps/api/internal` already has a `capture` service/handler and a web `capture`
page — this is the seed of Perception but currently manual (user-initiated capture), not
ambient/continuous. Treat "manual capture" as **MVP**, "ambient/continuous perception
(screenshots, OCR, browser activity)" as **Pre-MVP**.

Example loop (canonical pattern for this layer):
```
Screenshot captured → OCR → understand content → detect entities/date/action
→ decide importance → store memory → possibly create reminder
```

#### Layer 2 — Attention & Autonomy Engine `[PRE-MVP]` `[GAP]`

Prevents Breno from being annoying. Every incoming event is scored on:

- Is this important? Temporary? Actionable? Personally relevant? Worth remembering?
  Worth reminding? Worth acting on?

This is a **prerequisite for shipping any ambient perception feature** — do not ship raw
event ingestion (screenshots, browser activity, etc.) without this gate built first, or the
product becomes noisy and gets uninstalled.

#### Layer 3 — Memory `[MVP: structure]` `[PRE-MVP: full population]`

Breno Personal memory is not a flat vector DB. It has explicit categories:

| Category | Contents |
|---|---|
| Who I am | preferences, relationships, habits, interests, profile |
| What I'm doing | projects, tasks, goals, commitments |
| What happened | meetings, conversations, decisions, events |
| What I know | documents, websites, research, screenshots |
| What I promised | commitments, follow-ups, things told to others |
| What Breno learned | behavioral patterns, preferences, recurring routines |
| What Breno is supposed to do | reminders, scheduled actions, automations, pending approvals |

`[EXISTS]` `apps/api/internal/intelligence/memory` already implements a multi-tier memory
model for the Enterprise side. **Refactor directive:** generalize this module so a `MemoryScope`
(personal vs org) parameterizes it, rather than writing a second, parallel memory system for
Personal. The category taxonomy above should become tags/types within the existing memory
schema, not a new schema.

**Commitment Memory** `[MVP — high priority]`: a specific, high-value memory type. Detect
natural-language commitments ("I'll send you the proposal tomorrow") and proactively resurface
them with the relevant artifact attached ("The latest proposal is in your Drive — send it?").
This is a small, well-scoped feature that should be pulled into MVP because it is one of the
most differentiated and demo-able capabilities described in the vision.

#### Layer 4 — Autonomy Ladder `[MVP: levels 0–3]` `[PRE-MVP: levels 4–5]`

Every action-capable feature must declare which rung it operates at. Do not build a feature
that skips straight to autonomous execution.

| Level | Behavior | Status |
|---|---|---|
| 0 — Observe | Breno only watches/understands | `[MVP]` |
| 1 — Suggest | "You might want to reply to this." | `[MVP]` |
| 2 — Prepare | "I've drafted the response." | `[MVP]` |
| 3 — Ask approval | "Send this?" | `[MVP]` |
| 4 — Execute | Breno acts automatically | `[PRE-MVP]` |
| 5 — Delegate | "Every Monday, check these apps and summarize." | `[PRE-MVP]` |

The user controls which apps/actions can reach which level — this ladder is a **cross-cutting
permission primitive**, not a per-feature toggle. `[EXISTS]` The Enterprise side already has a
human-approval/suspend-resume pattern in the workflow engine (`apps/api/internal/agent`
+ workflow engine) — reuse this exact mechanism as the implementation of levels 3–4 rather than
building a second approval system for Personal.

#### Layer 5 — Voice `[PRE-MVP]` `[GAP — verify if any voice/audio module exists before building]`

Voice is fundamental, not decorative — the goal is *talk to Breno naturally while it
understands your entire context* ("What did Ahmed decide?" → it knows, with evidence),
not a bare `microphone → LLM → voice` pipeline. Build only after Memory + Attention Engine
are solid, since voice without context is just another chatbot.

### 3.3 Explicitly Pre-MVP / do not build early

These are named in the vision as **real and valuable, but destination features**, not part of
the initial focused product. Flag any ticket that touches these for founder review before
scoping:

- `[PRE-MVP]` Phone call answering / call handling
- `[PRE-MVP]` Personalized voice cloning
- `[PRE-MVP]` Autonomous/unsupervised social media posting (start with "social intelligence":
  monitor, draft, flag — human approves publish)
- `[PRE-MVP]` Unrestricted computer/browser control (fully autonomous browser agent)
- `[PRE-MVP]` Voice-as-identity as the *sole* auth mechanism (use as a signal alongside
  account identity, calendar/session data, explicit confirmation — always show a confidence
  number, e.g. "Likely Ahmed — 94% confidence," never claim certainty)

### 3.4 Personal phased roadmap

| Phase | Scope | Status |
|---|---|---|
| **P1 — Memory** | Remember conversations, documents, screenshots, browser info, meetings, tasks, commitments | `[MVP]` (manual capture exists; commitment memory is new/high-priority) |
| **P2 — Assistant** | Voice, calendar, reminders, email, meeting summaries, daily briefing | `[MVP]` |
| **P3 — Controlled Action** | Send email, calendar actions, reminders, selected app actions, scheduled automations | `[MVP]` (gated by Autonomy Ladder levels 2–3) |
| **P4 — Ambient Assistant** | Screen awareness, proactive suggestions, commitment detection at scale, contextual assistance | `[PRE-MVP]` |
| **P5 — Digital Chief of Staff** | Multi-app agents, social assistance, calls, deeper automation, personalized behavior | `[PRE-MVP]` |

---

## 4. Breno Enterprise

### 4.1 Positioning

> *The intelligence layer between organizational knowledge and action.*

Not "an enterprise AI assistant" (too generic — this is the Glean/Copilot category). Three
pillars:

1. **Organizational Context** — connect Slack/Teams, Gmail/Outlook, Drive, Notion, GitHub,
   Jira, Linear, CRM, HR systems, documents, meetings, internal systems.
2. **Organizational Memory** — institutional memory (what the company knows), decision
   memory (why decisions were made), project memory (what happened), relationship memory
   (who owns what), knowledge lineage (where information came from), execution memory
   (what actions were taken).
3. **Execution** — reasoning and workflows that act on that memory under governance.

`[EXISTS]` This is, almost verbatim, the architecture already built in `Brainers-main`:
20 live connectors, `apps/api/internal/intelligence/memory`, entity resolution + temporal graph
edges + confidence scoring + provenance chains, and a 12-agent workflow layer with
human-approval gates. **This vision document validates the existing enterprise build — it does
not require re-architecture, it requires narrative alignment and gap-filling** (see §6).

### 4.2 Ask-Breno-anything pattern `[MVP]` `[EXISTS]`

> CEO: "Why did we choose PostgreSQL?"
> Breno: "The decision was made during the architecture review on May 14. The team preferred
> PostgreSQL because…" — citing the meeting, the Slack discussion, and the architecture
> document.

`[EXISTS]` This is exactly the trust/provenance/citation model already implemented
(`apps/api/internal/trust`, evidence-scored answers). Voice-driven variants of this same
Q&A pattern ("What happened with Project Atlas this week? Who made the decision to delay the
release?") are the natural Enterprise extension of the existing chat/search surface — same
backend, new interface — and can move to MVP once a voice front-end exists.

### 4.3 Enterprise phased roadmap

| Phase | Scope | Status |
|---|---|---|
| **E1 — Connect** | Google Workspace, Slack/Teams, GitHub, Notion/Drive, meeting transcripts | `[MVP]` `[EXISTS]` (already have 20 connectors — broader than this minimum) |
| **E2 — Organizational Memory** | Search + RAG + entities + relationships + timeline + citations | `[MVP]` `[EXISTS]` |
| **E3 — Ask Breno** | "What happened?" / "Who owns this?" / "Why did we decide this?" / "What's the latest status?" / "What are we missing?" | `[MVP]` `[EXISTS]` |
| **E4 — Meeting Intelligence** | Before (recap) → during (transcription + decisions/commitments) → after (summary/tasks/owners/deadlines) → later ("What did we decide about pricing?" with evidence) | `[PRE-MVP]` `[GAP — verify meeting-transcript ingestion depth]` |
| **E5 — AI Workflows** | A handful of high-value workflows, event-native triggers, approvals, typed contracts, delegation, execution-memory writeback | `[MVP: foundation exists]` `[PRE-MVP: breadth]` — the workflow engine and 12 agents already exist; keep the *number* of shipped workflows small and high-value rather than building a marketplace |
| **E6 — Knowledge Portability** | Expose organizational context via API / MCP / SDK / agents / approved external AI systems | `[PRE-MVP amplification]` `[EXISTS: seed]` — MCP server + SDKs already exist; this is a hardening/positioning task, not new architecture |

### 4.4 Explicitly Pre-MVP / do not build early (Enterprise)

- `[PRE-MVP]` A complete enterprise workflow marketplace
- `[PRE-MVP]` A massive, generalized enterprise permissions system beyond the current
  RBAC/spaces/shares/tenant-isolation model — extend the *existing* model incrementally
  (see §6.3 sensitivity labels) rather than replacing it
- `[PRE-MVP]` Every messaging platform / every CRM / every project-management tool —
  connector breadth is a distribution lever for later, not an MVP requirement. The current
  20 connectors are already ahead of a minimal E1 scope; resist adding more before deepening
  E4/E5.

---

## 5. What NOT to build initially (cross-product)

Explicitly called out as *destination features that would kill the company if pursued as
MVP work*:

- Phone answering
- Personalized voice cloning
- Autonomous/unsupervised social media posting
- Unrestricted computer control / fully autonomous browser agent
- Dozens of integrations for their own sake
- Complicated employee voice biometrics
- Complete enterprise workflow marketplace
- Massive enterprise permissions system (beyond incremental extension of what exists)
- Every messaging platform / every CRM / every project-management tool

If a ticket or feature request maps to this list, an agent should flag it for founder
review rather than implementing it, even if a user or stakeholder asks for it directly.

---

## 6. Refactor directives — mapping vision to the existing `Brainers-main` codebase

This section is the actionable delta for engineering agents. It assumes the codebase state
already analyzed: Go backend (`apps/api`), Next.js frontend (`apps/web`), CLI (`apps/cli`),
Chrome extension (`apps/extension`), 20 live connectors, 12 agents, a full memory/trust/graph
stack, and no billing, no desktop/mobile client, no sensitivity-label governance yet.

### 6.1 Introduce a `MemoryScope` / product-surface distinction `[HIGH PRIORITY]`

- Add a scope concept (`personal` vs `org`) to the memory, agent, and connector registries
  instead of building parallel Personal-only modules. Enterprise's tenant/RLS model should
  generalize downward to a single-user "tenant of one" for Personal, not require a second
  data model.
- Web app: introduce a clear product-surface split at the route/navigation level
  (`/personal/*` vs the existing enterprise dashboard routes), backed by the same API.

### 6.2 Build the Attention & Autonomy Engine before any ambient perception work `[HIGH PRIORITY]`

- This does not exist yet (`[GAP]`). It is a prerequisite gate, not a nice-to-have — do not
  let screenshot/OCR/browser-activity capture work start before this scoring layer exists,
  or Personal will ship an annoying product.
- The existing workflow engine's human-approval/suspend-resume mechanism is the right
  substrate to extend for the Autonomy Ladder (§3.2 Layer 4) — reuse, don't rebuild.

### 6.3 Close the sensitivity-label gap before deeper Enterprise governance work `[HIGH PRIORITY — carried over from prior repo audit]`

- Confirmed gap: tenant isolation (RLS), knowledge spaces, per-document shares, and RBAC all
  exist; the fifth governance layer (content-sensitivity labels, e.g. "HR sees salary, staff
  don't") has no migration yet. This blocks credible sales into the regulated industries
  (BFSI/healthcare) named as the beachhead market. Prioritize this over new connector breadth
  or new agent count.

### 6.4 Add Commitment Memory as a first MVP feature on the Personal side `[MEDIUM PRIORITY]`

- Small, well-scoped, high-signal feature. Implement as a new memory *type* within the
  existing memory module (§3.2 Layer 3), not a new subsystem: detect commitment language in
  captured content, store with a due/context frame, resurface proactively.

### 6.5 Do not add write-back/action capability to connectors as a side effect of Personal work `[GUARDRAIL]`

- Current connectors are read-only ingestion (verified — no write-back/action support found
  in `apps/api/internal/connector`). Controlled Action (Personal P3) and Enterprise E5
  workflows will eventually need write-back (send email, create calendar event, post to
  Slack). When this is built, it should be a new, explicitly-scoped "Actions" capability
  layered on top of the existing connector `Provider` interface — gated by the Autonomy
  Ladder — not bolted onto the sync/ingestion path.

### 6.6 Treat MCP server + SDKs as the seed of Knowledge Portability `[LOW PRIORITY / OPPORTUNISTIC]`

- Don't build a new "context API" product from scratch. Audit and harden what exists
  (`apps/api` MCP surface, `packages/sdk-ts`, `packages/sdk-go`) against the Knowledge
  Portability narrative in §2.3 and §4.3 (E6).

### 6.7 Keep the model-provider router generic `[GUARDRAIL]`

- `[EXISTS]` Anthropic, GLM, Qwen, Gemini providers plus a router already exist. Do not
  special-case any one model deeper into product logic — the context layer, not the model,
  is the moat (§2.2). New model integrations should conform to the existing provider
  interface.

---

## 7. Open questions for founder decision (not to be resolved unilaterally by an agent)

- Exact routing/branding split between `Breno Personal` and `Breno Enterprise` in the web
  app (subdomain vs route vs entirely separate app shell).
- Pricing/plan boundary between the two products (out of scope for this doc — flagged in
  prior audit as a pre-existing gap: no billing/Stripe integration exists yet).
- Whether voice (Personal P2, Enterprise E3 extension) is built as a native mobile/desktop
  capability or a web-based feature first — depends on the also-still-open desktop/mobile
  client decision from the prior architecture review.
- Sequencing between "close the sensitivity-label gap" (Enterprise, regulated-industry
  unblocker) and "ship Commitment Memory + Autonomy Ladder levels 0–3" (Personal MVP
  differentiator) — both are flagged high priority here; founder should set the order.
