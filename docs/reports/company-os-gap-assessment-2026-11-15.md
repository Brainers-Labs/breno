# Breno as a Company Operating System — Gap Assessment and Build Plan

**Date:** 2026-11-15
**Scope:** the whole product, read-only. This is a strategy document, not a code change.
**Question:** how far is the codebase from a company operating system — a fully
agentic layer that connects to a company's external tools, understands the
company, creates and runs agents as employees, installs skills/plugins, talks
and calls, and acts with permission — with data on the device or in Breno's
cloud?

---

## 0. Verdict

The repository contains **excellent primitives for a governed company OS** and
**almost none of the product that makes it one.**

What is real: tenant isolation, RBAC, spaces, sensitivity labels, audit, a
shared read rule, knowledge capture/retrieval, organizational memory, a
knowledge graph, 20 read connectors plus a 1,035-app catalog, versioned agent
definitions with tool grants and risk ceilings, a deterministic action policy
engine, approvals with TTL and role gates, a workflow DAG with approval steps,
a versioned skill library with Teach Breno, and a WASM sandbox.

What is missing or only scaffolded: a real agent harness (today every custom
agent is a single prompt → JSON call), durable execution (agent tasks live in
an in-memory channel; workflow steps are process-local goroutines), executable
skills and plugins (plugins are registry entries nothing ever runs; skills are
prose), event triggers (they log and do nothing), a company model (no org
chart, departments, goals, KPIs, systems of record), write actions (seven, with
no dry-run, idempotency or rollback), voice (transcription only — no real-time
voice, no telephony), a desktop/on-device runtime (none exists), and any
marketplace or install path for third-party capabilities.

The product surface that does exist for agents, routines, workflows,
approvals, skills, plugins, artifacts, brands and business brains is
**hidden behind redirects** by product decision. A company OS cannot be
hidden.

**Maturity score: 1.6 / 4.** The data, identity and governance layers are
3–4; the agency layer is 0.5–1.5. This is an execution and productization gap,
not a rewrite — but it is a multi-quarter build, not a phase.

---

## 1. The bar: what a company OS must do

A company OS is not a chatbot with tools. It is a system that:

1. **Models the company** — people, teams, roles, reporting lines, goals, KPIs,
   processes, policies, customers, vendors, systems of record, decisions and
   commitments, with provenance and time.
2. **Connects to the company's tools** — two-way (read and write), with
   webhooks, permissions mapped from the source, and typed resources.
3. **Employs agents** — each agent has a role, manager, instructions, skills,
   tools, model, autonomy level, budget, schedule and performance record.
4. **Runs a harness** — a durable plan → act → observe loop with tools,
   subagents, checkpoints, human approval, sandboxed execution, streaming and
   cancellation.
5. **Acts with permission** — typed actions, risk classification, approval
   chains, separation of duties, consent, audit, idempotency, rollback and
   budgets.
6. **Talks and calls** — real-time voice conversation and telephony with
   consent, recording rules, transfer and summaries into memory.
7. **Runs anywhere** — a signed installer on macOS, Windows and Linux, a local
   data store, offline operation, and optional sync to Breno's cloud.
8. **Stays governable** — every run traceable, every action auditable, every
   agent stoppable, every cost attributable, every data boundary enforced.
9. **Evolves** — a signed skill/plugin marketplace and an eval loop that
   measures whether agents actually do their jobs.

Today Breno has strong pieces of 1 (knowledge, not structure), 2 (read), 4
(workflow DAG only), 5 (narrow), and 8 (audit/policy, incomplete). It has
almost nothing of 3, 6, 7 and 9.

---

## 2. Scorecard against the bar

Scores: 0 absent · 1 scaffold · 2 partial · 3 usable · 4 strong.

| Capability | Current state | Score | Verdict |
|---|---|---|---|
| Identity, tenancy, RBAC | JWT sessions, orgs, roles, RLS, forced policies, spaces, labels, audit | **3.5** | Strong |
| Knowledge capture & retrieval | 25 MB uploads, OCR/audio/Office/HTML, hybrid retrieval, citations, export/import | **3.5** | Strong |
| Organizational memory & graph | memory tiers, decisions, commitments, temporal supersede, Neo4j, provenance | **3** | Strong primitives, split stores |
| Read connectors | 20 native providers, 1,035-app Nango catalog, 7 Nango-ingesting sources | **3** | Broad catalog, shallow ingestion |
| Write actions | 7 action types (email, calendar, Slack, GitHub issue, Jira issue, WhatsApp send, artifact publish) | **1.5** | Demo-grade |
| Agent definitions ("employees") | Versioned definitions: instructions, tool grants, risk ceiling, approval policy, skills, visibility | **3** | Good model, no lifecycle/UI |
| Agent harness/runtime | Single prompt → JSON; only ReportAgent loops (3 turns, one tool) | **1** | The core gap |
| Workflow engine | DB rows + in-process goroutine DAG, HumanApproval steps | **1.5** | Useful, not durable |
| Approvals | Real rows, TTL, role gates, four-eyes for critical, audit | **2.5** | Good, no UI/step-up/hierarchy |
| Skills | Versioned prose procedures, Teach Breno, 19-skill library, 2 toolkits | **2** | Not executable |
| Plugins | Manifest + registry + two sandboxes; nothing executes | **0.5** | Façade |
| Event triggers | Table + router; every match only logs; outbox writer unused | **0.5** | Dead |
| Voice & calling | Audio transcription, WhatsApp voice notes, Zoom recording ingest | **0.5** | No voice agent, no calls |
| Multi-agent | Workflow DAG fan-in/out; no delegation, messaging or shared workspace | **1** | Orchestration only |
| Company model | Knowledge graph + memory; no org chart, departments, goals, KPIs, systems of record | **1.5** | Undefined |
| Desktop / any-OS runtime | Web, mobile, CLI, extension; no desktop app; plugin sandbox POSIX-only | **0.5** | Not installable |
| Local-first / data residency | Self-host Docker/k8s, local storage driver; no device store, offline mode or sync | **1** | Server-centric |
| Observability & evals for agents | OTel spans, metrics; no per-task audit, no agent outcome evals, no budgets | **1.5** | Infrastructure, not product |
| Product surface | Agents, routines, workflows, approvals, skills, plugins, artifacts, brands all redirect to `/knowledge` | **0.5** | Hidden |

**Aggregate: 1.6 / 4.** The foundations are not the problem. The agency layer
is.

---

## 3. What is genuinely strong — keep and build on it

These are rare and should not be rebuilt from scratch.

1. **One read rule, one write rule.** `governance/access` composes spaces,
   private items and sensitivity grants; every retrieval arm, citation, export,
   MCP tool and REST token uses it. This is the trust foundation a company OS
   needs. (The graph explorer bypass and `/search/history` org-wide read found
   in the earlier assessment are exceptions to fix, not reasons to replace it.)
2. **Versioned agent definitions with policy.** `agentdefs` pins instructions,
   tool grants, max risk, per-risk allow/approve/deny, approver roles, TTL and
   skills, and records the exact version a task ran under. This is the right
   "employee contract" model.
3. **Deterministic action policy.** `governance/actionpolicy` maps tool keys to
   risk, resolves membership, applies a ceiling, and re-checks at execution.
   No LLM decides authorization.
4. **Approvals as first-class objects.** Payload, evidence, risk, requester
   kind, TTL, role eligibility, four-eyes for critical, expiry sweeper, audit.
5. **Workflow DAG with human gates.** Steps, dependencies, parallel fan-out,
   approval suspension/resume, governed agent steps.
6. **Skills as versioned procedures.** Candidate → approved → superseded,
   restore, Teach Breno from demonstration, embedded library/toolkits.
7. **WASM sandbox with zero host authority.** The right substrate for
   third-party tools — it is simply not wired to anything.
8. **Connector breadth.** 20 providers and a 1,035-app catalog is a
   distribution asset; write/webhook depth is the gap.
9. **Audit, metering, tracing, RLS, backups.** The operational spine exists.

---

## 4. What is a façade — do not demo it as working

These are the things that look built in the repository but are not usable
end to end today.

| Claim | Reality | Evidence |
|---|---|---|
| "Plugins run" | Loader registers a manifest; no code ever instantiates a sandbox for a real plugin; installer copies a binary into the plugins dir without its manifest, so an installed plugin is never loadable; uninstall only deletes the in-memory entry; enable/disable is memory-only; signature verification is never called and signs only `name@version` | `plugin/manager/{loader,installer,manager}.go`, `plugin/manifest/signature.go`, `interfaces/http/plugin_handler.go` |
| "Skills execute" | A skill is prose rendered into an agent prompt; `Step.Tool` is a label, never executed; no parameters or templating; the library is embedded at compile time, with no publish/share/upgrade path | `skills/model.go`, `skills/library.go`, `agentdefs/service.go` |
| "Event triggers automate" | `TriggerRouter` matches and logs "executing target action"; it never launches an agent or workflow; the create endpoint does not even store the target IDs; the outbox writer is unused in production; the attention subscriber listens to events nothing publishes | `events/router.go`, `interfaces/http/event_handler.go`, `events/outbox.go`, `bootstrap.go` |
| "Workflows are durable" | Rows survive; execution does not. Steps are goroutines, claimed by a process-local mutex, run on `context.Background()` with no per-step deadline; crash recovery re-runs side-effecting steps at least once; cancel leaves running steps going | `agent/application/workflow_engine.go`, `workflow_approvals.go` |
| "Agents are agentic" | Every built-in except ReportAgent is one model call; CustomAgent builds one prompt and returns a summary plus proposed actions; there is no tool-result loop, no observation step, no subagent, no checkpoint | `agent/application/agents/{base,custom_agent}.go`, `orchestrator.go` |
| "Agent tasks are reliable" | Tasks are queued on an in-process channel (32 workers, 1,000 deep); a crash loses them; there is no recovery, lease, heartbeat, cancel or per-task timeout beyond 5 minutes | `agent/application/orchestrator.go` |
| "Seven write actions" | Email send, calendar create, Slack post, GitHub issue, Jira issue, WhatsApp send, artifact publish. WhatsApp send has no executor registered, so it fails at execution; no dry-run, idempotency key, rollback or provider undo | `actions/enforcer.go`, `actions/wire.go`, `actions/service.go` |
| "Voice" | Audio in → text out (transcription). No TTS, no streaming STT, no VAD, no barge-in, no phone number, no inbound/outbound call control | `interfaces/http/voice_handler.go`, `bootstrap.go` |
| "Employees" | Definitions are real at the API, but there is no org chart, department, manager, goals, KPIs, per-agent model, budget, performance review or onboarding; one schedule per agent via routines; the whole surface is hidden | `agentdefs/definition.go`, `routines/repository.go`, `apps/web/next.config.ts` |

The pattern is consistent: **the schema and policy exist; the runtime does
not.** That is why the next phase is a harness and a durable execution layer,
not more tables.

---

## 5. The seven structural gaps

### Gap 1 — There is no harness

A harness is the loop that turns a model into an employee: system prompt +
tools + observations + checkpoints + permissions + streaming + cancellation,
with subagents and skills. Breno has orchestration (a queue and a DAG) but no
harness. The closest thing is ReportAgent's three-turn loop around one tool.

Consequences: agents cannot investigate, use a tool, read the result, decide
the next step, ask a clarifying question, wait for an approval and continue.
They produce one answer and a list of proposed actions. That is a workflow
step, not an employee.

### Gap 2 — Execution is not durable

Agent tasks are in memory. Workflow steps are goroutines with a process-local
claim. There is no lease, heartbeat, checkpoint, idempotency key or
compensation. A restart loses tasks and re-runs side effects. This is
unacceptable for an agent that sends email, updates a CRM or schedules a
meeting.

### Gap 3 — There is no company model

Breno understands documents, entities, memories and decisions. It does not
know the company's **structure**: who reports to whom, which department owns
which process, what the goals and KPIs are, which systems of record exist,
which policies apply, who is allowed to approve what. Approvals are role-based,
not hierarchy-based, so "ask my boss" is not expressible.

### Gap 4 — Action breadth and reversibility are too thin

Seven actions cannot run a company. There is no CRM update, no document
create/share, no HR action, no finance action, no project transition, no
procurement, no publishing, no browser/computer use. There is no dry-run, no
idempotency key, no compensation, no rate/cost budget and no rollback. An
action that cannot be reversed needs a much stronger approval model than
exists.

### Gap 5 — Voice is a transcription endpoint, not an interface

There is no real-time voice conversation and no telephony. "Calling" needs a
media path (STT/TTS/VAD/barge-in), a call state machine, a number/SIP provider,
consent and recording policy, a tool bridge during the call, transfer and
voicemail, and a summary written into memory. None of it exists.

### Gap 6 — There is no installable, local runtime

The product is a server plus web/mobile/CLI/extension clients. There is no
desktop app, no local database, no offline mode, no sync engine, no signed
installer and no on-device model. The plugin process sandbox is POSIX-only and
the API itself does not compile for Windows because of it. "Installable on any
OS, data stays on the device" is not possible in the current shape.

### Gap 7 — The ecosystem and the governance edges are incomplete

No skill/plugin marketplace, no publisher identity, no enforced signing, no
host functions for plugins, no permissions consent UI, no upgrade path. On the
governance side, the workflow approval gate takes its risk and approver roles
from user-supplied node input, and any member can author and submit a workflow
— a member can choose a low risk and member-level approvers for their own gate.
The company OS cannot ship with that hole.

---

## 6. Target architecture

```
┌────────────────────────────────────────────────────────────────────┐
│ SURFACES                                                           │
│  Web · Desktop (macOS/Win/Linux) · Mobile · Voice · CLI · MCP/SDK   │
│  Slack/Teams · Email · Browser extension                           │
├────────────────────────────────────────────────────────────────────┤
│ WORKFORCE                                                          │
│  Employees (agents) · Org chart · Goals/KPIs · Schedules · Budgets │
│  Onboarding · Performance · Delegation · Inbox · Task board        │
├────────────────────────────────────────────────────────────────────┤
│ HARNESS (Breno Kernel)                                             │
│  Session/thread · plan-act-observe loop · tools · skills ·         │
│  subagents · checkpoints · approvals · streaming · cancellation    │
├────────────────────────────────────────────────────────────────────┤
│ COMPANY MODEL                                                      │
│  People/teams/roles · processes · goals/KPIs · policies ·          │
│  customers/vendors · systems of record · decisions/commitments     │
│  (knowledge graph + structured facts + temporal provenance)        │
├────────────────────────────────────────────────────────────────────┤
│ ACTION & CONNECTOR FABRIC                                          │
│  Typed actions (read/write) · webhooks · OAuth scopes ·            │
│  dry-run · idempotency · compensation · rate/cost limits           │
├────────────────────────────────────────────────────────────────────┤
│ GOVERNANCE                                                         │
│  Policy engine · approval chains · separation of duties ·          │
│  consent ledger · audit · kill switch · budgets · evals            │
├────────────────────────────────────────────────────────────────────┤
│ DATA PLANE                                                         │
│  Cloud (multi-tenant RLS) · Self-host · Local-first device store   │
│  Sync/CRDT · E2E encryption · BYOK · region pinning · backups      │
└────────────────────────────────────────────────────────────────────┘
```

### 6.1 Reuse map

| Target component | Reuse from today |
|---|---|
| Harness session loop | `agent/orchestrator.go`, `agents/base.go`, `agent/domain` |
| Tool registry | `governance/actionpolicy`, `actions.Service`, MCP tools, retrievers |
| Approval suspension | `approvals`, `workflow_approvals.go`, `actionpolicy.Decide` |
| Durable queue | `processing_jobs`/`sync_jobs` leasing idiom, `cluster.Leader` |
| Workflow DAG | `workflow_engine.go` (keep the model, replace execution) |
| Company model | `intelligence/memory`, `canonical_entities`, `documents`, `trust` |
| Connector read | 20 providers, Nango client, sync queue |
| Connector write | `actions/nango_actions.go`, `actions/connections.go` |
| Skills | `skills` versioning, `teach.go`, `library/*.md` |
| Plugins | WASM sandbox, manifest, permissions |
| Voice | transcription providers, meetings pipeline, WhatsApp voice notes |
| Desktop/local | CLI (Go), web app, storage abstraction |
| Governance | `governance/access`, `labels`, `audit_logs`, `platformadmin` |

### 6.2 The harness contract (the most important spec)

A harness session should be a persisted event stream:

```
session_started
user_message
model_request (model, prompt, tools, budget)
model_response (text, tool_calls)
tool_started (name, args, risk)
approval_requested (action, payload, risk, approvers)
approval_decided (allow/deny, actor)
tool_result (observation)
checkpoint (context snapshot, step index)
session_paused / session_resumed / session_cancelled
session_completed
```

Rules:

- **Every step is checkpointed.** A crash resumes at the last checkpoint, not
  from the beginning.
- **Every tool call is claimed under a lease** and is idempotent by
  `(session_id, step_index, tool_call_id)`.
- **Approval is a tool result that suspends the session**, not a separate
  workflow. Resume continues the same conversation with the decision attached.
- **Budgets are hard stops**: max steps, max tokens, max coins, max wall time,
  max tool calls per risk class. Exceeding a budget pauses for approval or
  fails honestly.
- **Tools are typed**: name, description, JSON Schema, risk, required scopes,
  dry-run support, idempotency, compensation, rate limit, cost.
- **Subagents are child sessions** with their own budget, tools and memory
  scope; the parent receives a result, not a transcript.
- **Skills are loaded as packages**, not pasted into the prompt: a skill can
  contribute instructions, examples, tool allow-lists and optional executable
  tools.
- **Streaming is the default** for UI and voice; polling is the fallback.
- **Cancellation is cooperative and enforced** at tool boundaries and model
  calls.
- **Everything is traced** with `session_id`, `step_index`, `tool_call_id`,
  model, tokens, cost and latency.

### 6.3 Employee model

An employee is a governed agent definition plus an operating envelope:

| Field | Today | Needed |
|---|---|---|
| Name, avatar, description | yes | keep |
| Instructions | yes (8k chars) | keep, add examples |
| Runtime | yes (8 choices) | keep; harness replaces single-shot |
| Department / team | no | add |
| Manager / reports-to | no | add |
| Role / job title | no | add |
| Goals / KPIs | no | add |
| Skills | yes (IDs) | keep; executable skills |
| Tools / grants | yes | keep; per-tool scopes |
| Model | global per runtime | per employee |
| Autonomy | risk ceiling + per-risk policy | keep; add "probation/promoted" |
| Budget | none | coins/tokens per day/month |
| Schedule | one routine | multiple schedules + event triggers |
| Memory scope | org + private | per-employee working memory |
| Performance | none | run history, success rate, evals |
| Lifecycle | active/paused/archived | onboard → probation → review → promote → offboard |

Approval routing should walk the reporting line: requester's manager, then
department head, then owner, with delegation and out-of-office. The current
role-only model cannot express "ask my boss".

### 6.4 Voice and calling

| Stage | Scope | Build |
|---|---|---|
| V0 (today) | push-to-talk transcription | keep |
| V1 | real-time voice chat in web/desktop: streaming STT, TTS, VAD, barge-in, tool calls, citations spoken | LiveKit/Pipecat or a WebRTC media server; stream LLM tokens to TTS; tool bridge to harness |
| V2 | inbound telephony: a company number, greeting, intent routing, voicemail, transcript + summary into memory, commitments | Twilio/Telnyx number + media streams; call state machine; consent announcement; recording policy |
| V3 | outbound calling with approval: "call the vendor about the invoice", warm transfer, do-not-call list, recording retention | outbound campaign object with per-call approval, rate limits, jurisdiction rules |

Non-negotiables: announce recording, store consent, allow opt-out, never clone
a person's voice without explicit written consent, and keep the call's tool
permissions identical to the employee's policy.

### 6.5 Skills and plugins as packages

```
skill/
  SKILL.md          # instructions, triggers, examples
  skill.json        # name, version, inputs, required tools, permissions
  tools/            # optional WASM/JS tools with JSON schemas
  resources/        # templates, checklists, examples
  SIGNATURE         # publisher signature over the manifest + file hashes

plugin/
  plugin.json       # capabilities, permissions, host functions, version
  bin/<os>/<arch>   # signed binary, or plugin.wasm
  SIGNATURE
```

Rules: sign the **bytes**, not `name@version`; verify at install and at load;
pin versions; show requested permissions at install; run WASM with explicit
host imports only; run native plugins in an OS-appropriate sandbox (Linux
namespaces/seccomp, macOS sandbox-exec, Windows AppContainer/job objects);
record install/enable/disable/uninstall in the audit log; support revocation.

### 6.6 Any-OS and data residency

Three deployment modes, one product:

1. **Breno Cloud** — current multi-tenant stack; RLS, region pinning, BYOK.
2. **Self-host** — current Docker/k8s; one-command install; no vendor access.
3. **Local-first desktop** — new:
   - embedded Postgres/SQLite + local object store;
   - local model option (Ollama/llama.cpp) for offline reasoning and embeddings;
   - a sync engine that ships an encrypted event log to the cloud when enabled;
   - conflict resolution by event ordering and per-field merge;
   - OS keychain for secrets, encrypted local DB, remote wipe;
   - signed installers (.dmg, .msi, .deb/AppImage), auto-update, code signing.

The harness must be the same code in all three; only the storage, model and
connector transports differ.

---

## 7. Roadmap

### Phase 0 — Stabilize and expose (0–4 weeks)

Goal: make the existing agency surfaces real enough to demo honestly.

1. Fix the two `gofmt` failures and the red CI drift checks.
2. Replace the in-memory agent queue with a Postgres `agent_jobs` queue using
   the `SKIP LOCKED` + lease + reaper idiom already used for processing/sync
   jobs. Add cancel, heartbeat, per-task timeout.
3. Replace workflow step goroutines with the same leased queue; add per-step
   timeout, idempotency key and a "do not re-run side effects" recovery rule.
4. Fix governance holes: workflow gate risk/approvers must come from workspace
   policy, not node input; any-member workflow authoring needs a manager check;
   remove `whatsapp_send` until an executor exists; make plugin signature
   verification mandatory before load.
5. Unhide the surfaces behind a `company_os` feature flag: Employees, Inbox
   (approvals), Workflows, Skills, Plugins, Voice. Keep the MVP redirect for
   workspaces that have not opted in.
6. Ship an Approvals Inbox reachable from the main navigation (today the only
   approval UI is inside a hidden workflow page).
7. Build the first **harness alpha**: a tool-calling loop with max steps,
   checkpointing, approval suspension and streaming, used by CustomAgent.
8. Expand the action catalog to 15–20 typed actions with dry-run and
   idempotency (Notion page, Drive file, Slack DM, GitHub comment, Jira
   transition, calendar update, CRM note, etc.).

Acceptance: an employee can be created, run a multi-step task that reads
knowledge, calls a read tool, asks for approval, resumes, performs one write
action, and is fully audited; a workflow survives an API restart without
duplicating a write.

### Phase 1 — Harness and workforce (1–3 months)

1. Harness v1: subagents, checkpoints, cancellation, budgets, per-employee
   model, local model option, tool schemas, skills as packages.
2. Employee lifecycle: department, manager, goals/KPIs, budget, schedule,
   onboarding templates, probation/promotion, performance view.
3. Org chart and approval routing up the reporting line, with delegation.
4. Event triggers v2: publish document/connector/user events; outbox writer in
   production; triggers launch agents/workflows.
5. Skills v2: executable skills (WASM/JS tools), parameters, tests, import/
   export, install from library/URL.
6. Voice v1: real-time voice chat in web and desktop, with citations and tool
   calls; voice actions gated by the same policy.
7. Desktop alpha: Tauri/Electron shell, local store, offline read/search,
   cloud sync beta, signed installers for macOS/Windows/Linux.

Acceptance: a 20-step employee session survives a kill/restart and resumes;
a subagent completes a delegated research task; a skill with a WASM tool runs
in the sandbox; voice conversation answers from company knowledge with
citations.

### Phase 2 — Company model and ecosystem (3–6 months)

1. Company model: departments, roles, processes, goals/KPIs, policies,
   customers, vendors, systems of record; HR/CRM read connectors first.
2. Action fabric v2: 50+ typed actions, dry-run everywhere, compensation for
   reversible actions, per-action budgets, approval chains, step-up MFA.
3. Plugin platform v2: executable plugins, host functions, permissions
   consent, signing, registry, local/URL install, revocation, audit.
4. Marketplace v1: publisher identity, verified badge, reviews, install
   counts, version pinning.
5. Multi-agent teams: supervisor/subagents, shared task board, agent-to-agent
   messages, handoff, escalation.
6. Inbound telephony v1; outbound calling design and consent ledger.
7. Evals: golden tasks per employee role, success/groundedness/cost metrics,
   regression gates in CI.

### Phase 3 — Run the company (6–12 months)

1. Outbound calling, call transfer, voicemail, call summaries and commitments.
2. Local-first GA: full offline mode, conflict-free sync, E2E encryption,
   remote wipe, on-device models.
3. Department packs: sales ops, support ops, finance ops, people ops, legal
   ops, each with employees, skills, connectors and approvals.
4. Autonomy levels 4–5 with hard guarantees: per-action budgets, dual control
   for money/HR/legal, simulation/dry-run, kill switch, insurance-grade audit.
5. Open-source the harness/kernel with a stable plugin/skill ABI; keep the
   cloud control plane and company data separate.

---

## 8. Top ten improvements, ranked

1. **Build the harness.** Everything else is a tool for it. Without a
   plan-act-observe loop there are no employees, only one-shot prompts.
2. **Make execution durable.** Postgres leases, checkpoints, idempotency,
   cancellation, per-step timeouts. Replace in-memory queues and goroutine
   claims.
3. **Expose the workforce.** Unhide Employees, Inbox, Workflows, Skills,
   Plugins and Voice behind a flag; build the approvals inbox and employee
   builder.
4. **Expand actions with contracts.** Typed schemas, dry-run, idempotency,
   compensation, budgets; 50+ actions before claiming "runs the company".
5. **Close the governance holes.** Workflow gate authority from workspace
   policy; manager-only authoring; enforced plugin signing; remove advertised
   but unimplemented actions; fix RLS recovery.
6. **Build the company model.** Org chart, departments, goals/KPIs, processes,
   systems of record; route approvals up the reporting line.
7. **Do voice properly, then telephony.** Real-time voice first; inbound calls
   second; outbound last, with consent and recording policy.
8. **Ship a local-first desktop runtime.** Embedded store, offline mode, sync,
   signed installers, OS keychain; one harness across cloud/self-host/device.
9. **Make skills and plugins executable.** Signed packages, WASM tools,
   permissions, registry/marketplace.
10. **Instrument the workforce.** Per-run audit, cost budgets, success/quality
    evals, kill switch, SLOs.

---

## 9. Decisions only the owner can make

1. **Product direction.** The repository's MVP is Knowledge Preservation &
   Portability, and `AGENTS.md` says agents/workflows/skills/plugins are
   hidden. A company OS requires surfacing them and rewriting that scope. Is
   this the new plan of record?
2. **Autonomy ceiling.** What may an employee do without a human? Sending
   email and posting to Slack are one thing; moving money, changing HR records,
   signing contracts and calling customers are another. This sets the approval
   matrix and the liability model.
3. **Cloud vs device default.** Is the primary product a cloud workspace with
   an optional desktop client, or a local-first device product with optional
   cloud sync? The data model and sync design depend on it.
4. **First systems of record.** HR, CRM, finance, project tools or email? The
   company model and the first department pack follow from this.
5. **Telephony provider and jurisdictions.** Twilio vs Telnyx vs local
   providers; recording consent, do-not-call, number portability and retention.
6. **Open-source boundary.** Which parts are open source (harness, SDK, plugin
   ABI) and which stay proprietary (cloud control plane, company model,
   marketplace)? License choice matters for plugin authors.
7. **Pricing.** Per employee, per action, per coin, per seat? Agent runs have
   real model and tool costs; today the coin reserve is a two-coin floor and
   workflow steps bypass charging entirely.

---

## 10. Evidence map

| Question | Start at |
|---|---|
| How does an agent run today? | `agent/application/orchestrator.go`, `agents/base.go`, `agents/custom_agent.go` |
| How are employees defined? | `agentdefs/definition.go`, `agentdefs/service.go` |
| How is authorization decided? | `governance/actionpolicy/policy.go`, `governance/actionpolicy/registry.go` |
| How are actions executed? | `actions/service.go`, `actions/wire.go`, `actions/nango_actions.go`, `actions/enforcer.go` |
| How do workflows pause? | `agent/application/workflow_engine.go`, `workflow_approvals.go` |
| How are approvals stored? | `approvals/approval.go`, `approvals/service.go` |
| How do skills work? | `skills/model.go`, `skills/service.go`, `skills/library.go`, `skills/teach.go` |
| Do plugins run? | `plugin/manager/*`, `plugin/sandbox/*`, `plugin/manifest/*` |
| Do triggers fire? | `events/router.go`, `events/outbox.go`, `interfaces/http/event_handler.go` |
| Is voice real? | `interfaces/http/voice_handler.go`, `application/whatsapp`, `application/meetings` |
| Is there a company model? | `intelligence/memory`, `domain/entities`, `migrations/postgres/*` |
| Is it installable anywhere? | `apps/*`, `infra/*`, `plugin/sandbox/process.go` |

---

*This document is an assessment and a plan, not a change. No code was modified
in producing it.*
