# Breno Company OS - Scope and Plan of Record

**Status:** Current plan of record, adopted 2026-11-15.
**Supersedes:** `docs/mvp/feature-inventory-and-milestones.md` (historical).
**Decision record:** `docs/product/DECISIONS-2026-11-15.md`.
**Engineering rules:** `docs/ENGINEERING_PRINCIPLES.md` still apply.

---

## 1. What Breno is now

**Breno is a Company Operating System.** It connects to the company's tools,
understands its people, knowledge, customers and decisions, and runs a governed
AI workforce that acts with permission.

**Promise:** *Run your company with a governed AI workforce. Your knowledge,
tools and decisions in one system - with humans in control of what matters.*

Breno is not a "second brain", an "AI assistant" or a "chatbot". It is not a
chat product with tools bolted on. The product is the **system of understanding
and action**, wrapped in **governance**.

### The seven pillars

1. **Understand** - company model, knowledge, memory, graph, provenance.
2. **Employ** - agents as employees with roles, managers, goals and budgets.
3. **Connect** - two-way connectors to the company's tools.
4. **Act** - typed actions with dry-run, idempotency, rollback and approvals.
5. **Govern** - policy, approval chains, audit, consent, kill switch.
6. **Talk** - real-time voice and telephony.
7. **Run anywhere** - cloud, customer cloud/on-prem, desktop client with local
   working data.

---

## 2. Product surfaces

| Surface | What it is | First release |
|---|---|---|
| **Employees** | The workforce. Create, configure, schedule, review and retire agents; org chart, manager, goals, KPIs, budget. | C1 |
| **Inbox** | Approvals, escalations, employee questions, handoffs. The human control plane. | C0 |
| **Work** | Tasks, runs, traces, artifacts, deliverables. What employees are doing and why. | C0 |
| **Company** | Org chart, departments, people, customers, vendors, goals, KPIs, processes, policies. | C2 |
| **Knowledge** | Documents, notes, meetings, memory, graph, decisions, commitments, provenance. | exists |
| **Connections** | Sources, destinations, OAuth scopes, sync health, write permissions. | C0-C2 |
| **Skills** | Versioned procedures, executable tools, library, Teach, import/export. | C1 |
| **Plugins** | Signed extensions, permissions, marketplace, private catalogs. | C4 |
| **Voice** | Talk to an employee; inbound and outbound calls. | C3 |
| **Export / Portability** | The knowledge promise, kept. | exists |
| **Settings / Billing / Security** | Plans, seats, employees, coins, models, SSO, audit, retention. | C0-C5 |

The old MVP surfaces (Knowledge, Sources, Memory, Connect AI, Export) stay.
Agents, routines, workflows, approvals, skills, plugins, artifacts, brands,
business brains, commitments and actions are no longer hidden; they are
surfaced stage by stage behind the `company_os` feature flag.

---

## 3. The company model

The company model is the difference between "search over documents" and "knows
the company". It has four layers:

1. **Structure** - departments, teams, positions, reporting lines, delegations,
   locations, working hours.
2. **Intent** - goals, KPIs, OKRs, priorities, budgets, plans.
3. **Process** - processes, policies, approval matrices, skills, SLAs.
4. **Reality** - customers, vendors, contracts, projects, systems of record,
   decisions, commitments, risks.

Each fact carries source, confidence, validity window and access labels. The
model is populated from:

- Google Workspace / Microsoft 365 directory (people, managers, groups);
- HubSpot / Salesforce (accounts, contacts, deals, owners);
- BambooHR / Workday (HR records, read-only first);
- QuickBooks / Xero (invoices, bills, payments, read-only first);
- documents, meetings, email, Slack, Jira, GitHub, Notion, Drive;
- human input (goals, policies, process notes).

The model is exposed to employees as a **context packet** (relevant slice, not
the whole company) with citations. It is also the routing table for approvals:
"who is your manager", "who owns this account", "who approves this invoice".

---

## 4. The workforce

An **employee** is a governed agent definition plus an operating envelope:

| Layer | Fields |
|---|---|
| Identity | name, avatar, role, department, manager, visibility |
| Instructions | system prompt, examples, boundaries, escalation rules |
| Skills | approved skill versions; executable tools |
| Tools | connector actions, MCP tools, read tools; per-tool scopes |
| Model | provider/model, fallback, temperature, budget |
| Autonomy | risk ceiling, per-risk allow/approve/deny, probation/promoted |
| Schedule | cron/weekly, event triggers, working hours, timezone |
| Money | coins/day, coins/month, model budget, tool budget |
| Memory | company memory, private working memory, retention |
| Performance | runs, success rate, approval rate, cost, evals, review notes |
| Lifecycle | draft -> onboarding -> probation -> active -> paused -> archived |

The first templates: Chief of Staff, Sales Rep, Support Agent, Recruiter,
Finance Analyst, Project Manager, Code Reviewer, Research Analyst. Templates
are starting points, not fixed roles.

**Org chart and approvals.** Humans and employees live on the same chart.
Approvals walk the reporting line with delegation and expiry. An employee can
have a human manager and can manage other employees (within policy).

**Multi-agent.** Employees can delegate to subagents, ask another employee for
a review, share artifacts and hand off work. Delegation is a typed object with
scope, budget, deadline and audit.

---

## 5. The harness (OpenCode + DSH, Breno control plane)

Coding employees run on **OpenCode** (MIT, public source, headless server + SDK,
permissions, agents, skills, MCP). Document/office employees run on **DSH**
(office skills, subagents, workflows). Both implement the same `harness.Adapter`
contract; Breno owns the durable record, company context, policy, approvals,
budgets, actions and audit. See
`docs/product/HARNESS-BOILERPLATE-OPTIONS.md` and
`docs/product/HARNESS-DSH-EVALUATION-2026-11-15.md`.

### 5.1 Architecture

```
Breno control plane (Go/Postgres)
  employees, company model, policy, approvals, budgets,
  audit, billing, memory, connectors, actions
        |  adapter events + JSON-RPC/SSE
        v
OpenCode (coding) / DSH (documents) per session (container)
  agent loop, tools, subagents, workflows, skills,
  office, MCP client, model routes
        |
        +-- breno_company MCP   (org chart, goals, policies)
        +-- breno_memory MCP    (search/recall/write, decisions)
        +-- breno_actions MCP   (typed actions, dry-run, approval)
        +-- breno_approvals MCP (request/decision bridge)
        +-- breno_artifacts MCP (deliverables to S3, versions)
```

One runtime process per session, in a container, with a workspace mount and no
host secrets. The Go server talks to an adapter, never to runtime internals.
`agent_sessions`, `agent_events` and `agent_jobs` in Postgres are the source of
truth; the runtime's local session file is a cache.

### 5.2 Session lifecycle

1. Breno creates `agent_sessions` with employee version, policy snapshot,
   budget and model route.
2. Breno starts a container with the DSH profile, workspace, skills, brand
   assets and a short-lived MCP token.
3. DSH initializes with provider/model/cwd and begins the loop.
4. Every event and tool call is mirrored to `agent_events`; `present` files are
   copied to S3 and linked as artifacts.
5. Approval-required tool calls suspend the session and file a Breno approval.
6. On decision, Breno sends the result; DSH resumes from its checkpoint.
7. On completion, cancel or failure, Breno records cost, trace and outcome and
   kills the container.

### 5.3 Tools and sandboxes

- **Read tools:** Breno MCP search/fetch/ask, company context, memory recall,
  graph, connector reads, MCP resources.
- **Write tools:** typed Breno actions through MCP, with dry-run, idempotency
  and compensation where possible.
- **Code tools:** DSH file editor, terminal, git and test runner inside a
  container; repo-scoped short-lived token; no production secrets.
- **Browser:** Playwright/browser-use through a container tool; allow-listed
  domains. DSH's browser sidebar is for viewing, not automation.
- **Documents:** DSH office skills (DOCX/PPTX/XLSX), PDF conversion, rendering
  and structural checks.
- **Human tools:** ask a person, request approval, hand off, escalate.

### 5.4 Approvals in the loop

DSH's approval prompt is bridged to Breno's Inbox. A tool call whose risk
requires approval writes an approval and suspends the session. On decision the
session resumes with the approval result attached. Denial is a normal
observation, not an error. Critical classes (money, HR, contracts, code) keep
the D2 rules; the coding employee never merges.

### 5.5 Skills

DSH loads `SKILL.md` packages. Breno ships its approved skill library into the
session with company > department > personal > library precedence; a skill can
contribute instructions, examples, tool allow-lists and optional executable
tools. Teach Breno creates a candidate version; a human approves it. Breno owns
versioning and approval, DSH owns execution.

### 5.6 Subagents and teams

- DSH spawns child sessions with a scoped task, tools and model; the parent
  receives the result, not the child transcript.
- Employees can message each other through a typed task bus; every message is
  auditable.
- A supervisor employee can own a workflow of other employees, with human
  approval gates.
- Delegation depth, budget and tool scope are enforced by Breno policy and the
  DSH child configuration.

### 5.7 Observability

- Per-session trace: steps, tools, approvals, model calls, cost.
- Per-employee dashboard: success, approval rate, latency, cost, escalations.
- Per-action audit: who asked, who approved, what changed, before/after.
- Evals: golden tasks per role, groundedness, task success, cost per outcome.

### 5.7 Observability

- Per-session trace: steps, tools, approvals, model calls, cost.
- Per-employee dashboard: success, approval rate, latency, cost, escalations.
- Per-action audit: who asked, who approved, what changed, before/after.
- Evals: golden tasks per role, groundedness, task success, cost per outcome.

---

## 6. Actions and connectors

### 6.1 The action contract

Every action has: name, provider, description, JSON Schema, risk class,
required scopes, dry-run, idempotency, compensation (or "irreversible"),
rate limit, cost and audit fields. An action cannot be registered without a
contract and a risk class.

### 6.2 Catalog

Phase 1 (C0-C1): 20-30 actions across the existing rails:

- email: send, reply, forward, draft;
- calendar: create, update, cancel, invite;
- Slack: post, DM, thread reply;
- GitHub: create issue, comment, create branch, open PR, request review;
- Jira: create issue, comment, transition;
- Notion: create page, append block;
- Drive: create doc, share, move;
- CRM: create note, update deal stage, create task (HubSpot/Salesforce);
- artifacts: publish, update, share.

Phase 2 (C2-C3): 50+ actions including HR (time off request, profile update),
finance (invoice draft, payment proposal), procurement and support macros.
Writes to money/HR remain dual-approval and read-only until certified.

### 6.3 Connector fabric

Read + write + webhook per provider, typed resources, delta sync, deletion
propagation, field mapping, per-connection scopes, health, rate limits and
backfill. The existing 20 native providers and Nango catalog are the base; the
first new work is directory scopes (Google/Microsoft) and CRM write actions.

---

## 7. Voice and calling

- **V1 (C3):** real-time voice in web and desktop. Streaming STT, TTS, VAD,
  barge-in, tool calls, spoken citations, interrupt. A voice session is a
  A voice session is a DSH session with an audio transport.
- **V2 (C3-C4):** inbound number. Greeting, identification, intent, routing,
  voicemail, transcript/summary into memory, commitments, handoff to a human.
- **V3 (C4-C5):** outbound calling with per-call approval, consent, recording
  policy, do-not-call, warm transfer, retention.

The voice stack is separate from the Go API as a media service (LiveKit +
Pipecat/LiveKit Agents), but every tool call and approval goes through the
Kernel and the same policy.

---

## 8. Governance

- **Policy engine:** risk class x role x employee x workspace x data label x
  budget x time window. Decisions are deterministic; no LLM approval.
- **Approval chains:** reporting line, delegation, four-eyes for critical,
  step-up MFA, expiry and default deny.
- **Consent ledger:** per connector, per action, per data use; recording
  consent for voice.
- **Audit:** append-only; every action, approval, model call, tool call and
  data export.
- **Kill switch:** stop one employee, one department, one workspace.
- **Budgets:** per employee/day/month; hard stop or approval.
- **Simulation:** dry-run for every action; sandbox for code and browser.
- **Data boundaries:** tenant, space, sensitivity, region, retention, legal
  hold.

---

## 9. Data and deployment

| Mode | Persistent data | Local data | Who operates |
|---|---|---|---|
| **Breno Cloud** (default) | Breno Postgres/Neo4j/S3, encrypted | cache, drafts, open files | Breno |
| **Customer cloud / on-prem** | customer's data plane | cache, drafts | customer |
| **Desktop client** | none (thin client) | cache, drafts, offline working set | user |

- Persistent memory is server-side by decision. The device is not a source of
  truth.
- Encryption at rest, TLS in transit, tenant isolation (RLS), BYOK for model
  keys, region pinning, deletion receipts, DPA and subprocessor list.
- No local-first sync in v1; the desktop app caches and queues work, then
  reconciles with the server.

---

## 10. Packaging

The full rate card is in the decision record (D7). Summary:

- **Individual:** coins, no subscription; packs in USD/NGN; free tier 100
  coins.
- **Team:** per seat/month; includes personal + shared employees and coins;
  extra employees and coins as add-ons.
- **Custom:** annual platform fee for private cloud, enterprise or sovereign
  deployment.
- **Models:** hosted (coins, margin), BYOK (operation coins only), local
  (custom).

Every plan exposes: seats, employees, concurrency, coins, storage, connectors,
SSO/SCIM, audit, retention and SLA.

---

## 11. Milestones

### C0 - Foundation (weeks 0-6)

**Goal:** a governed employee can do a real multi-step task and survive a
restart.

- DSH adapter: pinned profile, container, JSON-RPC session, event mirror,
  cancel, budgets, approval bridge.
- Durable Postgres `agent_sessions` / `agent_events` / `agent_jobs` with leases,
  heartbeat and reaper; replace the in-memory agent queue and workflow claims.
- Breno MCP bridge: company context, memory, typed actions, approvals,
  artifacts.
- Approvals Inbox in the main navigation; approval chains up the reporting
  line; step-up MFA for R3+.
- Employee builder v1: name, role, instructions, tools, skills, model,
  autonomy, budget, schedule.
- Action catalog v1: 20 typed actions with dry-run and idempotency.
- Coding employee alpha: container, branch, PR, review request; never merge.
- Fix the governance holes: policy-derived gate authority, manager-only
  workflow authoring, enforced plugin signing, remove advertised but
  unimplemented actions.
- Surface the product behind `company_os`; keep the old redirect only for
  workspaces that have not opted in.

**Acceptance:** 20-step task with read + approval + one write; kill/restart
resumes without duplicate write; approval inbox routes to the right human;
coding PR opens and cannot merge.

### C1 - Workforce (weeks 6-14)

- Subagents, delegation, agent-to-agent messages, shared artifacts.
- Employee lifecycle: onboarding, probation, review, promotion, offboarding.
- Goals/KPIs, performance dashboard, budgets, per-employee model.
- Skill packages v1 (WASM tools), library install, Teach, import/export.
- Org chart from Google/Microsoft directory; manager routing.
- Action catalog v1.1: 30 actions; CRM notes/tasks; Notion/Drive.
- Voice v1 design and prototype.

**Acceptance:** a manager creates a Sales Rep and a Support Agent, assigns
goals and budgets, watches a week of runs, approves or rejects actions, and
sees performance; a subagent completes a delegated task.

### C2 - Company graph (weeks 14-24)

- Company model: departments, positions, processes, policies, goals, KPIs,
  customers, vendors.
- HubSpot/Salesforce read + write (notes, tasks, deal stage); directory sync.
- BambooHR read; finance read (QuickBooks/Xero) behind flags.
- Company context packet for employees; "who owns/approves/what is the policy"
  answers with citations.
- Evals v1: golden tasks per role; success, groundedness, cost.
- Action catalog 50+ with compensation where possible.

**Acceptance:** ask "who owns account X, who approves a 10% discount, and what
is our refund policy?" and get a cited answer; an employee routes an approval to
the account owner's manager.

### C3 - Voice (weeks 20-32)

- Real-time voice chat in web and desktop; spoken citations; barge-in.
- Inbound telephony v1: number, greeting, routing, voicemail, transcript and
  summary into memory.
- Voice actions with the same policy; recording consent; retention.
- Outbound calling design and consent ledger.

**Acceptance:** a phone call to the company number is answered by an employee,
answers from company knowledge, books a meeting with approval, and leaves a
summary and commitments in memory.

### C4 - Ecosystem and desktop (weeks 28-40)

- Plugin platform v2: executable, signed, permissions, private catalog.
- Marketplace v1: publisher identity, verified badge, reviews, version pinning.
- Desktop alpha: Tauri shell, local cache, offline drafts, signed installers.
- Skill marketplace; partner packs for Sales/Support.
- Multi-agent supervisors; department packs.

### C5 - Enterprise (weeks 40-52)

- Custom deployment GA: private cloud, enterprise, sovereign; SSO/SCIM, audit
  export, retention, region pinning, 99.9% SLA.
- Outbound calling GA with consent and transfer.
- Advanced governance: separation of duties, simulation, kill switch,
  insurance-grade audit.
- Cost and capacity: per-employee budgets, model routing, gross-margin
  dashboards.

---

## 12. In scope, out of scope, non-goals

**In scope:** company model, employees, Kernel, skills, plugins, connectors
(read/write), actions, approvals, audit, voice, desktop, marketplace, billing,
custom deployment.

**Out of scope for v1:** replacing the ERP/CRM as the system of record;
autonomous money/HR/legal decisions; training foundation models; consumer
social; hardware; voice cloning; unsupervised browser/computer control;
cryptocurrency payments.

**Non-goals:** "fully autonomous company with no humans"; Breno is
**supervised autonomy**. The product's promise is leverage with control, not
abdication.

---

## 13. Migration from the MVP

- **Keep:** knowledge capture, retrieval, memory, graph, spaces, labels,
  sharing, export/import, MCP, API/SDK, audit, RLS. These are the substrate.
- **Surface:** employees, workflows, routines, approvals, skills, plugins,
  artifacts, brands, business brains, commitments, actions. Remove the
  redirects when `company_os` is on.
- **Rename in UI:** agents -> employees; workflows -> work; approvals -> inbox;
  routines -> schedules (API can keep old names).
- **Retire:** the "hidden, not deleted" policy; the MVP promise as the product
  definition. Keep the MVP document as history.
- **Data:** additive migrations only; no destructive rename of organizations
  to workspaces; new tables for the company model and harness sessions. Backfill from
  existing documents/entities where possible.
- **Docs:** `AGENTS.md`, `README.md`, `docs/ENGINEERING_PRINCIPLES.md` and the
  MVP inventory point to this document.

---

## 14. Success metrics

| Area | Metric | Target (first 12 months) |
|---|---|---|
| Activation | Workspace creates an employee and runs a task in 24h | 40% |
| Workforce | Weekly active employees per workspace | 3+ |
| Autonomy | Share of actions auto-approved (R0/R1) | 60-70% |
| Safety | Critical actions without required approval | **0** |
| Reliability | Sessions resumed after restart without duplicate side effect | 99% |
| Quality | Golden-task success per role | 80%+ |
| Value | Hours saved per employee per week (customer-reported) | 5+ |
| Economics | Gross margin per workspace | 60%+ |
| Retention | Logo retention after 6 months | 85% |
| Portability | Export completeness and success | 100% |

---

## 15. Risks

| Risk | Mitigation |
|---|---|
| Approval fatigue | Good defaults, risk tiers, batching, delegation, clear payloads |
| Agent errors cause damage | Sandboxes, dry-run, idempotency, compensation, caps, kill switch |
| Model cost overruns | Budgets, routing, BYOK, per-run ceiling, margin dashboards |
| Data residency / legal | Custom deployment, DPAs, region pinning, legal review |
| Open-source license contamination | Apache/MIT/BSD only in shipped product; legal review |
| Marketplace abuse | Signing, permissions, review, revocation, private catalogs |
| Scope explosion | C0-C5 gates; each milestone has acceptance tests |
| Trust | Human control, audit, honest refusals, no fake success |

---

*This is the new plan of record. The next action is C0: the DSH adapter, the
durable session record, the Breno MCP bridge and the approvals inbox.*
