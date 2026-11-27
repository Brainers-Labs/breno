# DeepSeek Harness as Breno's Execution Harness - Evaluation

**Date:** 2026-11-15
**Status:** Evaluation and recommendation. Does not amend D10 yet.
**Question:** should Breno use DeepSeek Harness (DSH) as the harness for its
Company OS, especially for coding, document drafting, design, image and video?

---

## 0. Recommendation

**Yes - use DSH as the execution kernel, not as the product.**

DSH is a mature, plugin-based agent runtime with a real loop, subagents,
workflows, skills, MCP, office/document tooling, headless and SDK modes, and
permissive licensing (MIT/BSD for the packages we need). Building an equivalent
loop in Go would take months and would still lack DSH's tooling.

But DSH is a **single-user, coding-first desktop/CLI harness**. It has no
multi-tenancy, company model, approval hierarchy, budgets, audit, connector
actions, billing or voice. Those stay in Breno.

The right shape is:

```
Breno control plane (Go/Postgres)          DSH execution kernel (Node, per session)
  employees, company model, policy           agent loop, tools, subagents
  approvals, budgets, audit, billing   <->   workflows, skills, MCP, office
  memory, connectors, actions                 sandboxed workspace
                    \______________________/
                     MCP + JSON-RPC + events
```

Use DSH **as a process** behind a stable SDK boundary, not as a library whose
internals we fork. Pin the version. Wrap it in an adapter so it can be replaced.

Creative work is the weak spot: DSH has excellent **document** tooling, but no
native **image generation, video generation or design editor**. Those must be
built as MCP/tool services that DSH orchestrates - and that is a Breno
opportunity, not a blocker.

---

## 1. What DSH actually is

DSH is an Electron desktop app plus a CLI and a plugin runtime. The installed
build is `0.2.2-rc.1`; the packages are published under `@deepseek-ai/dsh-*`.

### 1.1 Architecture

- **Cordis plugin runtime.** A profile is an ordered stack of plugin bundles and
  patch overlays (`dsh --profile web --dump-config`). Everything is a plugin:
  agent loop, tools, sandbox, session, UI, model adapters, skills, MCP.
- **Profiles.** `web`, `tui`, `headless`, `sdk`, `sdk-minimal`, plus custom
  profiles under `$DSH_HOME/profiles`. A profile selects the composition.
- **Apps.** Desktop UI, web UI, terminal UI, `dsh headless` one-shot runner, and
  `dsh --profile sdk` JSON-RPC over stdio.
- **Agent loop.** `dsh-agent-loop`, plan mode, goal rounds, todo, compaction,
  token metering, retries and session persistence (JSONL + SQLite query).
- **Tools.** File read/write/edit, string-replace editor, bash/pwsh/terminal,
  filesystem search, web search/fetch, `present`, `ask_user`, todo, jobs,
  schedule, subagent, workflow, skill, MCP, workspace dependencies, image read.
- **Subagents.** `spawn` (fresh) and `fork` (inherits parent turns), foreground
  or background, continuable children, delegation depth cap, tool filters.
- **Workflows.** JavaScript workflows in a sandboxed Node PTC runtime with
  `agent()`, `parallel()`, `pipeline()`, `phase()`, `log()` hooks; subagents do
  the work; cancellation stops the process and children.
- **Skills.** `SKILL.md` packages with a skill registry, filesystem discovery,
  project/user precedence, and bundled office skills (DOCX/PPTX/XLSX) plus
  structural checks.
- **MCP.** MCP client and resources; external tools can be attached.
- **Sandbox.** Bash/Pwsh/fs sandboxes, workspace-write vs danger-full-access,
  Windows ACL helpers, process/file confinement. The docs are explicit that
  workflow/PTC is **not a security boundary** and network is not restricted by
  the file policy.
- **Models.** Provider-neutral `dsh-llm` seam; `deepseek-official` default
  (`deepseek-flash`); `dsh-llm-pi-ai` adapter over `@earendil-works/pi-ai`,
  which supports OpenAI, Azure OpenAI, Anthropic, Google/Vertex, Mistral, Groq,
  Cerebras, OpenRouter, Bedrock, Ollama/vLLM and more.
- **Approvals.** Client UI approval and user approval; CLI permission modes and
  `--approval-policy ask|never`; no enterprise approval chain.

### 1.2 What this means

DSH already has the things Breno's audit said were missing: a real tool loop,
checkpoints/session persistence, subagents, workflows, skills, MCP, document
tools and a provider-neutral model layer.

It does **not** have the things a Company OS control plane needs: tenancy,
company model, employee lifecycle, approval routing, budgets, audit, connector
actions, billing, voice or marketplace governance.

---

## 2. Licensing

The packages Breno would embed are permissively licensed:

| Package | License | Use |
|---|---|---|
| `@deepseek-ai/dsh` | **MIT** | CLI/profile runtime |
| `@deepseek-ai/dsh-headless` | **BSD-3-Clause** | one-shot runner |
| `@deepseek-ai/dsh-sdk-app`, `dsh-sdk-minimal` | **MIT** | JSON-RPC stdio server |
| `@deepseek-ai/dsh-llm`, `dsh-tool-subagent` | **BSD-3-Clause** | model seam, delegation |
| `@deepseek-ai/dsh-workflow-ptc` | **MIT** | JS workflows |
| `@deepseek-ai/dsh-skill-office` | **MIT** | Word/PPT/Excel skills |
| `@earendil-works/pi-ai` | **MIT** | multi-provider LLM adapters |
| `@deepseek-ai/libreoffice-kit` | **MPL-2.0** (bundled LibreOffice has its own MPL/LGPL notices) | document rendering |

Conditions:

- Keep the copyright/license notices in the distribution; MIT/BSD require it.
- Do not use DeepSeek's name or marks to endorse Breno. The desktop application
  is DeepSeek-branded; if Breno ships its own desktop, use our own UI and do not
  redistribute the DeepSeek app as if it were ours.
- `libreoffice-kit` is MPL-2.0 and bundles LibreOffice; include notices and make
  the covered source available as the MPL/LGPL require. This is a compliance
  task, not a blocker.
- The linked GitHub repository was **not publicly reachable** when checked
  (`github.com/deepseek-ai/deepseek-harness` returned 404), even though the npm
  packages carry MIT/BSD licenses. Treat upstream source/support as uncertain;
  pin exact versions and keep the integration at the SDK/process boundary.

**Conclusion:** commercial use is allowed under MIT/BSD/MPL with notices. The
desktop app's brand and the LibreOffice bundle are the two things to handle
carefully.

---

## 3. Fit against the Breno harness requirements

| Requirement | DSH | Verdict |
|---|---|---|
| Persisted session + event log | JSONL sessions, SQLite query, projections | **Good**, but local; mirror to Postgres for Breno |
| Plan-act-observe loop | Core agent loop, plan mode, todo, goals | **Strong** |
| Tool registry with schemas | Native tools + MCP + plugin tools | **Strong** |
| Checkpoints / resume | Session persistence, resume by id, goal rounds | **Good** |
| Cancel | Tool/subagent/workflow cancellation | **Good** |
| Budgets (steps/tokens/coins/time) | Token meter, job limits; no coin/company budget | **Partial**; enforce in Breno |
| Approvals as suspending tool results | User approval + UI; `ask|never` CLI | **Partial**; bridge to Breno inbox |
| Subagents | spawn/fork, background, continuable, depth cap | **Strong** |
| Agent-to-agent messages | Continuable subagents + `send_message` | **Good** |
| Workflows | JS PTC with `agent/parallel/pipeline` | **Strong**, but not a security boundary |
| Skills | SKILL.md, registry, filesystem, office | **Strong** |
| MCP | Client + resources | **Strong** |
| Sandbox | Bash/Pwsh/fs policies, Windows ACL | **Partial**; container for untrusted code |
| Per-employee model | Provider/model selection, pi-ai | **Strong** |
| Multi-tenant server | None | **Absent**; Breno wraps |
| Company model / memory | None beyond session | **Absent**; Breno MCP |
| Approval hierarchy | Role-less user approval | **Absent**; Breno |
| Audit of every tool/action | Session events, no enterprise audit | **Partial**; mirror |
| Voice/calling | Experimental STT input only | **Absent** |
| Image/video/design generation | None native | **Absent**; MCP/tools |
| Office documents | DOCX/PPTX/XLSX/PDF/render/check | **Strong** |
| Cross-OS desktop | Windows/macOS/Linux desktop + CLI | **Strong** |
| Open source | MIT/BSD packages | **Good** (source repo unclear) |

---

## 4. Coding: the strongest fit

DSH is built for this. It has file editing, terminal, persistent shell, plan
mode, subagents, workflows, MCP, web, and a permission system. A coding
employee can:

1. Run in a container with the repo mounted and a short-lived, repo-scoped GitHub
   token.
2. Plan, edit, run tests, use `git`, open a branch.
3. Open a pull request via `gh` or a GitHub MCP tool.
4. Wait for human review; never merge or deploy.
5. Respond to review comments in a continued session.

What Breno must add:

- **Container isolation** (the DSH sandbox is policy-based, not a VM; run the
  whole process in a container with no host credentials).
- **PR contract**: branch naming, commit signing, PR body, CODEOWNERS, CI gate.
- **Approval bridge**: DSH approval prompts go to Breno's Inbox, not only the
  local UI; `--approval-policy ask` must not deadlock headless.
- **Repo allowlist and token scope**: one repo, one branch, no production.
- **Cost/step caps** per task.
- **Trace mirror** to Postgres for audit and review.

DSH gives coding ~80% of what Breno needs today. Do not build a second coding
loop.

---

## 5. Document drafting: strong

DSH ships `dsh-skill-office` with Word, PowerPoint and Excel workflows,
structural checks, a bundled LibreOffice renderer, `present`, and a document
preview sidebar. It can also use Python libraries and templates through the
terminal.

Breno adds:

- brand and template skills (tone, layout, logo, legal footer);
- a document pipeline: brief -> outline -> draft -> review -> approve -> publish;
- artifact storage and versioning in Breno (DSH files are ephemeral);
- tracked changes / comments are not native; use a DOCX review step or a
  redline service;
- approval for external publication.

This is the best-supported creative mode. A "Proposal Writer", "Meeting Pack",
"Board Deck" or "Policy Draft" employee is realistic in C1.

---

## 6. Design: possible, not native

DSH can write HTML/CSS/SVG, read images, render documents, preview files, and
run any CLI tool through the shell. It has a browser sidebar for viewing, but no
native design editor, no Figma integration, and no Playwright tool by default.

What is realistic:

- landing pages, pitch pages, one-pagers, social cards and dashboards as
  HTML/CSS/SVG;
- decks and documents through the office skills;
- image inspection and iteration with a vision model;
- screenshot/PNG export via a renderer tool (Playwright/Chromium in the
  container, or an HTML-to-image service).

What needs a Breno MCP service:

- Figma read/write (tokens, frames, components, export);
- brand asset library and design tokens;
- screenshot/render service with deterministic output;
- design critique/eval (visual diff, accessibility, brand rules).

DSH can be the **design operator**; it should not be sold as a design tool by
itself.

---

## 7. Image generation: absent, orchestrate through MCP

There is no native image-generation package in DSH. The only image-related
package is compression offload for model context.

Build a `breno-image` MCP server/tool with providers:

- OpenAI Images (GPT Image), Google Imagen/Gemini image, Flux via Replicate or
  Fal, ComfyUI for self-host;
- prompt templates for brand, aspect ratios, style references;
- asset storage (S3/R2), rights/moderation metadata, cost and approval;
- a "generate -> inspect -> revise" skill using DSH's image reading and vision
  models;
- a contact-sheet/preview step.

DSH calls the tool, inspects the returned image, iterates, and presents the
final asset. The generation service is Breno's, not DSH's.

---

## 8. Video generation: absent, orchestrate through MCP

No native video generation. Build a `breno-video` MCP service:

- providers: Google Veo, Runway, Luma, Pika, Replicate, or self-hosted models;
- async submit/status/download tools; DSH jobs/schedule poll them;
- ffmpeg post-production (trim, caption, aspect, audio) in the container;
- storyboard skill: script -> shots -> prompts -> clips -> edit decision list;
- preview via `present` and a video player; final asset in S3;
- cost/time budgets and approval before expensive renders.

DSH is good at the **orchestration and file work**; it is not a video editor.
A timeline UI is a separate Breno surface, later.

---

## 9. Voice: not DSH

DSH has experimental voice **input** (SenseVoice STT) but no TTS, no real-time
audio, no telephony. Do not stretch it.

Use the previously chosen stack: LiveKit + Pipecat/LiveKit Agents for media,
Deepgram/faster-whisper for STT, ElevenLabs/Kokoro/Piper for TTS, Twilio/Telnyx
for numbers. The voice service calls Breno's tools/approvals; it can use DSH as
the reasoning session behind a call, but DSH is not the phone system.

---

## 10. The missing control plane

DSH does not solve these, and they are the product:

| Capability | Where it lives |
|---|---|
| Multi-tenant auth, RLS, workspaces | Breno |
| Company model, org chart, goals, KPIs | Breno |
| Employee definitions, lifecycle, budgets | Breno |
| Approval chains, step-up, two-person rules | Breno |
| Audit, retention, legal hold | Breno |
| Connector actions (email, CRM, HR, finance) | Breno |
| Memory and provenance | Breno |
| Billing, seats, coins, agent slots | Breno |
| Voice/telephony | Breno voice service |
| Creative generation services | Breno MCP |
| Desktop UI / Inbox / Employee builder | Breno web/desktop |

DSH is the **engine**, not the company.

---

## 11. Recommended integration architecture

### 11.1 Process model

```
Breno API (Go)
  -> creates agent_sessions row (employee, version, policy, budget)
  -> starts a DSH SDK process in a container (or a pool)
       profile: breno-employee (custom DSH profile)
       cwd: /workspace/<session>
       env: model route + short-lived keys; no host secrets
       mounts: workspace, skills, brand assets
       MCP: breno-memory, breno-company, breno-actions, breno-approvals
  -> JSON-RPC initialize(provider, model, cwd)
  -> streams events to Postgres (agent_events)
  -> approval tool call -> Breno Inbox -> decision -> JSON-RPC resume
  -> on completion: collect presented files into S3/artifacts, cost, trace
  -> kill container
```

Use `dsh --profile sdk` (JSON-RPC stdio) as the stable seam. Do not import
internal DSH packages into the Go server; do not fork the agent loop.

### 11.2 What Breno exposes to DSH

A single **Breno MCP server** (or a small set):

- `breno_company` - org chart, people, departments, goals, policies;
- `breno_memory` - search/recall/write memory, decisions, commitments;
- `breno_actions` - typed connector actions with dry-run, policy, approval;
- `breno_approvals` - request/check approval (or return "needs approval");
- `breno_artifacts` - store/present deliverables;
- `breno_tasks` - create/assign/delegate work, update status.

This keeps company data, permissions and side effects in Breno while DSH gets
tools it can call.

### 11.3 What DSH owns

- the loop, planning, tool execution, subagents, workflows, compaction;
- shell/editor/file tools inside the sandbox;
- skills (SKILL.md), office docs, MCP client;
- provider/model execution via pi-ai;
- session transcript and local artifacts (mirrored to Breno).

### 11.4 Approval bridge

DSH's `ask` policy blocks on a local UI prompt. In server mode:

- Run with `--approval-policy ask` and a custom approval plugin that calls
  Breno's approval API and waits for the decision (or use a DSH user-approval
  plugin implementation).
- If that is not feasible in the pinned version, run with `never` only inside a
  container that is already scoped to a pre-approved action envelope (e.g., a
  branch/PR-only coding task), and enforce the approval outside DSH.
- Never run `danger-full-access` for an employee. Use workspace-write plus a
  container.

### 11.5 Session and audit

- Mirror every `agent/event` to `agent_events` in Postgres; keep DSH JSONL as a
  local cache, not the source of truth.
- Map tool calls to `tool_call_id`, risk, approval id, cost and artifact ids.
- Store the exact DSH version, profile hash, model/provider and skill versions
  on the session for reproducibility.

### 11.6 Skills

DSH's `SKILL.md` format is compatible with Breno's skill library. Ship Breno
skills as files into the DSH workspace (or a read-only mount), with precedence:
company skills > department skills > personal skills > library. Approval and
versioning stay in Breno; DSH loads the approved text.

### 11.7 Models

Use `dsh-llm-pi-ai` with a Breno model gateway config:

- per-employee provider/model (Gemini, OpenAI, Anthropic, Qwen, GLM, OpenRouter,
  Bedrock, Ollama/vLLM);
- per-org BYOK keys injected per process (never in the image);
- fallback chain and cost caps enforced by the gateway/Breno, not only DSH;
- DeepSeek Flash as the default cost-efficient route for coding/ops.

---

## 12. Build vs buy

| Option | Time to useful | Coding | Docs | Design | Image/Video | Voice | Control | License |
|---|---|---|---|---|---|---|---|---|
| **DSH as kernel** | weeks | strong | strong | medium (via tools) | via MCP | no | Breno wraps | MIT/BSD |
| Build Go kernel | 6-9 months | medium | medium | weak | no | no | full | ours |
| OpenHands | months | strong | weak | weak | no | no | Python sidecar | MIT |
| LangGraph/CrewAI | months | weak alone | weak | weak | no | no | library only | MIT |

DSH is the best time-to-value and the most complete tool surface. The cost is a
Node sidecar, pre-1.0 API churn and the need to build the control plane and
creative/voice services around it.

---

## 13. Risks and mitigations

| Risk | Mitigation |
|---|---|
| Pre-1.0 API/ABI churn (`0.2.2-rc.1`) | Pin exact versions; integrate only via JSON-RPC SDK; contract tests; vendor packages |
| Upstream source repo 404 | Treat as a binary dependency; keep adapter thin; be ready to fork packages under MIT/BSD |
| Single-user assumptions | One DSH process per employee session in a container; Breno owns tenancy |
| No enterprise approvals | Approval plugin/bridge to Breno Inbox; `ask` policy; no `danger-full-access` |
| Sandbox is policy, not a boundary | Container per session, no host secrets, network allowlist, read-only mounts |
| Local JSONL sessions | Mirror events to Postgres; DSH is a cache |
| Plugin supply chain | Private allowlist, signed Breno plugins, no arbitrary npm install |
| Brand/trademark | Do not redistribute DeepSeek desktop app or marks; own UI |
| LibreOffice MPL/LGPL | Notices, source offer, legal review |
| Creative cost/latency | Budgets, approval, async jobs, provider fallback |
| Voice gap | Separate LiveKit/Pipecat service; do not stretch DSH |

---

## 14. Revised C0 if DSH is adopted

1. **Pin DSH** (`0.2.2-rc.1`) in a container image; custom `breno-employee`
   profile with SDK, tools, MCP, skills, office, pi-ai.
2. **Breno Harness Adapter** (Go): start/stop session processes, JSON-RPC,
   event mirror, approval bridge, artifact capture, budget enforcement.
3. **Breno MCP server**: company, memory, actions, approvals, artifacts.
4. **Employee builder v1** writes a profile/config and launches a session.
5. **Approvals Inbox**: receives DSH/user approval requests, routes to manager,
   resumes the session.
6. **Coding employee**: container + repo + scoped token + PR flow; human review.
7. **Documents employee**: office skill + brand templates + artifacts.
8. **Creative MCP v0**: image generation (one provider), HTML/SVG render,
   asset storage.
9. **Trace/audit**: every session and tool call in Postgres; cost per session.

This is faster than building the loop and keeps Breno's differentiation in the
control plane.

---

## 15. Decision requested

**Adopt DSH as the execution kernel** under these conditions:

- Breno remains the system of record and control plane.
- One DSH process per employee session, in a container; SDK/JSON-RPC seam.
- Pin the version; never `danger-full-access` for employees.
- Approvals bridge to Breno Inbox; critical actions still two-person.
- Image/video/design/voice are Breno MCP services, not DSH features.
- MIT/BSD/MPL notices and legal review for LibreOffice.

If accepted, I will amend D10 in `DECISIONS-2026-11-15.md` and the harness
section of `COMPANY_OS_SCOPE.md`, then start the C0 adapter and MCP server.

---

*Evaluation based on the installed DSH 0.2.2-rc.1, its published npm packages,
and `dsh --profile web --dump-config`; no code was modified.*
