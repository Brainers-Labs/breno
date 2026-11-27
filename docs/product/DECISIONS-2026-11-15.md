# Breno Company OS - Decision Record

**Date:** 2026-11-15
**Status:** Accepted by the product owner. Supersedes the MVP plan of record.
**Companion:** `docs/product/COMPANY_OS_SCOPE.md` (the new plan of record).

This record fixes the decisions the owner made on 2026-11-15. It is the
authority for scope, approvals, deployment, systems of record, licensing,
providers, pricing and the first build. Engineering rules in
`docs/ENGINEERING_PRINCIPLES.md` still apply.

---

## D1 - Product scope: from MVP to Company OS

**Decision.** Breno becomes a **Company Operating System**: a governed
intelligence layer that connects to a company's tools, understands its people,
knowledge and decisions, and runs an AI workforce ("employees") that acts with
permission.

The previous MVP promise (Knowledge Preservation & Portability) is now the
**memory substrate**, not the product. The plan of record is
`docs/product/COMPANY_OS_SCOPE.md`. `docs/mvp/feature-inventory-and-milestones.md`
is historical.

**Consequences.**

- The hidden surfaces (agents, routines, workflows, approvals, skills, plugins,
  artifacts, brands, business brains, commitments, actions) become product
  surfaces, shipped behind a `company_os` feature flag and surfaced stage by
  stage.
- "Agents" becomes "Employees" in the product; the API can keep `agents` for
  compatibility.
- Scope work starts with the harness, the employee model and the approvals
  inbox - not more knowledge features.
- Positioning language changes: never "second brain", "AI assistant" or
  "chatbot".

**Why.** The owner wants a system that can run a company, not a library with a
chat box. The existing memory/knowledge/governance layers are the right
substrate for that; hiding the agency layer makes the product incoherent.

---

## D2 - Autonomy and approvals: critical steps always need a human

**Decision.** Every action is classified. Low-risk, reversible, internal work
may run within policy. **Critical work always requires human approval**, and
the most dangerous classes require two people.

| Class | Examples | Default |
|---|---|---|
| R0 Observe | read, search, summarize, retrieve | automatic |
| R1 Internal reversible | create a note, tag, draft, file a document, create a task | automatic within the employee's policy |
| R2 External communication | send email, post to Slack, publish, reply to a customer | **one human approval** (the user or their manager), with a daily send cap |
| R3 Money | payments, refunds, invoices, pricing, transfers, new payees | **two humans** (owner + finance), step-up MFA, amount limits, payee allowlist, callback verification for new bank details |
| R4 HR records | hiring, termination, compensation, reviews, promotions | **two humans** (HR admin + owner), step-up, legal review for termination |
| R5 Contracts / legal | signing, redlines, NDAs, commitments with legal effect | **two humans** (owner + legal), e-signature, never auto-sign |
| R6 Code change | edit code, open a PR, change CI | **human review and merge** (see D12); the agent never merges |
| R7 Production / infrastructure | deploy, change config, rotate secrets | change request + on-call approval + rollback plan |
| R8 Data deletion / export / security | purge workspace, export all data, grant access | owner + security/DPO, audit, legal hold check |
| R9 New connector or scope | connect a system, widen OAuth scopes | admin + security review |

**"Ask my boss" routing.** Approval requests walk the reporting line: direct
manager -> department head -> owner, with delegation (time-bound), out-of-office
fallback and a default deny on expiry. The request shows the exact payload,
a diff, evidence, risk, cost, reversibility and the policy decision. Approval
is never decided by an LLM.

**Why.** The owner's rule: anything that touches code, money, HR records or
contracts must be approved by a human. The existing approval engine is a good
foundation, but it is role-based, not hierarchy-based, and a workflow gate
currently takes its risk and approver roles from user-supplied node input - a
governance hole to close before launch.

**Consequences.**

- Add `reporting_lines` and `delegations` to the company model.
- Approval UI becomes a first-class inbox, not a panel inside a hidden page.
- Approval policy is resolved from workspace policy + the employee's definition,
  never from the run payload.
- Money/HR/contract actions need step-up MFA and a second approver.

---

## D3 - Deployment and data: server-side memory, local working data

**Decision.** The default product is **Breno cloud**. Persistent memory,
knowledge, the company model, agent sessions, approvals and audit live on
Breno's servers. A desktop/mobile client may hold **local working data** -
cache, drafts, open files, ephemeral session context - but not the persistent
company memory.

Custom deployment means the same stack in the **customer's cloud or on-prem**,
with the customer as data controller. Breno does not keep a copy unless the
customer enables support access.

**Why.** The owner chose server-side persistent memory. It keeps the company
model coherent, makes cross-device continuity and team collaboration work, and
avoids the hard problem of multi-device memory sync. Local data is for speed,
offline drafts and privacy-sensitive files, not for the source of truth.

**Consequences.**

- Every client is a thin client over the API for memory; the desktop app caches
  but does not own memory.
- "Data stays on device" is scoped to working files/cache and is disclosed
  honestly; it is not a local-first architecture.
- Encryption at rest, tenant isolation, BYOK for model keys, data processing
  agreement, region pinning and deletion receipts are required.
- Custom deployment is a first-class packaging option (D7), not an afterthought.

---

## D4 - First systems of record: people and customers

**Decision.** Build the company model from these sources, in this order:

1. **People and org structure:** Google Workspace directory and Microsoft 365 /
   Entra ID (users, groups, managers, departments). These are already adjacent
   to existing Google/Microsoft connectors.
2. **Customers and revenue:** HubSpot and Salesforce (accounts, contacts,
   deals, owners, stages).
3. **HR system of record:** BambooHR, then Workday (people, time off, documents;
   no compensation write in phase 1).
4. **Finance:** QuickBooks/Xero (invoices, bills, payments; read first, write
   behind dual approval).
5. **Coding:** GitHub first, then GitLab.

Email, calendar, Slack, Drive, Notion, Jira and Confluence are already
connectors; they become the action rails and the context feed, not the org
model.

**Why.** A company OS needs two axes before anything else: who works here
(org chart, managers, roles) and who pays us (customers, deals, revenue). The
existing connector catalog already covers the collaboration and coding rails;
HR and CRM are the missing company-shape data. Starting with finance or a full
ERP would slow the first useful employee to a crawl.

**Consequences.**

- Add directory scopes to the Google/Microsoft connectors (read-only).
- Add a `departments`, `positions`, `reporting_lines`, `customers`, `vendors`,
  `goals`, `kpis`, `processes`, `policies` schema.
- Do not write to HR/finance in phase 1; read and propose only.
- The first department packs are Sales and Support because the data exists.

---

## D5 - JARVIS review and model-provider strategy

**What "JARVIS" is.** There are several unrelated repositories with that name.
The two that matter:

| Project | Provider used | License | Relevance |
|---|---|---|---|
| [microsoft/JARVIS](https://github.com/microsoft/JARVIS) (HuggingGPT) | **OpenAI ChatGPT / GPT-4** (Azure OpenAI supported) as the controller; **Hugging Face** models as executors | **MIT** | Research architecture (plan -> select model -> execute -> respond). Not a persistent harness, no company model, no approvals, no voice. |
| [AadeshGurav/JARVIS](https://github.com/AadeshGurav/JARVIS) | **local llama.cpp + remote Claude/GPT-4** ("dual brain") | **No license file** (GitHub API returns no license) | Closest to the "autonomous OS" description, but **not usable commercially** without a license from the author. Also 0 stars and no README on the default branch at review time. |

**Decision.** Do **not** copy either JARVIS codebase. Use Microsoft JARVIS only
as an architectural reference (it is MIT and safe to study). Build a
provider-agnostic model layer:

- **Default platform model:** Google Gemini for cost, vision, audio and long
  context.
- **Premium reasoning:** OpenAI and Anthropic.
- **Cost/regional:** Qwen and GLM (already supported).
- **Local/self-host:** Ollama and vLLM.
- **Customer keys:** BYOK for any provider, encrypted at rest, with fallback
  chains and per-agent budgets.
- **Gateway:** a thin in-house router with an OpenAI-compatible surface; use
  LiteLLM's MIT-licensed core as a reference, not a hard dependency.

**Why.** The provider is not the moat; the company model, permissions and
memory are. Locking to one vendor would hurt procurement (enterprise customers
want their own keys) and unit economics (model prices change).

**Consequences.** No JARVIS code enters the product. The model layer becomes a
first-class subsystem with cost, latency, fallback and per-agent selection.

---

## D6 - Commercial licensing: permissive core, careful infrastructure

**Decision.** All new Breno code (harness, SDK, plugin/skill spec, voice
bridge) is licensed **Apache-2.0** (patent grant, commercial-friendly). The
cloud control plane, marketplace operations and company data stay proprietary.
Third-party components must be MIT / Apache-2.0 / BSD / ISC / MPL-2.0 with
legal review; no AGPL/SSPL/custom "source-available" license in the distributed
product.

### Adopt

| Need | Component | License |
|---|---|---|
| Coding-worker reference | OpenHands, SWE-agent | MIT |
| Agent graph / patterns reference | LangGraph, CrewAI | MIT |
| Durable execution (later, if Postgres is not enough) | Temporal | MIT |
| Real-time media | LiveKit server + agents | Apache-2.0 |
| Voice pipeline | Pipecat | BSD-2-Clause |
| VAD / STT / TTS self-host | Silero VAD, faster-whisper, Kokoro, Piper | MIT / MIT / Apache-2.0 / MIT |
| Telephony SDKs | Twilio, Telnyx | MIT SDK; paid service |
| Model gateway reference | LiteLLM core | MIT (enterprise directory separately licensed) |
| Local models | Ollama, vLLM | MIT / Apache-2.0 |
| Sandboxes / browser | wazero, E2B, browser-use, Playwright | Apache-2.0 / Apache-2.0 / MIT / Apache-2.0 |
| Desktop shell | Tauri | Apache-2.0 / MIT |
| Local store | SQLite | Public domain |
| Graph alternative | Apache AGE on Postgres | Apache-2.0 |
| Cache alternative | Valkey | BSD-3-Clause |

### Avoid in the distributed product

| Component | Why |
|---|---|
| Dify | Modified Apache-2.0: **no multi-tenant service** without a commercial license, and logo/copyright restrictions |
| n8n | Sustainable Use License: internal use only; hosting it as a service needs a commercial license |
| Open WebUI | Custom BSD-3-style license with branding/usage conditions; review before embedding |
| Flowise | Archived, custom license; not a stable dependency |
| Microsoft AutoGen | Repository license reported as CC-BY-4.0; not a code license to build on |
| MinIO | AGPL-3.0; avoid bundling in a distributed commercial product (use S3/R2 or SeaweedFS) |
| Neo4j Community | GPL-3.0; using it as a separate service is common but get legal review, or move the graph to Apache AGE |
| Redis 7.4+ | RSALv2/SSPL; pin 7.2 or use Valkey |
| Grafana / Tempo | AGPL-3.0; fine as internal ops tooling, not as part of the shipped product |

**Note:** this is engineering guidance, not legal advice. The final dependency
list needs a license review before the first paid contract.

**Why.** The owner wants to reuse open source commercially and even open-source
the harness/SDK/calling. Permissive licenses make that possible; AGPL/SSPL and
"source-available" licenses create disclosure or multi-tenant restrictions that
would block a commercial company OS.

---

## D7 - Packaging and pricing

**Decision.** Three motions, with agents as a visible dimension.

### 1. Individuals - coins

No subscription. Buy coins; spend them on work.

| Pack (USD) | Coins | Effective |
|---|---|---|
| $10 | 1,000 | $0.010/coin |
| $25 | 2,750 | $0.0091/coin |
| $50 | 6,000 | $0.0083/coin |
| $100 | 13,000 | $0.0077/coin |

Naira packs keep the existing PPP pricing: N4,500 / 500; N16,000 / 2,000;
N38,000 / 5,000; N72,000 / 10,000; +7.5% VAT at checkout.

Free tier: 100 coins, 1 employee, 100 items.

### 2. Teams - per human seat, monthly, with included employees and coins

| Plan | Monthly (annual) | Min seats | Employees included | Coins / seat / mo | Included |
|---|---|---|---|---|---|
| Team | $39 ($32) | 3 | 1 personal + 3 shared | 2,500 | SSO, approvals, 50 connectors, 100 GB, email support |
| Business | $79 ($66) | 5 | 1 personal + 15 shared | 6,000 | SCIM, audit export, unlimited connectors, 500 GB, priority |
| Scale | $129 ($107) | 10 | 1 personal + 40 shared | 12,000 | dedicated environment, custom retention, 2 TB, 99.9% SLA |

- **Extra shared employee:** $19 / $15 / $12 per agent/month by plan; packs of 5.
- **Concurrency:** 3 / 10 / 30 simultaneous employee runs.
- **Overage:** coins at pack rates; no surprise model bills.
- **Nonprofit / education:** 30% off.
- **Trial:** 14 days, 5 seats, 1,000 coins, 3 shared employees.

Naira team pricing (PPP, +7.5% VAT): Team N12,000/seat/mo; Business
N24,000/seat/mo; Scale N39,000/seat/mo.

### 3. Custom deployment

| Package | Annual from | Includes |
|---|---|---|
| Private cloud | $30,000 | 25 seats, 10 shared employees, one region, BYOK, SSO, 99.9% SLA, onboarding |
| Enterprise | $75,000 | 100 seats, 50 shared employees, multi-region, dedicated VPC, 99.95% SLA |
| Sovereign / on-prem | $150,000+ | customer-controlled data plane, air-gapped option, custom connectors, 24/7 |
| Setup | $10,000-$50,000 | deployment, identity, connectors, first two employees |

Overage: per seat, per employee and per coin at list rates. Custom contracts
are annual, invoiced; no self-serve.

**Why.** Individuals should not pay a subscription before they see value; coins
map to variable model/tool cost. Teams buy seats because the product is
collaborative and governed; seats alone under-price the workforce, so employees
are a second axis. Custom deployment prices the data-residency/security work
honestly.

**Consequences.** Billing needs a catalog of plans, seats, agent slots, coin
wallets, entitlements, proration, VAT and dunning. The existing coin ledger is
a start; it is not a subscription system.

---

## D8 - External model integration

**Decision.** Three ways to bring a model, one metering system:

1. **Breno-hosted models** - included in coins. Gemini default; OpenAI,
   Anthropic, Qwen, GLM selectable per employee. Cost is passed through with a
   published margin (target 1.3x model cost plus operation coins).
2. **BYOK** - the customer connects their own provider key (OpenAI, Anthropic,
   Google, Azure OpenAI, OpenRouter, Qwen, GLM, or a compatible endpoint). Keys
   are encrypted, org-scoped, optionally employee-scoped; the customer pays the
   provider directly. Breno charges operation coins only. BYOK is included on
   Business and Scale; Team can add it for $49/workspace/month.
3. **Local / self-host** - Ollama or vLLM in the customer's environment, for
   custom deployment and regulated customers. Included in custom contracts.

All paths go through the model gateway: OpenAI-compatible, per-org rate limits,
per-employee budgets, fallback chain, latency/cost telemetry, PII redaction
option, and a "no training on your data" contract for hosted models.

**Why.** Enterprises will not standardize on one model; procurement wants their
own keys; some customers want no external model at all. A gateway protects the
product from provider churn and makes cost attributable.

---

## D9 - Voice and calling

**Decision.** Build voice in three stages and reuse permissive components:

1. **V1 - real-time voice chat** (web + desktop): streaming STT, TTS, VAD,
   barge-in, tool calls, citations spoken, interrupt/stop. Media: LiveKit
   (Apache-2.0); pipeline: Pipecat (BSD-2) as reference or LiveKit Agents;
   STT: Deepgram or faster-whisper; TTS: ElevenLabs or Kokoro/Piper; VAD:
   Silero.
2. **V2 - inbound telephony:** a company number, greeting, intent routing,
   voicemail, transcript and summary into memory, commitments. Telephony:
   Twilio or Telnyx (paid service; MIT SDK) or LiveKit SIP.
3. **V3 - outbound calling:** per-call approval, consent announcement,
   recording policy, do-not-call list, warm transfer, retention. Never clone a
   person's voice without written consent.

**Why.** The owner explicitly wants calling and voice interaction. The current
code only transcribes audio; a real voice product needs a media path and a call
state machine, not another endpoint.

**Consequences.** A new voice service (polyglot is acceptable) alongside the Go
API; call records and transcripts become knowledge items with their own
retention and consent metadata; voice tools use the same action policy.

---

## D10 - Harness: DSH is the execution kernel

**Decision.** Use **DeepSeek Harness (DSH) 0.2.2-rc.1** as the execution
kernel. Breno does not build a second agent loop. Breno builds the control
plane, the MCP bridge, the approval bridge, the session adapter and the
creative/voice services around DSH.

DSH provides: the plan-act-observe loop, tools, subagents, workflows, skills,
MCP, office/document skills, session persistence, sandbox policies, headless
mode and a JSON-RPC SDK. Its published packages are MIT/BSD; `libreoffice-kit`
is MPL-2.0. See `docs/product/HARNESS-DSH-EVALUATION-2026-11-15.md`.

**Boundary.** DSH is a single-user, coding-first runtime. It has no tenancy,
company model, approval hierarchy, budgets, audit, connector actions, billing
or voice. Those stay in Breno.

**Integration contract.**

- One DSH process per employee session, in a container, no host secrets.
- Use `dsh --profile sdk` (JSON-RPC over stdio) as the stable seam; pin the
  version and never import DSH internals into the Go server.
- Breno MCP server exposes `breno_company`, `breno_memory`, `breno_actions`,
  `breno_approvals` and `breno_artifacts`.
- Mirror every event and tool call to `agent_events` in Postgres; DSH JSONL is
  a local cache, not the source of truth.
- Approvals bridge to the Breno Inbox; critical actions still require the
  D2 two-person rules.
- `workspace-write` plus a container, never `danger-full-access` for an
  employee.
- Per-employee model via `dsh-llm-pi-ai` and Breno's model gateway/BYOK.

**Durability.** Postgres `agent_sessions`, `agent_events` and `agent_jobs` with
`SKIP LOCKED`, leases, heartbeat and a reaper. DSH owns the loop; Breno owns
the durable record and the restart policy.

**Creative and voice.** DSH has strong document skills, no native image, video,
design or voice generation. Build `breno-image`, `breno-video`, `breno-design`
and the LiveKit/Pipecat voice service as MCP/media services. Do not stretch DSH
into them.

**Fallback.** The adapter interface lets Breno swap the kernel (for example an
OpenHands coding worker or a future native Go loop) without changing the
control plane. DSH is the first implementation, not an irrevocable dependency.

**Why.** Building an equivalent loop in Go would take months and still lack
DSH's tools, office skills, subagents, workflows, MCP and provider layer. DSH
gets C0 to value faster; Breno's differentiation is the company model,
governance and actions, not the loop itself.

---

## D11 - Company model

**Decision.** Add a structured company model alongside the knowledge graph:

- `departments`, `teams`, `positions`, `reporting_lines`, `delegations`;
- `goals`, `kpis`, `processes`, `policies`;
- `customers`, `vendors`, `systems_of_record`;
- temporal facts with source, confidence and validity;
- links from people/customers/processes to documents, decisions and memories.

Populate it first from Google Workspace/Microsoft 365 directory and
HubSpot/Salesforce; then BambooHR/Workday; then QuickBooks/Xero. The model is
read-mostly in phase 1; writes are proposed and approved.

**Why.** Without structure, "understands the company" is just retrieval. The
company model is what lets an employee answer "who owns this account?", "who
approves this invoice?", "what is our refund policy?" and "who is on leave?".

---

## D12 - Coding employee: pull request, human review, no merge

**Decision.** A coding employee works only in an isolated sandbox with a
scoped repository token:

1. Clone the repo; create a branch `agent/<employee>/<task>`.
2. Make the change; run the project's tests/lint/build.
3. Commit with a signed, conventional message; push the branch.
4. Open a pull request with: what changed, why, risk, test plan, screenshots or
   logs, rollback note, and the employee/version that produced it.
5. Request review from CODEOWNERS; apply the `agent` label; wait.
6. Respond to review comments and push fixes; never approve or merge.
7. A human reviews, approves and merges under branch protection; CI must pass.
8. Post-merge: watch the pipeline; if it fails, open a revert PR (does not
   revert directly).

Hard rules: no direct push to `main`; no production secrets; no force-push; no
branch-protection bypass; no self-approval; no merging; no deploying. The
scoped token is short-lived and limited to the one repository.

**Why.** This is the owner's explicit rule and the only defensible way to let an
agent change code. It also gives a clean audit trail: task -> branch -> PR ->
review -> merge.

---

## D13 - Skills, plugins and the marketplace

**Decision.** Make skills and plugins executable, signed packages.

- **Skill package:** `SKILL.md` + `skill.json` (inputs, required tools,
  permissions) + optional `tools/` (WASM/JS) + resources + signature.
- **Plugin package:** `plugin.json` + `plugin.wasm` or signed native binaries
  per OS/arch + permissions + signature.
- **Verification:** sign the file hashes and manifest; verify at install and at
  load; pin versions; show permissions; audit install/enable/disable/uninstall;
  support revocation.
- **Sandbox:** WASM with explicit host imports; native plugins in an
  OS-appropriate sandbox; no ambient filesystem/network by default.
- **Marketplace:** publisher identity, verified badge, reviews, install counts,
  version pinning, private catalogs for enterprises.

**Why.** The current plugin layer is a registry that runs nothing, and skills
are prose. A company OS needs a safe way for third parties (and customers) to
extend the workforce.

---

## D14 - Harness split: OpenCode for coding, DSH for documents

**Decision.** Use **OpenCode for coding employees** and **DSH for document/office
employees**. Both sit behind the same `harness.Adapter` contract; Breno owns the
session record, approvals, budgets, audit and MCP bridge. This amends D10: DSH
is no longer the only execution kernel.

**Why the split.**

- OpenCode is MIT, has full public source, a headless server + SDK + OpenAPI +
  SSE events, a real permission engine, agents/subagents, skills and MCP. It is
  the stronger base for a coding employee and for a fork if Breno needs to own
  the loop.
- DSH has the strongest office/document skills, subagents, workflows and goals.
  Its full runtime is not publicly installable and has private-package/legal
  risk, so it is a document runtime, not the whole harness.
- One runtime doing both would be worse at one of them.

**Still prove both with a spike:**

- OpenCode: `opencode serve` + Breno MCP + one session + one permission
  `ask`/`respond` + abort/resume.
- DSH: one headless session calls `mcp__breno__search`, asks for permission,
  resumes, completes.

**Gate criteria for each adapter:** time to a governed session, permission/
approval bridge quality, tool/skill fit, legal/runtime risk, team familiarity and
upgrade cost.

**Consequences.** Two container profiles, one event/session contract. The coding
employee uses OpenCode; the documents employee uses DSH. If OpenCode is forked,
fork `packages/core`, `server`, `sdk` and `protocol`; keep DSH as the document
runtime. Do not build a third loop. OpenCode is MIT: keep the copyright notice
and do not use the OpenCode marks. See `HARNESS-BOILERPLATE-OPTIONS.md`.

---

## D15 - What "done" means

The first sellable Company OS release is done when all of these are true:

1. An admin can create an employee from a template, give it a role, manager,
   skills, tools, model, budget and schedule.
2. The employee runs a 20-step task: retrieves company knowledge, calls a read
   tool, asks for approval, resumes after approval, performs one write action,
   and records a complete trace.
3. A kill/restart mid-task resumes from the last checkpoint without duplicating
   the write.
4. Approvals arrive in an inbox, route up the reporting line, show the payload
   diff and expire safely.
5. A coding employee opens a PR, responds to review, and cannot merge.
6. A voice conversation answers from company knowledge with citations and can
   take one governed action.
7. A skill with a WASM tool installs from a signed package and runs sandboxed.
8. The company model shows the org chart and the top accounts from the
   directory/CRM connectors.
9. Billing supports coins, seats, employee slots and a custom contract.
10. Every critical action above is auditable, and no R2+ action executes without
    the required human approval.

---

## Open items (owner or legal)

1. Final legal review of the license matrix and the Neo4j/MinIO/Redis choices.
2. Trademark/brand review of "Company OS" and "Employee" naming.
3. Whether BYOK is available on Team (proposed $49/workspace/month).
4. Which HRIS to certify first beyond BambooHR (Workday vs HiBob vs Personio).
5. Telephony provider for Nigeria (Twilio vs Telnyx vs a local aggregator) and
   recording consent wording.
6. Whether Breno's DSH profile/plugins are Apache-2.0 from day one or after the
   first design partners.

---

*This record is a product decision, not an implementation. Code changes begin
with the scope document's C0 milestone.*
