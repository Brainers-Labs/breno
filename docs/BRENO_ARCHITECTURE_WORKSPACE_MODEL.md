# Breno Architecture — The Workspace Model

**Status:** Refines and partially supersedes `BRENO_VISION_AND_PRODUCT_SPLIT.md` §6.1 and Phase 1
of `AGENT_REFACTOR_EXECUTION_PROMPT.md`
**Source:** Founder architecture discussion (one codebase, one app, Workspace as first-class concept)
**Audience:** AI coding agents doing the refactor, and the founding team

---

## 0. What changed from the previous doc, and why it matters

`BRENO_VISION_AND_PRODUCT_SPLIT.md` framed Personal vs Enterprise as two **products** sharing
one engine, and proposed a lightweight `MemoryScope` (`personal` | `org`) parameter as the
refactor's first step.

This document replaces that framing with something more precise and, importantly, **closer to
what already exists in the codebase than we realized**: Personal and Enterprise are not two
products bolted onto a shared core — they are **two `workspace_type` values of the same first-class
`Workspace` concept**, and a single user can hold membership in many workspaces at once
(personal + N organizations, e.g. a consultant across several clients).

**Important finding from re-auditing the codebase for this doc:** the Workspace model is
**already substantially implemented**, just under the name `Organization`:

| Founder's concept | Existing implementation | File/table |
|---|---|---|
| `Workspace` | `Organization` entity | `apps/api/internal/domain/entities/organization.go` |
| `workspace_type` (`personal` \| `organization`) | `Organization.AccountType` (`"personal"` \| `"organization"`) — already set at registration | `apps/api/internal/interfaces/http/auth_handler.go`, `application/platform/organizations.go` |
| `Membership` (user ↔ workspace, many-to-many) | `organization_members` table, `UNIQUE(org_id, user_id)` — a user can already belong to many orgs | `migrations/postgres/008_auth_rbac_tenancy.sql` |
| Workspace switcher / "current workspace" | `users.active_org_id` — persisted default workspace, JWT-minted per session, explicitly built to fix "arbitrary single-row join" pinning | `migrations/postgres/050_active_org.sql` |
| Role / Permission / Policy | `roles`, `permissions`, `user_roles`, `policies`, `policy_permissions` tables | `migrations/postgres/008_auth_rbac_tenancy.sql` |
| Behavior branching by workspace type | Already has at least one real precedent: the agent handler checks `AccountType(ctx, orgID) == "personal"` and changes behavior | `apps/api/internal/agent/interfaces/http/agent_handler.go:123`, `org_account_type.go` |
| Intra-workspace partitioning | `Knowledge Spaces` | `apps/api/internal/application/spaces/service.go` |

**Conclusion:** do not build a new `Workspace` entity or a new membership system from scratch.
The refactor is primarily about **completing, hardening, and consistently using** a model that
is already ~70% there — plus building the genuinely new pieces (Context Bridge, full memory
metadata, client-side workspace switcher UI, cross-cutting retrieval discipline). Building a
parallel entity would create two sources of truth for the same concept. See §7 for the precise
delta.

---

## 1. Core principle

> One platform. One codebase. One mobile app, one web app, one desktop app, one browser
> extension. Strict separation happens at the **workspace, memory, and permission** layer —
> never by forking the application.

```
                         BRENO PLATFORM
                              │
                 ┌────────────┴────────────┐
                 │                          │
       WORKSPACE: PERSONAL          WORKSPACE: ORGANIZATION (× N)
                 │                          │
        "Know me. Act for me."     "Know the organization."
                 │                          │
        Personal Memory              Organization Memory
        Personal Context             Org Context
        Personal Agents              Enterprise Agents
        Personal Tools               Business Tools
        Personal Automations         Business Workflows
                 │                          │
                 └────────────┬─────────────┘
                              │
                        SHARED CORE
                              │
       ┌──────────┬───────────┼───────────┬───────────┐
       │          │           │           │           │
    Memory    Context      Agents      Tools       Events
```

A user's Personal workspace and any Organization workspaces they belong to are **siblings**,
not a fork of the application. Architecturally, the backend never needs to know "this is the
Personal app" — it knows "this request is operating inside workspace X, of type Y, with actor Z
holding permissions P." Frontend clients render different navigation/screens depending on
`workspace_type`, but it's the same app.

---

## 2. Core entity model

These are the entities the domain should be built around. Where an entity already exists,
its current name/location is noted; where it's genuinely new, it's marked `[NEW]`.

| Entity | Purpose | Status |
|---|---|---|
| `User` | A human account | `[EXISTS]` `domain/entities/user.go` |
| `Workspace` *(impl: `Organization`)* | The tenant/context boundary — personal or org | `[EXISTS, under different name]` |
| `Membership` *(impl: `organization_members`)* | User ↔ Workspace, many-to-many, with role | `[EXISTS]` |
| `Role` / `Permission` / `Policy` | RBAC primitives | `[EXISTS]` |
| `Source` | An external system a workspace has connected (Gmail, Slack, GitHub...) | `[EXISTS]` — this is what the `connector` domain's `Provider` registrations represent |
| `Connection` | An authenticated instance of a Source for a given workspace | `[EXISTS]` — connector OAuth/webhook state |
| `Event` | A normalized unit of activity ingested from a Source | `[EXISTS]` — connector normalization pipeline output |
| `Entity` (graph) | A resolved person/project/decision/etc. node in the knowledge graph | `[EXISTS]` — entity resolution + Neo4j graph |
| `Memory` | A stored, retrievable unit of knowledge, scoped to a workspace | `[EXISTS, needs metadata hardening — see §3]` |
| `Context` | The assembled, permission-filtered slice of memory handed to an agent/model for a given request | `[EXISTS conceptually — retrieval/RAG layer]`, needs explicit workspace/permission parameters threaded through (§4) |
| `Conversation` | A chat/voice thread | `[EXISTS]` |
| `Task` | An actionable item | `[EXISTS]` — connects to workflow/agent layer |
| `Commitment` | A detected promise ("I'll send the proposal tomorrow") | `[NEW]` — see the Personal MVP roadmap in `BRENO_VISION_AND_PRODUCT_SPLIT.md` §3.2 |
| `Tool` | A capability an agent can invoke (read a Source, take an Action) | `[EXISTS]` — connector `Provider` interface + agent tool registrations |
| `Agent` | A named reasoning/execution unit | `[EXISTS]` — 12 agents already registered |
| `Workflow` | A multi-step, possibly human-gated process | `[EXISTS]` — workflow engine with suspend/resume |
| `Action` | A specific write-back operation a Tool performs | `[NEW — see BRENO_VISION_AND_PRODUCT_SPLIT.md §6.5]` — current connectors are read-only |
| `Approval` | A human gate on an Action | `[EXISTS]` — workflow engine's human-approval mechanism |
| `Execution` | The record of an Action having run | `[EXISTS, generalize]` — extend audit/event logging to cover Actions specifically |
| `AuditEvent` | Append-only log of what happened, by whom, in which workspace | `[EXISTS]` — `audit_logs` table; append-only enforced by migration 101 (triggers + revokes). A DB owner can still drop the trigger; a hash chain would make that detectable `[NOT BUILT]` |

**Closed intelligence loop**, restated in these entities:

```
User → Membership → Workspace → Source → Event → Memory → Context
  → Agent → Tool → Action → Execution → Memory
```

Every arrow in this chain must carry `workspace_id` explicitly (see §4). This is the
single most important invariant in the whole system.

---

## 3. Memory: structure and isolation

A `Memory` record is not just content — it is content plus a mandatory metadata envelope:

```
Memory
 ├── scope            (personal | organization)   -- derived from owning Workspace's type
 ├── workspace_id      -- the hard boundary
 ├── owner            -- user or org
 ├── permissions       -- who/what can read this
 ├── source           -- which Connection/Source it came from
 ├── sensitivity       -- label, see BRENO_VISION_AND_PRODUCT_SPLIT.md §6.3
 └── provenance        -- evidence chain (message/doc/meeting it was derived from)
```

`[EXISTS, partial]` The current memory module (`apps/api/internal/intelligence/memory`) and
graph layer already carry provenance and confidence. **Audit action:** verify every write path
into memory sets `workspace_id` and `sensitivity` explicitly, not just `owner`/`org_id`
implicitly via RLS. RLS is a good last line of defense; it is not a substitute for the
application layer being explicit about scope on every call.

### The hard rule

> Personal Breno must never accidentally retrieve organization information, and Enterprise
> Breno must never retrieve a person's private memories merely because the same person has
> access to both.

This is a correctness property, not a UX nicety, and it must be enforced structurally, not by
convention.

---

## 4. Retrieval discipline: no ungated queries

Every retrieval call, everywhere in the codebase, must carry an explicit signature — never a
bare "search everything the actor can technically reach":

```
retrieve(
    query,
    workspace_id,
    actor,
    permissions,
    scope,
)
```

`[AUDIT REQUIRED]` Grep every call site into the search/retrieval and memory-read layers
(`apps/api/internal/domain/search`, memory reads, agent tool implementations) and confirm none
of them resolve to an "all memories the user's session can see" query. Agent tool
implementations are the highest-risk spot for this: a tool built for the Enterprise agent that
gets reused by the Personal agent runtime (per §6, the same agent runtime serves both) must not
silently gain access to organization memory just because the same underlying function is
called.

---

## 5. Context Bridge — deliberate, consented cross-workspace access `[NEW]`

There is a legitimate, desirable case where Personal and an Organization workspace should
interact: a user has a personal calendar entry ("meeting with the Acme investor tomorrow") and
Acme is also a company the user's organization workspace has context on. The correct behavior
is **not** silent merging and **not** a hard wall — it's an explicit, visible bridge:

> "I found company context about Acme that may help you prepare for this meeting. Would you
> like me to use your work context?"

Model this as a **Context Bridge** capability: a request explicitly declares it wants to pull
from a second workspace, the system checks the actor has membership + permission in both, and
if granted, that specific act of bridging (not a standing merge) is itself an `AuditEvent`.

`[GAP]` This does not exist yet. Treat it as a distinct, later-phase capability — do not let
it motivate loosening the hard rule in §3 in the meantime. Default is: no bridging. Bridging is
opt-in, per-request, and audited.

---

## 6. Agent runtime: one engine, workspace-scoped tool boundaries

There is **one** agent runtime, not `PersonalAgent` and `EnterpriseAgent` as separate systems.
What varies per invocation is the environment it's given:

```
                    BRENO AGENT RUNTIME
                         │
              ┌──────────┴──────────┐
              │                     │
        PERSONAL CONTEXT       ORGANIZATION CONTEXT
              │                     │
        Personal tools          Company tools
        Personal memory         Org memory
        User policies           Org policies
```

`[EXISTS, precedent found]` `apps/api/internal/agent/interfaces/http/agent_handler.go` already
branches behavior on `AccountType(ctx, orgID) == "personal"` via `OrgAccountTypeReader`. This is
exactly the right pattern — **generalize it** rather than introducing a new mechanism: every
agent/tool invocation should resolve `workspace_type` + tool allow-list for that workspace up
front, the same way this one call site already does, instead of each agent independently
special-casing account type.

**Tool boundary example (illustrative, not literal config):**

| | Personal workspace | Organization workspace |
|---|---|---|
| Allowed | Calendar, Gmail, WhatsApp | Slack, GitHub, Jira |
| Denied (default) | Company Slack, company GitHub | Personal WhatsApp, personal Gmail |

Unless a Context Bridge (§5) explicitly authorizes a specific cross-boundary read for a
specific request.

---

## 7. Backend domain architecture — target layout and migration path

### 7.1 Target conceptual layout

```
breno/
├── apps/                (clients — unchanged in count, see §8)
│   ├── web/
│   ├── mobile/          [NEW — not yet built]
│   ├── desktop/         [NEW — not yet built]
│   └── extension/
│
├── services/
│   ├── identity/        -- User, auth, sessions
│   ├── workspace/        -- Workspace (Organization), Membership, active-workspace
│   ├── memory/           -- Memory, scope, sensitivity, provenance
│   ├── context/          -- retrieval/RAG, Context Bridge
│   ├── ingestion/        -- Source/Connection/Event, connector normalization
│   ├── knowledge/        -- graph, entity resolution, trust/provenance
│   ├── agent/            -- agent runtime, tool boundary resolution
│   ├── workflow/         -- workflow engine, Approval, Execution
│   ├── tools/            -- Tool + Action interfaces
│   ├── integrations/     -- concrete connectors (Slack, Gmail, GitHub, ...)
│   ├── scheduler/
│   ├── notifications/
│   ├── approvals/
│   └── audit/
│
├── products/
│   ├── personal/         -- Personal-specific screens/config, thin layer
│   └── enterprise/       -- Enterprise-specific screens/config, thin layer
│
└── platform/
    ├── llm/               -- model providers + router
    ├── embeddings/
    ├── storage/
    ├── events/
    └── observability/
```

### 7.2 Mapping from the current `apps/api/internal` layout

**Do not do a big-bang rename/restructure.** Map conceptually first; move code opportunistically
as each phase of the execution plan touches a given area. Forcing a directory-rename PR with no
functional change is high-risk, low-value.

| Target | Current |
|---|---|
| `services/identity` | `apps/api/internal/{security, interfaces/http/auth_handler.go}` |
| `services/workspace` | `apps/api/internal/{application/platform/organizations.go, domain/entities/organization.go}` — this is where `Organization` → `Workspace` vocabulary should be introduced, additively (see §7.3) |
| `services/memory` | `apps/api/internal/intelligence/memory` |
| `services/context` | `apps/api/internal/domain/search`, retrieval/RAG paths — this is also where the `[NEW]` Context Bridge lives |
| `services/ingestion` | `apps/api/internal/connector/{normalization, scheduler, webhooks}` |
| `services/knowledge` | `apps/api/internal/domain/graph`, `domain/trust`, entity resolution |
| `services/agent` | `apps/api/internal/agent` |
| `services/workflow` | workflow engine (currently inside/adjacent to `agent`) |
| `services/tools` / `services/integrations` | `apps/api/internal/connector/providers/*` |
| `platform/llm` | `apps/api/internal/ai/providers/*`, `apps/api/internal/ai/llmrouter` |
| `platform/observability` | `apps/api/internal/observability` |

### 7.3 How to introduce "Workspace" vocabulary without a disruptive rename

- Keep the `organizations` / `organization_members` tables and Go package names as-is in the
  short term — a full rename touches migrations, RLS policies, and every repository; it's
  execution risk for zero functional gain right now.
- Introduce `Workspace` as a **domain-level alias/interface** in `services/workspace`: a thin
  type that wraps `Organization` and exposes `WorkspaceType()` (backed by the existing
  `AccountType` field), `Members()`, etc. New code (Context Bridge, tool-boundary resolution,
  client-facing APIs) should be written against this `Workspace` vocabulary.
- Client-facing API responses and frontend code should say "workspace," not "organization,"
  going forward — the rename happens at the interface boundary first, the storage layer later
  (if ever).
- `AccountType` values `"personal"` / `"organization"` map directly to `workspace_type`; no
  new enum needed.

---

## 8. Client architecture — one app per platform, workspace-aware

### 8.1 Web

One application (`breno.ai`), not two. Top-level navigation is a **workspace switcher**:

```
Breno
├── Personal
└── Workspaces
      ├── Company A
      ├── Company B
      └── ...
```

`[EXISTS, partial]` The web app already has an enterprise dashboard shell and separate
Personal-oriented pages (`capture`, `library`, `quiz`). **Refactor action:** introduce the
workspace switcher as the top-level navigation primitive, with Personal as one workspace among
others in the switcher (backed by `active_org_id`/its personal-type row), rather than Personal
living outside the workspace concept as a separate route tree.

### 8.2 Mobile `[NEW]`

One mobile app, not `PersonalApp` + `EnterpriseApp`. Shared: authentication, navigation
framework, voice interface, notifications, assistant/conversation UI, memory UI primitives,
settings/account management. Workspace-specific: Personal screens (My Memory, My Day,
Commitments, Personal Automations, Calendar) vs Organization screens (Company Brain,
Organization Search, Meetings, Projects, Workflows, Admin/Workspace settings).

This is `[PRE-MVP]` per the vision doc — recorded here so that **when** it is built, it is
built as one codebase with a workspace switcher from day one, not two apps merged later.

### 8.3 Desktop `[NEW, PRE-MVP]`

Prioritize eventually because several Personal capabilities depend on it (screenshot/screen
awareness, active-application context, local files, ambient assistant, hotkey/voice
activation) — "Breno's eyes and ears inside the user's digital environment." Same
one-codebase, workspace-aware principle applies. Explicit permission required for any
ambient capability (ties to the Attention & Autonomy Engine in
`BRENO_VISION_AND_PRODUCT_SPLIT.md` §3.2 Layer 2).

### 8.4 Browser extension

`[EXISTS]` Shared across workspaces, same as web/mobile: the extension understands the current
page; what it does with that page depends on the active workspace ("Remember this article" in
Personal vs "Save this research into the Acme workspace" in an Organization workspace).

---

## 9. Guardrails (do not violate these during refactor)

1. **No new parallel entity systems.** If a concept in this doc looks like it needs a new
   table/type, first check §2 and §7.2 for whether it already exists under a different name.
2. **Every retrieval call carries `workspace_id` + `actor` + `permissions` + `scope` explicitly**
   (§4). RLS is defense-in-depth, not a substitute for this.
3. **No standing cross-workspace memory merge.** Only the explicit, audited Context Bridge
   (§5), and only once it's actually built — until then, zero cross-workspace reads.
4. **One agent runtime.** Tool/permission boundaries are resolved per-invocation from
   workspace context (§6), not by maintaining separate agent codepaths.
5. **One codebase per client platform.** Do not create `apps/web-personal` /
   `apps/web-enterprise` or equivalent splits.
6. **Rename at the interface, not the database, first** (§7.3) — protect execution velocity.

---

## 10. Required updates to prior documents

This doc changes two things in the previously written refactor plan:

- `BRENO_VISION_AND_PRODUCT_SPLIT.md` §6.1 ("Introduce a `MemoryScope` / product-surface
  distinction") is **superseded** by §3–§7 of this document: the mechanism is the Workspace
  model (already mostly present as `Organization`/`account_type`), not a new standalone
  `personal`/`org` flag on memory records in isolation — the flag should be derived from
  workspace membership, not duplicated ad hoc per record (though the memory metadata envelope
  in §3 is additive and still needed).
- `AGENT_REFACTOR_EXECUTION_PROMPT.md` Phase 1 ("`MemoryScope` foundation") should be
  re-scoped to: (a) introduce the `Workspace` domain alias over `Organization` per §7.3,
  (b) audit and hardened the memory metadata envelope per §3, (c) audit retrieval call sites
  per §4, (d) build the web workspace switcher per §8.1 — rather than inventing a new scope
  primitive from scratch. Recommend the founder re-approve Phase 1's scope before the agent
  proceeds, given how much less net-new work this now represents.
- The Context Bridge (§5) should be added as a **new phase** (insert after the current Phase 3
  sensitivity-labels phase, since it depends on sensitivity/permission plumbing being solid
  first) rather than folded into an existing phase.
