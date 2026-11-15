# Building Breno's Harness - Build vs Fork, and Boilerplate Options

**Date:** 2026-11-15
**Question:** what does it take to build a harness for Breno, where do we get
boilerplate, and how does OpenCode compare?
**Related:** `HARNESS-DSH-EVALUATION-2026-11-15.md`, `C0-IMPLEMENTATION-PLAN.md`,
`DSH-RUNTIME-RISKS.md`.

---

## 1. What "a harness" actually is

A harness is not one loop. It is twelve subsystems:

| # | Subsystem | What it does |
|---|---|---|
| 1 | **Session/event log** | Persists every message, tool call, observation, approval and cost |
| 2 | **Loop** | plan -> tool -> observe -> repeat, with step/token/time budgets |
| 3 | **Tool registry** | JSON Schema, risk, scopes, dry-run, idempotency, execution |
| 4 | **Permission/policy engine** | allow/ask/deny by tool, path, command, resource; never LLM-decided |
| 5 | **Approvals** | suspend a session, file a request, resume with the decision |
| 6 | **Context assembly** | company model, memory, skills, brand, policies, history, compaction |
| 7 | **Sandbox** | container/WASM/browser, network egress, secrets isolation |
| 8 | **Model gateway** | providers, BYOK, routing, fallback, cost, streaming |
| 9 | **Subagents/workflows** | delegation, parallel work, child budgets, results |
| 10 | **Durability** | queue, leases, heartbeat, checkpoint/resume, cancel, reaper |
| 11 | **Observability/evals** | traces, success/groundedness, cost per outcome, regression gates |
| 12 | **Control plane** | tenancy, auth, RBAC, company model, billing, audit, connectors |

OpenCode/DSH/OpenHands give you 1-9 to varying degrees. **10 and 12 are Breno's
job** - and they are the product.

---

## 2. Build vs fork vs sidecar

| Path | Time to C0 | Control | Maintenance | Verdict |
|---|---|---|---|---|
| Build from scratch | 6-9 months | Full | Yours | Too slow; don't |
| **Fork OpenCode core/server** | **6-10 weeks** | High | Fork upkeep | **Best if you want to own the harness** |
| Use DSH as runtime | 3-6 weeks | Medium | Vendor/runtime risk | Best if packaging/legal clears |
| Run OpenCode as a sidecar | 2-4 weeks | Low | Upstream | Best for a coding-only employee |
| OpenHands sidecar | 4-8 weeks | Medium | Python/Docker | Best for a sandboxed coding worker |
| LangGraph/Vercel AI SDK | 8-12 weeks | Full | Yours | Primitives, not a product |

The honest recommendation:

- **If Breno is going to own the harness:** fork **OpenCode** (`packages/core`,
  `server`, `sdk`, `protocol`, `plugin`), strip the coding-specific surface, and
  wire it to Breno's MCP/control plane.
- **If Breno wants speed and can accept the vendor risk:** use **DSH** as the
  runtime, as already planned.
- **Do not build a loop from zero.** The loop is not the moat; the company
  model, governance and actions are.

---

## 3. OpenCode: the strongest boilerplate

Repo: [anomalyco/opencode](https://github.com/anomalyco/opencode) (formerly
`sst/opencode`), **MIT**, ~227k stars. The old `opencode-ai/opencode` repo is
archived; do not start there.

### 3.1 Architecture

A Bun/TypeScript monorepo with:

| Package | Role |
|---|---|
| `packages/core` | Agent, session, tool, permission, MCP, skill, provider, schedule, workspace, voice, websearch, SQLite |
| `packages/server` | Headless HTTP server, OpenAPI 3.1 spec, SSE event stream |
| `packages/sdk` | Type-safe JS/TS client generated from the OpenAPI spec |
| `packages/protocol` | Shared protocol/schema |
| `packages/plugin` | Plugin system and hooks |
| `packages/ai` | Provider abstraction (AI SDK based) |
| `packages/codemode` | Code execution mode |
| `packages/desktop`, `tui`, `app` | Desktop, terminal and web clients |
| `packages/protocol`, `schema`, `util` | Shared types and helpers |

The core has the exact seams Breno needs: `agent.ts`, `session/`, `tool/`,
`permission.ts`, `mcp/`, `skill.ts`, `workspace.ts`, `provider.ts`,
`usage-limits.ts`, `event-logger.ts`, `artifact.ts`.

### 3.2 Server and SDK

`opencode serve` runs a **headless HTTP server** with:

- sessions: create, prompt, abort, fork, summarize, revert, permissions;
- messages and parts;
- SSE `/event` stream;
- MCP status and dynamic MCP add;
- agents and tools listing;
- OpenAPI spec at `/doc`;
- basic auth via `OPENCODE_SERVER_PASSWORD`.

The SDK (`@opencode-ai/sdk`) can start a server and drive it programmatically.
This is the best existing **server + SDK + event stream** boilerplate for a
harness.

### 3.3 Permissions

A real ordered policy engine:

```jsonc
{ "action": "shell", "resource": "git push *", "effect": "deny" }
```

- actions: `read`, `edit`, `glob`, `grep`, `shell`, `subagent`, `skill`,
  `webfetch`, `websearch`, MCP tools, image generation;
- effects: `allow`, `deny`, `ask`;
- last match wins; agent rules append; project/global/console policies;
- approval responses: `once`, `always`, `reject`;
- shell scanner for compound commands and `cd` targets.

This is close to Breno's R0-R9 model, but it is **tool permission**, not
business approval. Breno still needs: money/HR/contract classes, two-person
rules, reporting-line routing, step-up MFA and audit.

### 3.4 Agents, skills, MCP

- Agents are Markdown/JSONC with model, system prompt, mode
  (`primary|subagent|all`), permissions, steps, hidden.
- Subagents run in child sessions with their own permissions and report back.
- Skills are `SKILL.md`-style; project/global discovery.
- MCP servers can be configured or added dynamically; tools are namespaced.
- Plan/build/explore/general built-ins show the pattern.

### 3.5 What is coding-specific

- Workspace/project/VCS/LSP/formatter tools.
- SQLite local store, not Postgres/RLS.
- Single-user server with basic auth, not multi-tenant.
- No company model, memory, approvals hierarchy, budgets, billing, audit.
- No office/document, image/video generation (it has an image-generation
  permission action, but it is a coding agent), no telephony.
- Bun/Effect/Drizzle stack; the team must be comfortable with it.

### 3.6 Fit

| Breno need | OpenCode today | Work |
|---|---|---|
| Loop/session/tool registry | Strong | Keep |
| Server/SDK/event stream | Strong | Keep |
| Permission engine | Strong tool-level | Extend to business risk/approval |
| Agents/subagents/skills | Strong | Map to employees/skills |
| MCP | Strong | Point at Breno MCP |
| Postgres/RLS/multi-tenant | Absent | Replace SQLite/auth |
| Company model/memory | Absent | Add Breno services/MCP |
| Approvals hierarchy | Absent | Add Breno approvals bridge |
| Office/docs | Absent | Add office service or DSH |
| Image/video/voice | Absent | Add MCP/media services |
| Billing/audit | Absent | Add control plane |

---

## 4. Other boilerplates worth using

| Project | License | What to take | Caveat |
|---|---|---|---|
| [OpenHands](https://github.com/OpenHands/OpenHands) | MIT | Agent runtime, Docker sandbox, event stream, evaluation harness | Python; coding-heavy; heavy runtime |
| [Goose](https://github.com/aaif-goose/goose) | Apache-2.0 | Extensible local agent, MCP, recipes, desktop | Rust; local-first, not multi-tenant |
| [Cline](https://github.com/cline/cline) | Apache-2.0 | SDK/IDE/CLI agent, tool approval UX | Coding/IDE-centric |
| [Continue](https://github.com/continuedev/continue) | Apache-2.0 | Model/provider abstraction, IDE agent | IDE-centric |
| [Aider](https://github.com/Aider-AI/aider) | Apache-2.0 | Minimal edit/test loop | Terminal pair programmer |
| [LangGraph](https://github.com/langchain-ai/langgraph) | MIT | Durable graph/state orchestration | Library, not a harness |
| [Vercel AI SDK](https://github.com/vercel/ai) | Apache-2.0 | TS agent loop, tools, streaming | Primitives |
| [OpenAI Agents SDK](https://github.com/openai/openai-agents-python) | MIT | Handoffs, guardrails, tracing | Python-first, no server |
| [Google ADK](https://github.com/google/adk-python) | Apache-2.0 | Multi-agent, eval, deployment | Python/Java |
| [Pydantic AI](https://github.com/pydantic/pydantic-ai) | MIT | Typed agents, evals, realtime voice | Python |
| [Hatchet](https://github.com/hatchet-dev/hatchet) | MIT | Durable task/workflow queue | Separate service |
| [Temporal](https://github.com/temporalio/temporal) | MIT | Durable execution | Operational weight |
| [LiveKit Agents](https://github.com/livekit/agents) | Apache-2.0 | Real-time voice | Media service |
| [Pipecat](https://github.com/pipecat-ai/pipecat) | BSD-2 | Voice pipeline | Media service |

**Do not use:** Dify (multi-tenant restriction), n8n (Sustainable Use),
Open WebUI (branding clause), Flowise (archived/custom), AutoGen (CC-BY-4.0 per
GitHub API).

---

## 5. What it takes to build Breno's harness

### 5.1 Team

- 1 backend/Go engineer: control plane, MCP bridge, Postgres, approvals.
- 1-2 TypeScript engineers: OpenCode fork/harness, tools, sandbox, SDK.
- 1 infra/security engineer: containers, egress, secrets, image pipeline.
- 1 product/design engineer: employee builder, inbox, work surface.
- Part-time ML/eval engineer: golden tasks, model routing, cost.

### 5.2 Timeline

| Milestone | Scope | Time |
|---|---|---|
| Spike | OpenCode/DSH runs one session, calls Breno MCP, permission ask/resume | 1-2 weeks |
| C0 | Coding employee + docs employee + approvals inbox + session store | 6-8 weeks |
| C1 | Employees/org/budgets/skills/subagents + company context | 3-4 months |
| C2 | Company model + 50 actions + evals | 6-8 months |
| Full Company OS | Voice, marketplace, desktop, custom deployment | 9-12 months |

### 5.3 The parts you cannot skip

1. **Durable session store** in Postgres with events, leases, checkpoints and
   cancel. Do not trust a local SQLite/JSONL as the source of truth.
2. **Tool contract**: name, schema, risk, scopes, dry-run, idempotency,
   compensation, audit.
3. **Approval bridge**: suspend/resume must be a first-class tool result, not a
   UI afterthought.
4. **Context packet**: company model + memory + skills + policy; not a giant
   prompt.
5. **Sandbox**: container per session, no host secrets, egress allowlist.
6. **Model gateway**: per-employee provider/model, BYOK, fallback, budgets.
7. **Evals**: golden tasks per role; otherwise you cannot change the model or
   harness safely.

---

## 6. Recommended path

**Fork OpenCode for the harness core, keep DSH as a reference/optional office
runtime, and build the Breno control plane.**

Why:

- OpenCode is MIT, public source, server/SDK/protocol/plugin/permission
  architecture, and already solves the loop/session/tool/MCP problem.
- DSH has better office/document skills and goals/workflows, but its full
  runtime is not publicly installable and has private-package/legal risk.
- Breno's differentiation is not the loop; it is the company model, approvals,
  actions, memory and billing. Spend the engineering there.

### First spike (2 days)

1. Clone `anomalyco/opencode`, `bun install`, `bun run dev` / `opencode serve`.
2. Add Breno's MCP endpoint as an MCP server (read token).
3. Create a session, ask it to call `mcp__breno__search`, observe the SSE
   events and the permission `ask` path.
4. Abort, resume, and inspect the session store.
5. Decide: fork `core/server/sdk` or run as sidecar.

If the spike passes, the next commit is a **thin Breno MCP server** and a
**session/event mirror**, not a full fork.

### What to copy from OpenCode

- `packages/core/src/agent.ts`, `session/`, `tool/`, `permission.ts`, `mcp/`,
  `provider.ts`, `usage-limits.ts`, `event-logger.ts`.
- `packages/server/src` and `packages/sdk` for the API/SDK shape.
- `packages/protocol` for event/message types.
- The permission rule shape (`action`, `resource`, `effect`, last-match-wins).

### What to replace

- SQLite with Postgres/RLS.
- Project/VCS/LSP tools with Breno company/memory/action tools.
- Basic auth with Breno JWT/RBAC.
- Coding prompts with employee role prompts and company context.
- Local workspace with company workspace + artifact store.

---

## 7. Risks of the OpenCode path

| Risk | Mitigation |
|---|---|
| Fork drift | Keep a thin fork; upstream only the loop/server/protocol; own the Breno layer separately |
| Bun/Effect complexity | Hire/contract one senior TS/Effect engineer; timebox the spike |
| Coding assumptions leak | Replace tools/prompts early; don't ship "build agent" language |
| SQLite/multi-tenant | Postgres/RLS from day one; never share a process across orgs |
| License notices | MIT; keep copyright; don't use OpenCode marks |
| Upstream changes | Pin a commit; vendor the fork; contract tests |

---

## 8. Bottom line

- **A harness is 12 subsystems; you already need 10 and 12 anyway.**
- **OpenCode is the best public boilerplate** for 1-9: MIT, server/SDK,
  permissions, agents, skills, MCP, sessions.
- **DSH is the best packaged runtime** if the legal/packaging risk is acceptable.
- **Do not build from zero.** Fork OpenCode for ownership, or run DSH for speed;
  either way, Breno's work is the control plane, company model, approvals,
  actions and evals.

The first concrete step is the 2-day OpenCode spike: one session, one Breno MCP
tool, one permission ask/resume. If that works, the fork decision is easy.
