# Breno AI — Product & Architecture Audit, Cyndra Benchmark, and Phased Plan

**Date:** 24 September 2026
**Scope:** `apps/api` (Go), `apps/web` (Next.js), `apps/mobile` (Expo), `migrations/postgres` (74 files), compared against `Breno_AI_Master_Documentation/` (authoritative direction) and the Cyndra screen recording of 20 Sept 2026 (benchmark).
**Method:** The recording was sampled every 5 s plus on scene changes. All 21 documentation files were read in full. Capabilities were traced through route registration → handler → service → SQL, and verified by build, unit tests and a real‑Postgres integration run. A UI element was never treated as proof that a capability exists.

Status vocabulary: **IMPLEMENTED** (works end to end) · **PARTIAL** · **MOCKED** (UI shows fabricated behaviour) · **ARCHITECTURE‑READY** (backend exists, not exposed or not wired) · **MISSING** · **NOT NEEDED**.

---

## Executive summary

1. **The backend is larger and more real than the surfaces suggest.** About 66k lines of Go implement hybrid retrieval (keyword + pgvector + Neo4j graph + memory), a memory engine with confidence, decay, reinforcement and status lifecycle, decision memory, provenance and trust scoring, conflict records, a DAG workflow engine with human‑approval steps and crash recovery, an approval‑gated action gateway, sensitivity labels, RLS on core tables, append‑only audit, an MCP *server*, 17 connector providers, meetings, commitments, briefings and usage metering. Most of the "intelligence layer" thesis already has foundations.
2. **Tenancy and authorization had critical defects. Four are now fixed (Phase 0, below).** The most serious was that RBAC permissions were loaded per *user* rather than per *user in the active org*. Every self‑serve signup holds the global Organization Owner role, so an invited Member or Viewer of someone else's org passed every admin permission check there: user management, audit, settings, provider keys, compliance erase.
3. **The product is structurally two products.** `organizations.account_type ∈ {personal, organization}` drives separate plans, separate web shells (`PersonalRail` vs `Sidebar`), a filtered agent catalog, and a hard tool allow‑list (personal workspaces can email but not post to Slack; organizations can post to Slack but not email). This directly contradicts ADR‑009 ("one product").
4. **Agents are not governed organizational actors.** They are about ten hard‑coded Go structs with `Name/Role/Execute`. There is no stored agent definition (identity, instructions, memory or knowledge scope, tools, channels, approval policy, autonomy). This is the largest product gap relative to both Cyndra and the docs.
5. **Skills, Teach Breno, scheduled agent routines, external MCP consumption, realtime voice, push notifications and billing are MISSING.** Documented infrastructure choices (Temporal, Nango, OPA, LiveKit) are not present. The system uses Postgres‑polled schedulers, hand‑built connectors, Go‑coded policy and batch transcription.
6. **The mobile app is a mocked prototype.** It has no login screen, so every API call fails, and it then shows hard‑coded people, meetings and obligations. The voice screen is a `setTimeout` script with a canned reply, and three of four tabs are placeholders. The docs call for SwiftUI; the repo has Expo/React Native. That is an unresolved decision, not a defect.
7. **Differentiation is real but hidden.** Provenance (`/trust/explain`, `/trust/provenance`), graph timeline and diff, decision memory and the context bridge are exactly Breno's moat, but they surface as admin pages ("Trust", "Knowledge Map", "Portability") rather than as *"Why does Breno know this?"* inside answers.

---

## 1. Current capability assessment

### 1.1 Architecture at a glance

| Layer | Reality |
|---|---|
| API | Go 1.26 modular monolith, chi router, ~300 routes under `/api/v1` (`internal/bootstrap/bootstrap.go`), OpenAPI contract with drift test |
| Data | PostgreSQL 17 + pgvector (HNSW), Neo4j 5 (graph projection and GDS), Redis (permission cache, rate limit, idempotency) |
| AI | Provider router (OpenAI, Anthropic, Gemini, GLM, Qwen) with per‑org bindings and encrypted provider keys; critic service; eval harness |
| Web | Next.js 15 / React 19, ~40 dashboard pages, proxy route handlers under `app/api/*` |
| Mobile | Expo 52 / RN 0.76, 4 tabs, uncommitted WIP |
| Extension / CLI | Browser capture extension (MCP‑token auth); Go CLI |

### 1.2 Capability status (traced through code)

| Capability | Status | Evidence |
|---|---|---|
| Auth: password, Google, GitHub, OIDC, email verify, reset, refresh, sessions | IMPLEMENTED | `auth` routes; `platform_service.go` |
| MFA / 2FA | ARCHITECTURE‑READY | `users.mfa_enabled/mfa_secret/backup_codes` columns; no enrolment or verification flow |
| Workspace model (user → many workspaces, switcher) | IMPLEMENTED, but split personal/org | `internal/workspace`, `/auth/switch-org`, `users.active_org_id` |
| Teams / projects inside a workspace | PARTIAL | `knowledge_spaces` + members (documents only); no team or project scope for memory, agents or policy |
| RBAC permission checks | IMPLEMENTED (**fixed in Phase 0**) | `middleware/auth.go` — now derived from the active‑org membership role |
| RLS | PARTIAL | Enabled on `documents`, `search_history`, `evidence`, `evidence_embeddings`, `knowledge_spaces/shares`. **Not** on `memory_records`, `actions`, `connector_credentials`, `workflow_*`, `decision_memory` |
| Sensitivity labels and grants | ARCHITECTURE‑READY (**hardened in Phase 0**) | `governance/labels`; enforced on actions; no UI |
| Document ingestion (upload, bulk, URL/YouTube/audio capture, OCR/PDF) | IMPLEMENTED | `/documents/*`, `capture_service.go`, transcription providers |
| Hybrid retrieval + grounded answers with citations, streaming | IMPLEMENTED | `application/search/*` (keyword, semantic, graph, metadata retrievers; ranking; critic) |
| Memory engine (remember, recall, forget, reinforce, consolidate, decay, taxonomy) | IMPLEMENTED; tenant bugs **fixed in Phase 0** | `intelligence/memory/*`, migrations 011/039/069/073 |
| Memory: owner / private scope inside a shared workspace | MISSING | `owner_id`, `scope`, `permissions` columns exist but no query filters on them |
| Decision memory (rationale, alternatives, trade‑offs, outcome) | ARCHITECTURE‑READY | `decision_memory` table, `POST /intelligence/memory/decisions`; populated only by the reasoning engine; no capture from meetings or chat; no UI |
| Provenance, trust scores, conflicts, explain | IMPLEMENTED (admin‑surfaced) | `/trust/*`, migration 020; web "Trust" page (org only) |
| Temporal graph (valid_from/to edges, timeline, diff) | PARTIAL | migration 036; `/graph/timeline/{id}`, `/graph/diff`; not used by answer generation |
| Canonical entities / entity resolution / merge candidates | IMPLEMENTED | migration 035/037/038; `/graph/merge-candidates` |
| Agents (catalog + submit task + history) | PARTIAL | ~10 coded agents (Search, Document, Report, Quiz, Notification, Connector, Compliance, Executive, Digest); `POST /agents/tasks`; web Agents page = pick agent, type goal |
| Agent definitions (identity, instructions, scope, tools, approval policy) | MISSING | no table or API |
| Workflow engine (DAG, retries, HumanApproval step, cancel, resume, recovery, policy hook) | IMPLEMENTED (backend) | `agent/application/workflow_engine.go`, migration 013 |
| Workflow authoring | PARTIAL | `POST /agents/workflows` takes JSON; web lists templates and runs; no builder |
| Workflow step approval in UI | ARCHITECTURE‑READY | `POST /agents/workflows/steps/{id}/approve` exists; web detail page shows status but never calls it |
| Workflow context snapshot ("what did we know when it started") | MISSING | `workflow_runs.context` holds variables only |
| Event triggers | PARTIAL | `/events/triggers` + outbox (016/024); digest workflow on schedule (040) |
| User‑defined scheduled routines | MISSING | only reminders, obligations daemon, digest, connector sync schedulers |
| Action gateway (request → approve → execute, audit, sensitivity) | IMPLEMENTED (narrow) | `internal/actions`; executors for Slack, Gmail, Calendar, GitHub, Jira |
| Approvals by someone other than the requester, approval policy per agent/tool, expiry | MISSING | only the requesting user can approve their own action |
| Risk classification of actions | MISSING | "ladder level" is a keyword heuristic over payload text (`attention/scorer.go`) |
| Connectors (OAuth, sync, webhooks, health, logs, metrics) | IMPLEMENTED (17 providers) | `internal/connector/*` |
| Connector credentials encrypted at rest | IMPLEMENTED (**fixed in Phase 0**) | previously plaintext in `encrypted_payload` |
| MCP server (Breno as a tool for other AIs; token‑scoped) | IMPLEMENTED | `interfaces/mcp/*`, `/mcp/external`, `/mcp/tokens` — genuine "portable intelligence" |
| MCP client (Breno agents using external MCP servers) | MISSING | |
| Integration registry (scopes, risk, capabilities per provider) | PARTIAL | `/connectors/catalog`; no risk or data classification |
| Skills | MISSING | |
| Teach Breno | MISSING | |
| Artifacts | PARTIAL | agents generate DOCX/PDF/XLSX (`tools/docgen`); no artifact library or sharing surface |
| Meetings (transcript → summary, decisions, action items; Zoom webhook; prep) | IMPLEMENTED | `application/meetings/*` |
| Commitments / obligations, reminders, calendar, daily briefing | IMPLEMENTED | migrations 060/074, `/commitments`, `/reminders`, `/calendar`, `/assistant/briefing` |
| Notifications | PARTIAL | in‑app inbox + email; no mobile push |
| WhatsApp capture channel (incl. voice notes) | IMPLEMENTED | `/integrations/whatsapp/webhook` |
| Audit log (append‑only, export) | IMPLEMENTED | `audit_logs`, `auditMw`, `/audit`, `/compliance/audit-export` |
| Usage metering (per org, per user) | IMPLEMENTED | migrations 028/068, `/usage` |
| Billing | MISSING | plans exist (`046`, `lib/pricing/plans.ts`); no payment provider |
| Compliance (user export, erase) | IMPLEMENTED | `/compliance/*` |
| Portability (export, import, zip, cross‑org share) | IMPLEMENTED | `/knowledge/export`, `/import`, `/share` |
| Context bridge (consent‑gated cross‑workspace context) | IMPLEMENTED (backend) | `internal/contextbridge`, migration 071 |
| Realtime voice | MISSING | batch transcription only |
| Observability | PARTIAL | Prometheus metrics, Sentry hook, tracing package; no end‑to‑end trace across model and tool calls |
| Plugins (sandboxed) | IMPLEMENTED (admin) | `internal/plugin/*` |

---

## 2. Cyndra comparison (from the recording)

*The recording shows a fresh workspace with 0 credits. Nothing was executed, so everything below is Cyndra's UI surface and onboarding copy, not verified behaviour.*

| Cyndra capability | What it showed | Breno today |
|---|---|---|
| Agents ("AI employees") | Create page: identity, instructions (prompt chips), live preview; default **Supervised** approval, **Private** visibility, Web chat channel; later WhatsApp/Slack/Discord/Telegram | Coded catalog, no definitions |
| Integrations | ~1,008‑app catalog (Composio‑backed), Browse/Installed/MCPs, OAuth in new tab, "use your own developer app", account labels, per‑connection visibility, custom MCP by URL, "request integration" | 17 hand‑built providers; no MCP client |
| Routines | Title, prompt with `@app` `/skill`, schedule (days, times, tz, cron), delivery destination, agent; list/calendar/history; run history with failures | Missing |
| Workflows | Repeatable agent work; Approvals tab (pending/history); approve by replying yes/no in Slack/Telegram/Discord | Engine exists; no builder; no approval inbox |
| Skills | 82‑skill library (73 are Google/Meta Ads), bundles, "enable for agent", custom skills | Missing |
| Teach Cyndra | Record screen + narration (≤30 min) or upload → drafted step‑by‑step skill → review → assign to agents; recording deleted | Missing |
| Knowledge | Upload files/links/text; chunked, "each passage keeps its source" | Stronger in Breno (graph, entities, memory, provenance) |
| Artifacts | Agent‑published pages/reports/charts with share links | Partial (file generation only) |
| Brands | Brand profile from website (logo, colours, fonts, voice, pricing, competitors); chat feedback updates it | Missing; subsumed by Breno memory (preferences and policies) |
| Team | Invite; roles Owner / Super admin / Admin / Member / Viewer; custom roles; resource × role matrix | Invite and roles exist; roles were not org‑scoped (fixed); no custom roles |
| Audit | Append‑only, KPIs, filters by time/actor/severity, export | Comparable |
| Usage | Credits, active agents, messages, CSV export | Comparable (metering); no outcome metrics |
| Billing | Credits, plan, invoices, hard paywall before first agent | Missing |
| Settings | Workspace name; Security (require 2FA, idle timeout, active sessions with revoke, delete workspace); Notifications; White label | Settings exist; no 2FA enforcement or session management UI |

**What Cyndra lacks, visibly:** any model of people, decisions, projects or history; temporal questions; provenance beyond document chunks; consent‑gated cross‑context sharing; portability. Its "memory" is agent instructions plus a brand profile.

---

## 3. Intended Breno comparison (docs vs code)

| Doc principle | Code reality | Verdict |
|---|---|---|
| One product, three scales (ADR‑009) | `account_type` split with separate plans, shells, agent catalogs, tool allow‑lists | **Violated.** Largest structural correction |
| Model proposes, policy authorizes (ADR‑008) | Execution requires `approved` status set by a human; authorization is deterministic Go | Honoured. Policy is thin (self‑approval only; no risk classes) |
| Context engine compiles bounded packets | `ContextOrchestrator` budgets tokens across passages, memory and graph | Partial. No task‑specific packet, no policy/commitment/procedure sections, no packet contract |
| Provenance on every claim | Trust layer and memory provenance JSONB | Partial. Not surfaced inline in answers |
| Temporal intelligence | Temporal edges, timeline, diff | Partial. Answers don't reason temporally |
| Memory scopes personal/team/project/org/restricted, inheritance by policy | Scope column; workspace‑level isolation only | Missing below workspace level |
| Agents consume scoped context, don't own memory | Agents read org memory directly | Partial |
| Web = control plane, Mobile = human endpoint | Web is admin‑heavy (25+ nav items); mobile is mocked | Web partial; mobile missing |
| Voice (LiveKit) | None realtime | Missing |
| Temporal / Nango / OPA / SwiftUI | Postgres schedulers / native connectors / Go policy / Expo | Deviations. Decide deliberately (see §19) |

---

## 4. Feature gap matrix

| Capability | Current Breno | Cyndra | Intended Breno | Gap | Pri | Recommendation |
|---|---|---|---|---|---|---|
| Org‑scoped authorization | IMPLEMENTED (fixed) | Yes | Required | Role vocabulary inconsistent; no custom roles | **P0** | Canonical role enum + migration (Phase 1) |
| Tenant isolation of memory | IMPLEMENTED (fixed) | n/a | Required | No RLS on `memory_records`, `actions`, credentials | **P0** | Extend RLS (Phase 1) |
| One‑product workspace model | PARTIAL | Yes (workspace + members) | Solo → Team → Org, same model | account_type forks features | **P0** | Remove feature forks; "personal" becomes a workspace with one member |
| Memory scopes & ownership | MISSING | No | personal/team/project/org/restricted | owner_id unused | **P0** | Scope‑aware recall + write policy |
| Provenance in answers ("why does Breno know this") | ARCHITECTURE‑READY | No | Flagship | Not inline | **P1** | Evidence drawer on every answer and memory |
| "What changed?" | PARTIAL | No | Flagship | Diff not wired to Ask | **P1** | Temporal query intent → graph diff + memory history |
| Decision capture & lineage | ARCHITECTURE‑READY | No | Flagship | No capture path or UI | **P1** | Extract decisions from meetings/chat into `decision_memory` with evidence links |
| Agent definitions (governed actors) | MISSING | Yes | Required | Everything | **P0** | `agent_definitions` + versions (Phase 2) |
| Approval inbox, delegated approvers, expiry | PARTIAL | Yes | Required | Self‑approval only | **P1** | Unified `approvals` object across actions and workflow steps |
| Risk classification of tools/actions | MISSING | Implicit | Required | Keyword heuristic | **P1** | Static risk per (connector, action) in the integration registry |
| Skills (versioned procedures) | MISSING | Yes (marketplace) | Living procedures | Everything | **P1** | Skills as memory‑backed procedures, not a marketplace |
| Teach Breno | MISSING | Yes | Moat | Everything | **P2** | After skills; reuse capture + transcription |
| Routines (scheduled agent runs) | MISSING | Yes | Required | Everything | **P1** | Routine = trigger + agent + instructions + destination on the existing workflow engine |
| Workflow context snapshot | MISSING | No | Differentiator | Everything | **P1** | Persist the context packet ID and hash on `workflow_runs` |
| Integration breadth | PARTIAL (17) | ~1,000 | Registry + Nango/MCP + native | Breadth | **P2** | Add an MCP client first (cheap breadth), then evaluate Nango vs Composio |
| MCP client | MISSING | Yes | Required | Everything | **P1** | Tool broker lists allowed MCP tools per agent |
| Messaging channels (Slack/WhatsApp as agent surfaces) | PARTIAL (WhatsApp capture) | Yes | Future channels | Agents not reachable | **P2** | After agent definitions |
| Realtime voice | MISSING | No | Pillar | Everything | **P1** | Start with push‑to‑talk → transcribe → Ask; LiveKit later |
| Mobile human endpoint | MOCKED | No | Pillar | Nearly all | **P1** | Auth, Ask, Capture, Approvals, Briefing on real APIs |
| Push notifications | MISSING | Email only | Required for approvals | Everything | **P1** | Expo push (or APNs if SwiftUI) + device registry |
| Artifacts | PARTIAL | Yes | Next | Library/share | **P3** | Later |
| Brand profiles | MISSING | Yes | — | — | **NOT NEEDED** | Model as workspace preferences/policies in memory |
| Custom roles / permission matrix UI | MISSING | Yes | Enterprise | — | **P2** | After canonical roles |
| 2FA enforcement, session management | ARCH‑READY | Yes | Enterprise | Flows | **P2** | |
| Billing / credits | MISSING | Yes | Commodity | Everything | **P2** | Stripe, after the product loop is validated |
| White label | MISSING | Yes | — | — | **NOT NEEDED** (now) | |
| Outcome analytics | PARTIAL | Credits only | Outcomes | Metrics | **P2** | Actions completed, approvals, time‑to‑approve |
| Durable workflow engine (Temporal) | Own engine | ? | Temporal | Engine choice | **P3** | Keep own engine until it fails a real requirement |

---

## 5. Architecture gap analysis

**Multi‑tenancy / workspace model.** `organizations` doubles as workspace, with the "workspace" alias in `internal/workspace`. Good: a user already belongs to many workspaces and switches between them. Bad: `account_type` forks behaviour in about 45 files. Missing: team/project sub‑scopes for memory, agents and policy.

**Authorization.** Deterministic (good). Defects found and fixed: permissions were not org‑scoped; label grants were writable by any member. Remaining:
- `organization_members.role` has five spellings.
- `user_roles` is a global table that should hold only the platform Super Admin.
- A removed member's JWT still authenticates for the rest of its lifetime (they now get zero permissions, but data routes that don't use `RequirePermission` still accept them).
- `DeleteUser` soft‑deletes the *global* user account when an org admin removes a member.

**RLS.** Covers documents and evidence but not memory, actions, credentials, workflows or decisions. The application layer is the only boundary there, which is exactly where the memory IDORs were.

**Memory architecture.** A strong base: status lifecycle, confidence, decay, corroboration, provenance, sensitivity, category, embeddings. Missing:
- scope and ownership enforcement
- `valid_from/valid_until` and `supersedes` on memory records (they exist on graph edges only)
- links from a memory to canonical entities
- a correction flow that preserves the prior value

**Context engine.** Lives inside Search. Needs to be extracted into a service callable by Ask, agents, workflows and MCP, returning a typed context packet (docs §06.8) with evidence IDs, policies and commitments. Per‑task budgets come later.

**Agent governance.** Missing definition, identity, scope, tool allow‑list, approval policy, autonomy level and per‑agent audit policy. Agents currently act with the invoking user's full workspace access.

**Workflows.** The engine is solid. Missing: routines and triggers as first‑class objects, context snapshot, approval inbox, and approvals by role.

**Integrations.** Hand‑built providers behind a decent abstraction (registry, scheduler, webhooks, normalization). Credentials are now encrypted. Missing: per‑action risk and scopes in a registry, and an MCP client. Revocation exists (`/disconnect`); rotation does not.

**Audit & provenance.** Good. Tool calls should record an arguments hash, policy decision and approval ID in one audit event (docs §11.7).

**Voice.** Batch only.

**Observability.** Metrics exist. Trace IDs don't yet follow a request through retrieval → model → tool.

**Scalability.** A single Go binary with in‑process schedulers and leader election (`leader_integration_test.go`) is appropriate for now.

---

## 6. Web assessment (control plane)

- **IA reflects the implementation, not the mental model.** The org sidebar has about 25 items across Knowledge (Knowledge Map, Timeline, Documents, Capture, Meetings, Memory, "Portability"), Intelligence (Intelligence Layer, Agents, Actions, Workflows, AI Access, Trust) and Admin (Governance, Usage, Events, Users, Providers, Connectors, Audit, Compliance, API Keys, Plugins). Personal accounts get a different rail with a different set. Engineering nouns such as "Events", "Plugins" and "Portability" sit at top level.
- **Recommended IA** (one shell for every workspace, with admin sections revealed by role, not by account type):
  - **Ask** — conversations, with evidence inline
  - **Memory** — people, projects, decisions, commitments, timeline; "What changed"
  - **Knowledge** — sources, documents, capture, meetings
  - **Agents** — definitions, runs
  - **Automations** — workflows, routines, triggers
  - **Approvals** — one inbox for actions and workflow steps
  - **Integrations** — connectors, MCP, AI access
  - **Workspace** — members and roles, labels and governance, audit, usage, settings
- **Approvals are split** across Actions (actionable) and Workflows (status only). There should be one inbox.
- **Trust/provenance is an admin page.** It should be a drawer on every answer and every memory ("Why does Breno know this?").
- Typecheck is clean (`tsc --noEmit` exit 0).

## 7. Mobile assessment (human endpoint)

| Area | Finding |
|---|---|
| Auth | `login()` exists in `lib/api.ts`, but there is no login screen; tokens are never set |
| Home | Calls `/me`, `/assistant/briefing/today`, `/reminders/pending`. On failure *or empty data* it substitutes fabricated content ("Sarah Chen", "Founders Lab", a notice about "Ahmed", user name "Ismail") |
| Voice | `VoiceScreen.tsx` cycles states with `setTimeout` and shows "Hello! I'm listening…". No microphone, audio library or STT |
| Memory / Activity / You tabs | Placeholders |
| Approvals, capture, notifications | Missing (no `expo-notifications`, no audio or camera modules) |
| Offline / error states | Masked by the fabricated fallbacks |
| Accessibility | Not assessed deeply; placeholders dominate |
| Security | Tokens in `expo-secure-store` (good); refresh on 401 |

**Conclusion:** mobile does not yet support the human‑endpoint role. The fabricated fallbacks break the rule against making UI imply functionality that doesn't exist. These files are uncommitted WIP (`homeService.ts` and `VoiceScreen.tsx` are untracked), so **they were not modified in this pass**. The fix belongs in Phase 5.

## 8. Memory / context assessment

Can Breno answer…
- **"Why did we make this decision?"** Only if a `decision_memory` row exists, and nothing creates one from meetings or conversations. Meetings already extract decisions into meeting records; they need to be promoted with evidence links. **Partial.**
- **"What changed since last week?"** `/graph/diff` and entity timelines exist but Ask doesn't use them; memory records have no validity windows. **Partial.**
- **person → conversation → decision → project → document → action?** Canonical entities, relationships, evidence links and actions exist as separate islands. Actions and decisions aren't linked to entities. **Partial.**

| Property | Status |
|---|---|
| persistence, retrieval, confidence, importance/authority, source tracking, timestamps | ✅ |
| provenance (JSONB) | ✅ (not surfaced) |
| sensitivity | ✅ on records and documents; filtered in one recall path |
| permissions / ownership inside a workspace | ❌ |
| correction (keeps history) | ⚠️ feedback adjusts confidence; no superseding value chain |
| deletion / archival | ✅ (Forgotten/Archived states, forget endpoint) |
| versioning / temporal validity | ⚠️ graph edges only |
| workspace isolation | ✅ after Phase 0; RLS still missing |

Entity coverage: Person, Project, Decision, Risk, Tech and Repository are extracted. Meetings, commitments, tasks (action items), conversations and events have tables. Policies, processes, skills and exceptions have no model.

## 9. Agent assessment

| Doc requirement | Present? |
|---|---|
| identity, purpose, instructions | Name/Role strings in code |
| memory / knowledge scope | ❌ (full workspace) |
| tools / integrations | Coded per agent |
| skills, channels | ❌ |
| permissions, approval policy, autonomy level | ❌ (invoking user's permissions; ladder heuristic) |
| audit policy | Generic audit only |
| organizational context profile | ❌ |

To make agents governed actors (Phase 2):
- Add an `agent_definitions` + `agent_versions` table and let coded agents become *runtimes* that a definition selects.
- Each definition holds its instructions, scope set, tool allow‑list (by registry risk), approval policy (per risk level), autonomy ceiling and owner.
- Every agent tool call goes through the action gateway with `actor = agent`, `on_behalf_of = user`, and a policy decision from definition + risk + user permission.

## 10. Integration assessment

- **Can support:** OAuth (per‑provider authorize/callback), credentials (now encrypted), connector abstraction with health and metrics, webhooks with idempotency, tenant‑scoped connectors, revocation.
- **Cannot yet:** per‑scope permission mapping, credential rotation, a tool registry with risk and data classification, MCP‑client tools, per‑agent tool grants.
- **Strategic gaps, in order:**
  1. MCP client (instant breadth, standards‑aligned)
  2. Registry risk metadata
  3. Google Workspace depth (Gmail read, Drive, Calendar), which personal/solo users need
  4. Nango for long‑tail OAuth and API coverage (docs ADR‑004; ADR‑015)

## 11. Security / governance assessment

Fixed in Phase 0 (details in §15):
- org‑scoped permissions
- memory IDORs (read and write)
- label‑grant privilege escalation and cross‑tenant deletes
- plaintext connector credentials

Remaining (ranked):
1. **`DeleteUser` deletes the global account** when an org admin removes a member (`platform_service.go`, `UserService.DeleteUser`). **P0.**
2. **Removed members keep authenticating** until the access token expires, and data routes don't check membership. **P0.** Validate membership in `Authenticate`.
3. **RLS gaps** on `memory_records`, `actions`, `connector_credentials`, `workflow_*`, `decision_memory`. **P0/P1.**
4. **Role vocabulary**: canonicalize to Owner/Admin/Member/Viewer (+ platform Super Admin). **P1.**
5. **Actions: self‑approval only; no expiry; ladder level from keywords.** **P1.**
6. **Prompt‑injection surface**: agents act with full user scope over ingested third‑party content. Mitigated only by mandatory approval before execution. **P1** (agent scopes).
7. **Existing plaintext credentials** are sealed only on their next save. Add a one‑off re‑seal job. **P2.**
8. **Production must require `CREDENTIAL_ENCRYPTION_KEY`** (currently a warning). **P1.**
9. `.env` and `keys.md` sit in the repo root. Both are git‑ignored and were not read, but real secrets should live in a secret manager.

## 12. UX/UI assessment

- **Identity:** DESIGN.md (Ivory/Forest/Emerald/Mint, 70/20/10) is distinct from Cyndra's monochrome. Keep it.
- **Web:** feature‑dense and admin‑heavy. It reads as an internal console, not "intelligence that stays with you". Four top‑level concepts should carry the product: *Ask, Memory, Agents, Approvals*.
- **Trust UX:** the strongest differentiator is invisible at the point of use. Every answer needs "Sources · Decisions · Last verified · Confidence", and every memory needs "Where this came from / Correct it".
- **Approval UX:** needs evidence, the exact payload, risk, expiry, and approve/deny in one place. On mobile, it must work from a push notification.
- **Borrow from Cyndra:** one "How X works" explainer per concept, a single‑CTA empty state, a live preview while configuring an agent, safe defaults (Supervised, Private).
- **Don't borrow:** the paywall before first value, the flat list of 12 nouns, the "AI employee" framing (conflicts with Breno terminology).
- **Mobile:** voice orb and briefing look premium, but nothing behind them is real. Loading, empty, error and unauthenticated states must replace fabricated data.

## 13. Recommended product priorities

1. **Trustworthy foundation:** correct tenancy, auth, RLS and one workspace model (Phase 0 done; Phase 1).
2. **Make the moat visible:** evidence on answers, "what changed", decision capture. Uses mostly existing backend.
3. **Governed agents:** definitions, scopes, risk‑based approval, one approval inbox.
4. **Human endpoint:** real mobile loop — sign in → Ask (text + push‑to‑talk) → Capture → Approve → Briefing.
5. **Automation:** routines on the existing workflow engine; MCP client.
6. **Organizational learning:** skills as versioned procedures → Teach Breno.
7. **Commodity enterprise:** billing, custom roles, 2FA enforcement, sessions UI, outcome analytics.

Explicitly deprioritized: brand profiles, white label, a 1,000‑app catalog, a skill marketplace.

---

## 14. Multi‑phase implementation plan

Order follows the dependencies found in the code rather than the template ordering. The workflow engine already exists, but agents and approvals can't be governed until tenancy and roles are correct, and mobile approvals need the unified approval object first.

### Phase 0 — Security & truthfulness corrections ✅ (done, see §15)

### Phase 1 — Identity, tenancy & one‑product model
- **Objective:** one workspace model for solo, team and org; correct and complete authorization.
- **Current state:** personal/org fork; inconsistent roles; RLS gaps; global‑delete bug; stale membership.
- **Changes:**
  - Canonical role enum `owner|admin|member|viewer` with a data migration mapping legacy strings.
  - Remove `user_roles` usage except platform Super Admin.
  - Membership check in `Authenticate`.
  - `DeleteUser` → remove membership only.
  - RLS on `memory_records`, `actions`, `connector_credentials`, `workflow_runs/steps`, `decision_memory`.
  - Replace `account_type` feature forks with capability checks (plan‑ and role‑based). "Personal" becomes a workspace with one member.
  - Remove the tool allow‑list partition in `actions/enforcer.go` in favour of connector‑connected + role + risk.
  - Scope‑aware memory: `scope ∈ {private, workspace, team(space), restricted}`, recall filters on `owner_id`/scope/labels.
- **Affected:** `middleware/auth.go`, `application/platform/*`, `workspace/*`, `actions/enforcer.go`, `agent/interfaces/http/*`, `intelligence/memory/*`, web `sidebar.tsx`/`personal-rail.tsx`/`dashboard-layout.tsx`/`auth-context.tsx`, migrations 075–077.
- **DB:** role enum + backfill; RLS policies; memory scope backfill (`scope='workspace'` for existing).
- **API:** `/workspaces` returns capabilities; memory endpoints accept `scope`.
- **Web:** single shell; role‑gated admin; workspace capability hooks.
- **Mobile:** none (consumes `/workspaces`).
- **Risks:** changing access for existing users (mitigate with a dry‑run report of who gains or loses what); RLS performance (index on `org_id`); breaking personal flows that assume a fork.
- **Acceptance:** one layout for all workspaces. An invited Member cannot reach admin routes (integration test). A removed member gets 401. A member's private memory is invisible to others (integration test). RLS denies cross‑org reads with the app bypassed.
- **Testing:** integration suite on a throwaway DB (as done in Phase 0); e2e smoke for switcher, invite, role change.

### Phase 2 — Governed agents & unified approvals
- **Objective:** agents become governed actors; one approval system.
- **Changes:**
  - `agent_definitions`, `agent_versions` (instructions, scopes, tool grants, approval policy per risk, autonomy ceiling, owner).
  - Coded agents become runtimes.
  - An integration registry with `risk ∈ {low,medium,high,critical}` per (connector, action).
  - `approvals` table unifying action approvals and workflow HumanApproval steps: approver roles, expiry, evidence, decision audit.
  - Replace the keyword ladder with deterministic policy: definition × risk × user permission.
- **Affected:** `internal/agent/*`, `internal/actions/*`, `internal/attention/*`, workflow engine approval hook, web Agents/Actions/Workflows → Agents + Approvals.
- **DB:** 3–4 tables; `actions.agent_id`, `actions.approval_id`.
- **Risks:** migrating existing coded agents; approval UX latency.
- **Acceptance:** creating an agent with a Supervised policy means its medium+ risk actions always create an approval. A different org admin can approve if the policy allows. Expired approvals can't execute. Every execution audit event carries agent, user, policy decision and approval ID.

### Phase 3 — Context engine & visible provenance (the moat)
- **Objective:** answers explain themselves; temporal and decision questions work.
- **Changes:**
  - Extract `ContextOrchestrator` into a `context` service returning a typed packet (docs §06.8), used by Ask, agents, workflows and MCP.
  - Add `valid_from/valid_until/supersedes` to memory.
  - Intent detection for "what changed / why / who owns" → graph diff, decision memory, timeline.
  - Promote meeting decisions into `decision_memory` with evidence links.
  - Evidence drawer on web answers and memory.
  - Workflow runs persist `context_packet_id` + hash.
- **Acceptance:** eval set (in `internal/eval`) for "why did we decide X" and "what changed since <date>" with evidence‑supported answer rate tracked. Every answer shows its sources and decisions.

### Phase 4 — Automations & integrations
- **Objective:** routines and breadth without hand‑building.
- **Changes:**
  - Routine = schedule (tz, days, times, cron) + agent definition + instructions + destination, executed by the workflow engine, with run history.
  - MCP client in the tool broker (per‑agent grants).
  - Registry‑driven connector catalog.
  - Adopt Nango for connections, OAuth and API execution (docs ADR‑004; ADR‑015). Native connectors only for strategic systems.
- **Acceptance:** a routine runs on schedule, respects the agent's approval policy, and its failures appear in history and notifications.

### Phase 5 — Mobile human endpoint
- **Precondition:** decision on SwiftUI vs Expo (§19).
- **Changes:**
  - Sign‑in and workspace switcher.
  - Remove fabricated fallbacks → real loading/empty/error states.
  - Ask with streaming answers + evidence.
  - Push‑to‑talk voice note → existing transcription → Ask/Remember.
  - Quick capture (text, voice, photo → `/documents/capture`).
  - Approvals inbox with push (device token registry + `approvals` from Phase 2).
  - Briefing and commitments.
  - Realtime voice (LiveKit) only after push‑to‑talk proves value.
- **Acceptance:** a user can capture "Ahmed agreed the API deadline is Oct 12" by voice and retrieve it later by asking. An agent's high‑risk action produces a push; approving on the phone executes it and writes audit.

### Phase 6 — Organizational learning (Skills → Teach Breno)
- **Changes:**
  - `skills` + `skill_versions` (purpose, trigger, required context, tools, procedure steps, decision rules, exceptions, approval points, expected output, evidence requirements, owner, last validated, success metrics).
  - Skills attach to agent definitions.
  - Teach Breno: upload/record → transcription + frame sampling → draft skill (LLM, marked CANDIDATE) → human review diff → approve → versioned skill.
- **Acceptance:** a drafted skill can't be used by any agent until approved. Each skill version is auditable and revertible.

### Phase 7 — Enterprise shell & hardening
- Custom roles + permission‑matrix UI, 2FA enforcement, sessions UI, coin billing (ADR‑014: Stripe one‑time purchases, non‑expiring coin ledger, metered consumption), outcome analytics, OpenTelemetry end‑to‑end traces, credential re‑seal job and rotation, load tests (`tools/loadladder`), threat model refresh.

---

## 15. Changes actually implemented (Phase 0)

All changes are in `apps/api` and `docs/`. No web or mobile files were touched: mobile is uncommitted WIP, and web required no change.

| # | Defect (severity) | Fix | Files | Tests |
|---|---|---|---|---|
| 1 | **Critical — cross‑org privilege escalation.** Permissions loaded from global `user_roles`; every signup holds Organization Owner, so an invited Member/Viewer had admin permissions in the org they joined | Permissions now derive from the caller's `organization_members.role` **in the active org**, read per request (not the JWT's stale claim). Only the platform Super Admin role is still taken from `user_roles`. No membership → no permissions. Cache key includes org | `middleware/auth.go` | `role_mapping_test.go`; `auth_permissions_integration_test.go` (real Postgres: owner in own workspace keeps admin, Standard User in joined org gets none, non‑member gets nothing) |
| 2 | **High — memory IDOR (read).** `GET /intelligence/memory/explain/{id}` and `/history/{id}` returned any org's memory by UUID | `GetRecordByID` now requires `orgID` (`WHERE org_id AND id`); decay history joins the owning record's org. Enforced by type signature, so unscoped callers can't compile | `memory/domain/repository.go`, `infrastructure/postgres_repository.go`, `application/engine.go`, `reinforcement.go`, `interfaces/http/memory_handler.go` | `memory_handler_test.go` (404 cross‑org, 200 same‑org) |
| 3 | **High — memory IDOR (write).** `POST /feedback` and `/reinforce` could change another org's memory confidence and status | `ProcessFeedback`, `AdjustConfidence`, `Reinforce` scoped to caller org; learning loop passes org | same + `application/search/learning_service.go` | `TestProcessFeedbackIsTenantScoped`, `TestReinforceIsTenantScoped`, `TestFeedback_IsTenantScoped` |
| 4 | **High — label privilege escalation.** Any member could `POST /labels/grants` to grant themselves confidential/restricted access; label and grant deletes were by ID across tenants | Label writes require `governance:manage`; reads stay open to members; deletes scoped to workspace | `governance/labels/{handler,service,repository}.go`, `bootstrap.go` | `authz_test.go` |
| 5 | **High — plaintext connector credentials.** OAuth tokens and API keys stored as plaintext in `encrypted_payload` | AES‑256‑GCM sealing at the repository boundary with a versioned `enc:v1:` prefix; legacy plaintext rows still readable and sealed on next save; opening a sealed row without the key fails closed; startup warning now names connector credentials | `connector/infrastructure/credential_crypto.go`, `postgres_repository.go`, `bootstrap.go` | `credential_crypto_test.go` (round trip, no plaintext in ciphertext, legacy pass‑through, missing key, wrong key) |
| 6 | Medium — API contract drift (the only failing test at baseline): 9 route groups undocumented | Documented `/workspaces`, `/attention`, `/labels`, `/context-bridge`, `/actions`, `/commitments`, `/reminders`, `/calendar`, `/assistant/briefing` with status codes checked against the handlers | `docs/openapi.yaml`, embedded copy | `apidocs` tests |
| 7 | Tech debt — LLM stream‑of‑consciousness comments in a handler | Removed | `memory_handler.go` | — |

**Behaviour changes to be aware of:**
- Role changes made in *Admin → Users* now actually affect permissions. They used to be cosmetic, because permissions ignored `organization_members.role`.
- Invited non‑admin members lose admin routes in orgs they joined. This is intended.
- Set `CREDENTIAL_ENCRYPTION_KEY` in every environment. Keep it stable, because rotating it makes sealed credentials unreadable (reconnect required).

## 16. Remaining gaps

Everything in §4 not marked done. As of 2026‑09‑25 (see §20), global `DeleteUser`, the membership check in `Authenticate`, RLS on memory/actions/credentials, canonical roles, the personal/org fork and the fabricated mobile data are **resolved**. Still open, in priority order:
- agent definitions (governed, versioned agents)
- a unified approval inbox with delegated approvers, expiry and a risk registry
- push notifications (device registry, APNs/FCM) for approvals
- context engine provenance (Phase 3), routines and MCP client (Phase 4), skills/Teach (Phase 6)

## 17. Technical debt discovered

- `organization_members.role` has five spellings. `user_roles` is global. The `roles` table has no Admin/Member/Viewer distinction (the UI offers "Read‑Only Viewer", which maps to Standard User).
- About 45 files branch on `account_type`, with duplicated layouts (`Sidebar`/`PersonalRail`, `personal-topbar`).
- Column named `encrypted_payload` held plaintext. The in‑memory struct field is still named `EncryptedPayload` but holds the opened value (renaming touches 17 providers; deferred).
- `README.md` still describes "Company Brain" with Go 1.23/Postgres 17 and "GLM API" as the AI provider. The Go module is named `company-brain`.
- Many empty packages (`internal/services`, `repositories`, `handlers`, `jobs`, `app`) and a 1,700‑line `bootstrap.go`.
- 42 Go files not `gofmt`‑clean (pre‑existing, e.g. `bootstrap.go`, `actions/service.go`); Phase 0 did not reformat them to keep the diff reviewable.
- Local builds fail with cgo on this Mac (Xcode CLT linker vs macOS 27 SDK). Use `CGO_ENABLED=0` or update CLT.
- Leftover empty directories and a 28 MB video (`mobile-app-home-sample.MP4`) at repo root.
- Two OpenAPI copies (canonical + embedded) kept in sync by test. Fine, but easy to forget: `cp docs/openapi.yaml apps/api/internal/apidocs/openapi.yaml`.
- `attention/scorer.go` keyword heuristic is used as an autonomy "ladder", which is a misleading name for what it does.

## 18. Testing results

| Suite | Result |
|---|---|
| Go build (`CGO_ENABLED=0 go build ./...`) | ✅ |
| `go vet ./...` | ✅ clean |
| Go unit tests, all packages | ✅ **81/81 packages pass** (baseline: 80 pass + 1 fail, `apidocs` drift, now fixed) |
| Integration tests, real Postgres (throwaway DB `breno_phase0_it`, all 74 migrations applied, dropped afterwards) | ✅ 39 pass + new permission‑scoping test; 1 skipped (needs `TEST_REDIS_ADDR`) |
| Web `tsc --noEmit` | ✅ (unchanged) |
| Mobile `tsc --noEmit` | ✅ (unchanged) |
| Web e2e (Playwright) | Not run: needs the full stack running |

New tests added: 11 unit (memory tenant scoping ×4, label authz ×2, credential crypto ×4, role mapping ×1) + 1 real‑Postgres integration test (permission scoping).

## 19. Risks and unresolved decisions (need an owner)

1. **Mobile stack — decided 2026‑09‑24:** native SwiftUI (iOS) + Jetpack Compose (Android), ADR‑012; the Expo WIP is superseded. Original note: the docs say SwiftUI (ADR‑006); the repo has a sizeable Expo WIP. Expo gets iOS+Android faster, and push, audio and secure storage are all adequate for push‑to‑talk. SwiftUI matters for background audio, Siri/Shortcuts and CallKit‑grade realtime voice. *Recommendation:* keep Expo through Phase 5, and revisit when realtime voice is the bottleneck. Record the decision as ADR‑011.
2. **Personal/Org merge semantics — decided 2026‑09‑24:** one product with plans Solo → Team → Organization → Enterprise, ADR‑011 (price points are still a hypothesis). Original note: pricing today is per edition (`personal: free|pro`, `organization: basic|pro`). One product needs one plan ladder. Needs a product and pricing decision before Phase 1 web work.
3. **Workflow engine:** keep the in‑house engine or adopt Temporal (ADR‑005). *Recommendation:* keep it until a requirement (long timers, cross‑service sagas) fails. Record why.
4. **Connector breadth — decided 2026‑09‑25:** self‑hosted Nango (free edition: auth for 1,000+ APIs, token refresh, Connect UI, proxy) for connections; core tools through Nango's proxy; long‑tail tools through governed MCP. Hermes (MIT) was evaluated: it connects apps through per‑user MCP servers, so it's a reference for MCP UX, not a connection layer. See ADR‑015.
5. **Policy engine:** OPA vs Go policy. *Recommendation:* Go policy behind a `PolicyDecision` interface now, and OPA only when customers need policy‑as‑code.
6. **Access changes from Phase 0 fix #1:** any invited user who relied on accidental admin rights loses them. Communicate to pilot orgs if any exist.
7. **Existing plaintext credentials** remain plaintext until next save. Decide whether to run a one‑off re‑seal before production.
8. **Scope creep risk:** Cyndra's surface area is large. The validation gates in docs §12.9 should gate Phases 4–7.

---

## 20. Progress update — 2026‑09‑25 (Phase 1 and native mobile)

### Phase 1 — one product (ADR‑011), done

| Area | Change |
|---|---|
| Plans | `solo | team | organization | enterprise` everywhere (DB CHECK, feature‑flag ladder, metering caps on Solo, pricing page, register `?plan=`). Legacy values are remapped by migration 075 |
| Roles | One owner per workspace plus `admin | member | viewer` (DB CHECK and unique owner index). Ownership transfer endpoint; the owner can't be demoted or removed. Removing a user removes the **membership only**, never the global account |
| Auth | `Authenticate` rejects non‑members (`401 NOT_A_MEMBER`) and reads the membership role per request. Viewers are read‑only (`403 READ_ONLY_ROLE`) except a segment‑matched allowlist of read‑shaped POSTs (ask, recall, graph query, notifications, …) |
| Memory visibility | `private | workspace` scopes enforced **in the repository** (not the handler) for every read, list, count, delete and upsert. Upserts can't take over another person's private key (`409 KEY_IN_USE`) |
| RLS | ENABLE + FORCE on `memory_records`, `decision_memory`, `actions`, `connector_credentials` (migration 076). Background workers set the org per iteration |
| Web | One minimal shell for everyone (the personal rail/top bar). Admin sections sit behind a Workspace hub for owners/admins. Edition gating, the work‑email rule and `account_type` are removed from the UI |

### Native mobile (ADR‑012), done for the first loop

Both apps implement the same five screens against `/api/v1`: **Home** (briefing, pending approvals), **Ask** (answers with sources and push‑to‑talk voice), **Capture** (remember privately or share with the workspace), **Approvals** (approve & send / deny, showing exactly what will be sent) and **You** (workspace switching, sign out). Workspace administration stays on the web. Neither app shows placeholder data.

| | iOS (`apps/ios`) | Android (`apps/android`) |
|---|---|---|
| Stack | SwiftUI, Swift 6, iOS 17+, XcodeGen | Kotlin 2.4, Jetpack Compose (BOM 2026.09), AGP 9.4, Gradle 9.8, minSdk 29 / target 37 |
| Tokens | Keychain | AES‑GCM with a non‑exportable Android Keystore key; excluded from backup |
| Voice | AVAudioRecorder → `POST /voice/transcribe` | MediaRecorder (AAC) → `POST /voice/transcribe` |
| Network | ATS, local networking allowed for dev | HTTPS‑only except `10.0.2.2`/localhost; on Android 17 the `ACCESS_LOCAL_NETWORK` permission is requested only for private‑network servers |
| Tests | 8 contract tests plus a live UI journey | 17 JVM tests (contract, refresh‑once over MockWebServer, markdown, host classification) plus a live instrumented journey |

### New findings fixed during live testing

1. **Privacy leak (high):** Ask stored each Q&A in *workspace‑visible* working memory, so a teammate could recall another member's private answers. It now stores Q&A privately to the asker, and migration 077 repairs existing rows. Verified live with two accounts.
2. **Memory never reached answers:** the `context_orchestrator` flag was never seeded. Migration 077 enables it.
3. **Consolidation digest could mix private memories** into a shared digest. It now groups by visibility.
4. **Metering caps keyed on `free`** (a plan that no longer exists). It now keys on `solo`.
5. **Actions list IDOR** via the `workspace_id` query parameter. It now returns 403.
6. **Invented citations in answers:** memory lines carried a bracketed `[long_term memory, …]` label, so the model emitted `[Chunk ID: long_term memory]` and `[long_term memory]`. The memory format no longer uses brackets, and answers drop any citation that doesn't match a chunk in the context (`search/citations.go`).
7. **Briefing filler and off‑brand persona:** the prompt asked for a "motivating" summary from an "AI Chief of Staff". It now states facts only (at most 3 sentences), and an empty day skips the model entirely.
8. **Stale prompt copy:** the system prompt told the model some agents were "organization accounts only". Updated to the one‑product model.

### Testing (2026‑09‑25)

| Suite | Result |
|---|---|
| Go unit tests, all packages; `go vet` | ✅ 82/82 packages (the `assistant` package has its first tests); vet clean |
| Go integration (throwaway Postgres; runs as `brainers_app` with RLS enforced) | ✅ |
| Web `tsc`, `next build`, Playwright e2e | ✅ 27/27 |
| iOS unit tests / live UI journey (iPhone 17 simulator vs local API) | ✅ 8/8 / ✅ |
| Android unit tests / live instrumented journey (API 37 emulator vs local API) / R8 release build | ✅ 17/17 / ✅ / ✅ (3.2 MB) |

### Next

Phase 2 is done; see §21.

---

## 21. Phase 2 — governed agents and one approval system (2026‑09‑25)

Decision record: [ADR‑013](../adr/adr-013-governed-agents-and-approvals.md). Migration `078_governed_agents_and_approvals.sql` (applied by the real migration runner and on a fresh database with all 78 migrations).

### What changed

| Area | Change |
|---|---|
| Policy | `governance/actionpolicy`: a risk registry for every connector action and agent runtime, and one deterministic `Decide`. Viewers and non‑members are denied; people confirm their own actions; critical steps always need a second approver; agents are limited by tool grants, a risk ceiling and a per‑risk policy (critical is never auto) |
| Approvals | `approvals` package and table: one inbox for connector actions and workflow gates. Each approval carries the exact payload, evidence, approver roles, expiry and policy decision. Decisions are atomic and workspace‑scoped; a sweeper expires lapsed approvals per workspace; every step is audited with agent, requester, approver and approval ID |
| Agents | `agentdefs`: versioned definitions (owner, runtime, instructions, tool grants, Observe/Supervised/Trusted policy, approver roles, TTL). Only owners and admins can edit them. Tasks are pinned to a version. The new **Custom** runtime follows instructions over memory, documents and graph *as the launcher*, and can only propose actions; each proposal is decided by policy and its outcome recorded on the task |
| Actions | The keyword "ladder" no longer authorizes anything. Actions record risk, requester kind, agent, version, approval and reason. Execution rechecks approval, expiry, membership, registry and sensitivity. `GET /actions/{id}` is now workspace‑scoped |
| Workflows | `HumanApproval` steps open approvals (roles, risk and TTL from the node); approve and reject go through the approval system; rejection or expiry fails the step and run |
| Web | New **Approvals** page (Waiting, Decided, Your actions with drafting and Run) replaces Actions in the nav (`/actions` redirects). The Agents page gains **Your agents** (create, edit as a new version, pause, archive, run, proposal outcomes). The workflow run page gains Reject. BFF routes were added for approvals, definitions, actions list/prepare/deny and step reject |
| Mobile | iOS and Android Approvals tabs read `/approvals`: risk, requester (agent version), expiry, exact payload, note, Approve & send / Reject, "who can decide" for others. Home counts approvals the person can decide |

### New findings fixed

1. **Every connector action was fake (critical).** The action executors were shared provider instances that were never authenticated, so every "executed" Slack/Gmail/Calendar/GitHub/Jira action took the stub path and returned `{"ok":true,"stub":true}` without sending anything. Providers now return "isn't connected" instead of a fake receipt. Actions execute through a fresh adapter authenticated with *that workspace's* connector credential (opened with the credential cipher), never through a shared instance (which, had anything authenticated it, would have carried one workspace's token into another's actions). **Existing rows with `"stub": true` in `result` never happened.**
2. **Workflow step IDOR (high).** Approving a step didn't check its workspace. It is now scoped, role‑checked and expiring.
3. **Action read IDOR (medium).** `GET /actions/{id}` read any workspace's action by ID. It is now 404 outside the caller's workspace.
4. **Broken Actions page.** The web page called three BFF routes that didn't exist (`/api/actions`, `/deny`, `/prepare`) and guessed the workspace from the first membership. The routes are added and the workspace defaults to the active one.
5. **Agents couldn't see memory.** Agent tasks ran without a workspace or person context. Tasks now run as the launcher in their workspace, so RLS and memory visibility apply, and the Custom runtime recalls memory.

### Testing (2026‑09‑25)

| Suite | Result |
|---|---|
| Go unit (all packages) + `go vet` | ✅ (new: actionpolicy, approvals, agentdefs, actions governance and connections, workflow gates, Custom runtime, briefing) |
| Go integration on a fresh DB (78 migrations), as `brainers_app` with RLS enforced | ✅ incl. `TestGovernedAgentsAndApprovals`: supervised proposal waits → other workspace can't see or decide → non‑approver refused → owner approves → executes with full audit → expired approval can't run → sweeper under RLS → one open approval per subject |
| OpenAPI validity, route‑group drift, BFF→backend contract (now also checks `forward(...)` routes) | ✅ |
| Web `tsc`, `next build`, Playwright | ✅ 30/30 (new approvals spec ×3; agents spec updated) |
| iOS unit / live journey (opens a real pending agent approval) | ✅ 9/9 / ✅ |
| Android unit / live instrumented journey (same) / release build | ✅ 19/19 / ✅ / ✅ |
| Live API | An agent recalled the Oct 12 deadline from memory, proposed a #team Slack post, the Supervised policy held it, a viewer and another workspace were refused, the owner approved, and the API reported honestly that Slack isn't connected, so nothing was sent |

### Still open

- Push notifications to approvers (Phase 5: device registry, APNs/FCM).
- Named or group delegated approvers beyond roles.
- Workspace‑level policy for people's own high‑risk actions.
- Connector action coverage beyond the seven registered tools.
- Skills attached to agent definitions (Phase 6).
- Context engine provenance (Phase 3).

---

## 22. Product decisions and Phase 3 — context engine and temporal memory (2026‑09‑25)

### Product decisions recorded

- **Follow the Master Documentation.** Connectors use **self‑hosted Nango** (docs ADR‑004 → [ADR‑015](../adr/adr-015-adopt-nango.md)); long‑tail tools go through governed MCP; implementation is in Phase 4.
- **Pricing is coins:** minimum purchase $5, coins never expire, spent on metered usage. See the design in [ADR‑014](../adr/adr-014-credits-pricing.md) (1 coin = $0.01, a workspace wallet, an append‑only ledger, reserve‑then‑settle for agent runs, free reads). Four open questions are listed there. It supersedes ADR‑011's per‑seat prices; implementation is in Phase 7.

### Phase 3 delivered ([ADR‑016](../adr/adr-016-context-engine-and-temporal-memory.md), migration 079)

| Area | Change |
|---|---|
| Temporal memory | `valid_from`, `valid_until`, `observed_at`, `supersedes`, `superseded_by` and verification on memory. Remembering a changed value **supersedes** the old version (kept, with its validity window) instead of overwriting it; the same value corroborates. `GET /intelligence/memory/versions` returns a fact's history |
| Decisions | `decided_at`, status, supersedes, superseded_by and source on decisions. Meeting decisions are recorded once per meeting with the meeting as evidence. The decision API accepts `decided_at` and `supersedes` |
| Context engine | `internal/contextengine`: deterministic intent parsing (current, as‑of, changes‑since, why), then a typed, bounded context packet (facts with validity, later versions, changes, decisions, conflicts), rendered into the prompt and returned with every answer as `context`. Agents get the same packet through their memory tool |
| Clients | The web search and assistant pages show "Based on N decisions / remembered facts / changes" with when each was true, and what changed later. The iOS and Android Ask screens show the same |
| Hygiene | Echoed packet labels and quoted fact lines are stripped from answers. The answer endpoint gets a 90‑second budget (it was hitting the global 30‑second limit at about 28s per answer) |

### Findings fixed during this phase

1. **Silent overwrite of facts** (docs 06 §9): the upsert replaced a fact's value with no history. It is now versioned.
2. **Answers were one slow model away from 504:** a plain answer took about 27.6s against a 30s limit, and change questions timed out. Answer routes now get 90s; other routes keep 30s.
3. **`valid_from` was lost on create**, found by the new integration test: the upsert never set it. Records are now built with their validity before the first save.

### Testing

| Suite | Result |
|---|---|
| Go unit + integration (fresh DB, 79 migrations, `brainers_app` with RLS enforced) + vet | ✅ 86/86 packages; new: contextengine, temporal repository, remember/supersede, decisions, per‑path timeout, packet‑label stripping |
| Temporal/decision eval (`internal/eval`) | ✅ 14/14 cases evidence‑supported: historical questions never get the current policy, changes are listed, "why" questions carry the rationale, and a question with no recorded decision says so |
| OpenAPI and BFF contract | ✅ |
| Web `tsc` + Playwright | ✅ 31 specs (new: the answer shows remembered facts and when they were true). Note: under heavy host load (load average above 60) specs time out and pass on rerun |
| iOS / Android unit | ✅ 10/10 / ✅ 20/20 (the answer context decodes, with nanosecond dates) |
| Live API | Pricing A (from Jan 1) → B (from Jul 1) and a June 20 decision. "What was our pricing policy in March 2026?" → Policy A, with B noted as later. "What is it?" → B. "Why did we move to 20%?" → the recorded churn rationale. "What changed since June 15?" → the replacement first, then the decision and the additions, in 30.7s (which would have been a 504 before) |

### Still open (Phase 3)

Contradictions across *different* keys; a verification workflow; "what changed" over documents and graph (not only memory); persisting packets with workflow runs; version history on the web Memory page.

## 23. Phase 4 step 1 — integrations through self-hosted Nango (2026‑09‑25)

Decision recorded in [ADR‑015](../adr/adr-015-adopt-nango.md): self-hosted Nango (free edition) for auth, token refresh, the Connect UI and the proxy, covering 1,025 providers. Core tools are Breno actions through the proxy; the long tail goes through governed MCP (next step).

### Delivered

| Area | Change |
|---|---|
| Infrastructure | `infra/docker/nango` (its own Postgres and Redis; the server on 3013, Connect UI on 3019; secrets in the git-ignored `.env`). `infra/k8s/nango.yaml`: Deployment, Service, TLS Ingress (server and Connect hosts) and a NetworkPolicy allowing only the API and the ingress controller. The secret template and API env are in `secret.example.yaml` and `deployment-api.yaml` |
| Data | Migration 080: `auth_backend`, `nango_connection_id`, `nango_integration` and `connected_by` on `connectors`, a CHECK on their shape, and a unique index per workspace |
| API | `connector/nango` client (integrations, Connect sessions, connections, proxy). `internal/integrations`: `GET /integrations` (catalog with this workspace's connections, plus `can_manage`), `POST /integrations/{key}/connect`, `POST /integrations/sync`, `DELETE /integrations/connections/{id}`. Owners and admins only for writes, all audited. Unset `NANGO_*` → 503 "not configured" |
| Actions | `slack_post`, `email_send` (Gmail), `calendar_create`, `github_issue_create` and `jira_issue_create` run through the workspace's Nango connection when there is one, and fall back to native credentials otherwise. Provider failures are reported, never hidden, and still pass through policy → approvals → audit |
| Web | `/admin/integrations`: catalog, Connect in a popup (the connection is recorded when the popup closes), add account, disconnect. Viewers see state only. The workspace hub links to it; the native page is renamed "Sync sources" |

### Findings fixed during this step

1. **Connect UI reported "session expired" on self-hosted.** The link lacked `apiURL`, so the UI called Nango Cloud. The client now adds it.
2. **Nango rows would have shown up in native connector management and sync.** Native queries are now scoped to `auth_backend = 'native'`, and an integration test covers it.
3. **The Refresh button 403'd for viewers** (sync is a write). Non-managers now just reload the list.

### Testing

| Suite | Result |
|---|---|
| Go unit + integration (fresh DB, 80 migrations) + vet | ✅ all packages. New: nango client, integrations service/handler, Nango action mappings (per tool, failures surfaced, email header injection, governed end to end with cross-workspace isolation), repository against Postgres (idempotent upsert, isolation, disconnected never used, native/Nango separation, CHECK) |
| OpenAPI drift | ✅ `/integrations` documented |
| Web `tsc` + Playwright | ✅ new `integrations-smoke` (admin connect → sync on close; viewer has no controls; not-configured state) + admin-nav |
| Live, local Nango | Maya (owner) logged in on the web, connected through the real Connect UI popup; the connection was recorded for her workspace with `connected_by` = Maya, then disconnected (removed in Nango, audited). Ben (viewer, in Maya's workspace): `can_manage` false; connect/sync → 403. A governed `github_issue_create` ran request → confirm → execute → Nango proxy → GitHub, and GitHub's "Bad credentials" (fake token) was reported and audited as a failure, not success |

### Needs from the product owner

OAuth developer apps for **Google (Gmail, Calendar, Drive), Slack, GitHub and Atlassian**, each with redirect URL `<NANGO_PUBLIC_SERVER_URL>/oauth/callback` (locally `http://localhost:3013/oauth/callback`). Until those exist, only token-based integrations (for example a GitHub personal access token) can be connected for real.

### Next (Phase 4)

Governed MCP for the long tail (grants per agent, default high risk); moving the core sync sources onto the proxy and retiring the native adapters; routines; and a periodic reconcile so connections removed in Nango are marked without a manual refresh.

## 24. Phase 4 step 2 — developer-app setup and the governed MCP gateway (2026‑09‑28)

### Developer apps, registered from `.env`

The product owner fills in `infra/docker/nango/.env`: Google, Slack, GitHub App, Atlassian, Linear and Notion. `.env.example` has a comment per app on where to create it and which scopes it needs. Then `infra/docker/nango/setup-integrations.sh` (the `nango-setup` command) creates or updates each integration in Nango:
- It is idempotent and never prints secrets.
- Empty apps are skipped; a half-filled app is reported as an error.
- One Google client serves Gmail, Calendar and Drive, with different scopes per integration.
- A GitHub App's key must be the PKCS#1 `.pem` GitHub generates. `*.pem` there is git-ignored.

It was verified live with dummy credentials: every integration was created and then updated. Connect then redirected to Slack's and Google's real sign-in pages with our client ID, the scopes above and the `/oauth/callback` redirect URL.

### Governed MCP gateway ([ADR‑017](../adr/adr-017-governed-mcp-gateway.md), migration 081)

| Area | Change |
|---|---|
| Data | `mcp_servers` and `mcp_tools` (RLS). A tool can only be enabled when its current definition hash is the reviewed one (CHECK) |
| Client | Streamable HTTP (2025‑06‑18): JSON and event‑stream responses, sessions, pagination, 4 MB cap. https only; private/local addresses refused at connect time (dev override is ignored in production) |
| Gateway | Register (public, or signed in with a workspace Nango connection whose token is fetched per call), discover, review (enable + risk), refresh (a changed tool is disabled until re-reviewed; a dropped tool is marked removed), remove. Owners/admins only, audited |
| Governance | Enabled tools are actions `mcp:<server>/<tool>` through policy → approvals → audit. The risk is the workspace's review. Execution re-checks the tool is still enabled |
| Agents | Custom agents can be granted enabled MCP tools only. The runtime gets each tool's schema, with third-party descriptions framed as data. The catalog lists the workspace's enabled tools |
| Web | Integrations page → MCP servers: add (with sign-in choice), per-tool review with schema, risk and enable/turn off, changed‑since‑review and removed states, refresh, remove. Viewers read only |

### Testing

| Suite | Result |
|---|---|
| Go unit + integration (fresh DB, 81 migrations) + vet | ✅ all packages. New: MCP client (JSON and SSE, sessions, pagination, JSON-RPC errors, refused credentials, SSRF blocks), gateway lifecycle against Postgres (discover → nothing callable → review → call → rug‑pull disables → removed tool can't be enabled → CHECK refuses → unreachable saved in error → remove), Nango‑signed server, governed MCP actions (person, cross‑workspace, disabled after approval), agent grants and tool docs, prompt framing of server text, `nango-setup` plan and upsert |
| OpenAPI drift | ✅ |
| Web `tsc` + Playwright | ✅ 12 specs across integrations, agents, approvals, admin‑nav (new: review and enable an MCP tool; viewer without controls) |
| Live | Against the official MCP reference server (`server-everything` 2026.8.31): all 13 tools discovered, all off. An unreviewed call was refused. `get-sum` was enabled at low risk, confirmed and executed ("The sum of 2 and 3 is 5."), with the full audit trail. In the browser, Maya reviewed and enabled `echo`. A custom agent granted only `echo` was refused a grant to `get-env`; run for real, it proposed `{"message": …}` from the schema, and policy (trusted, low) executed it: "Echo: governed hello from Breno" |

### Next (Phase 4)

Moving the core sync sources onto the Nango proxy and retiring the native adapters; routines; a periodic reconcile of connections and MCP tool refreshes; bulk review for large MCP servers.

## 25. Phase 4 step 3 — routines (2026‑09‑28)

Phase 4's acceptance criterion ("a routine runs on schedule, respects the agent's approval policy, and its failures appear in history and notifications") is met and was verified live. Design: [ADR‑018](../adr/adr-018-routines.md), migration 082.

| Area | Change |
|---|---|
| Data | `routines` and `routine_runs` (RLS). A unique run per `(routine, scheduled_for)` makes each slot run exactly once |
| Schedules | Weekly days and times, or five‑field cron, in an IANA timezone (DST‑correct). Runs at least 15 minutes apart. No new dependency |
| Scheduler | 30s ticks on the leader replica (`cluster.KeyRoutines`). Claim, then advance with compare-and-set. Slots more than 30 min late are recorded as skipped. Runs that never start (5 min) or never finish (30 min) fail |
| Governance | Each run is `agentdefs.Launch` as the owner with their current role, so the agent's policy decides what runs; proposals wait in Approvals. An owner who left, or an agent paused, archived or denied, pauses the routine with a reason |
| Visibility | Run history (status, summary, action outcomes, error). Failures and pending approvals always notify the owner; results notify when destination is `notify`. Audit: created, updated, deleted, run requested, succeeded, failed |
| API | `/routines` (list, create, get, update, delete, pause, resume, run, runs) |
| Web | `/routines` (nav rail): create and edit (agent, instructions, day chips and times or cron, timezone, destination), next run, last run, history with outcomes and a link to Approvals, run now, pause and resume, delete with confirmation |

### Findings fixed during this step

1. **App versus database clock.** Run timeouts compared the scheduler's clock to `NOW()`‑stamped times. The new tests caught it; every compared timestamp now comes from the scheduler's clock.
2. **BFF contract test broken by the MCP step.** The test parses `bootstrap.go` for route prefixes, and the one-line `r.Route("/x", h.RegisterRoutes)` form made later routes inherit the prefix. The MCP routes had been added that way after my last full run. Both routes now use the standard form, and the contract test passes.
3. **Unclear form labels.** Labels that wrapped the Agent and Timezone selects gave them names like "AgentDeadline announcerEcho…". The labels are now separate.
4. **A live-backend e2e spec writes to the dev database.** `e2e/settings-smoke.spec.ts` registers users on `localhost:8080`, which locally is `cb-backend` on `company_brain_dev`. Running the full suite created test users there (2 today, likely 9 on 2026‑09‑25). Scratch configs now exclude it. Recommendation: make that spec opt‑in (an explicit `E2E_API_URL`) instead of "whenever :8080 answers".

### Testing

| Suite | Result |
|---|---|
| Go unit + integration (fresh DB, 82 migrations) + vet + contract | ✅ all packages. New: weekly/DST/cron/validation, exactly-once under a replayed slot, result with pending approval → notification, agent failure → history plus notification (with destination history), paused agent → routine paused, missed slot → skipped, owner left → paused, stuck run → timed out, permissions and isolation, run now while paused, resume from now |
| Web `tsc` + Playwright | ✅ 38 of 39 specs (new routines‑smoke ×3). The one failure is the live‑backend settings spec above: it registers on :8080 and logs in through the dev server on :8090, so it can't pass in this setup and is unrelated to routines |
| Live | In the browser, Maya created "Echo check" (agent Echo checker, Mon 07:48 Africa/Lagos, 2 minutes ahead). At 07:48 the scheduler fired it on its own; the agent proposed `mcp:reference-server/echo` and policy executed it ("Echo: routine says hello"). The run was recorded as succeeded, Maya was notified, and the next run moved to Mon 5 Oct 07:48. Then, with the agent paused, Run now failed, the routine paused ("this agent is paused or archived — the routine was paused"), and Maya was notified |

### Next

Phase 4 remainder: move the core sync sources onto the Nango proxy (then retire the native adapters), periodic reconcile of connections and MCP tool refreshes, and bulk MCP review. Then Phase 5/6 per the plan.

## 26. Phase 4 step 4 — sync over Nango, and the connector scheduler that never ran (2026‑09‑28)

Also: the product owner authorized using and cleaning the dev database. The 11 `e2e_settings_*` test accounts and their workspaces were removed.

### Delivered

| Area | Change |
|---|---|
| Proxy transport | `nango.ProxyTransport` and `Client.ProxyClient`: a provider's API calls go through Nango's proxy for one connection. The base URL comes from Nango (templates resolved from the connection); headers are prefixed; other hosts are refused |
| Providers | GitHub, Slack, Google Drive, Notion, Linear and Jira sync through Nango connections via a `UseProxy` hook, with no auth code of their own. **Gmail sync implemented** (it was a stub): mail matching a required filter becomes one document per email, incremental by date, with the read scope opt-in |
| Engine | A `ProxyBinder` resolves Nango connections, so the same engine, checkpoints, jobs, logs and ingestion serve native and Nango connections. The binder is workspace-scoped: another workspace can't sync the connection |
| Integrations | Per-connection sync settings (policy plus app-specific settings, validated), "sync now", and last-sync status on each connection. Periodic reconcile marks connections Nango couldn't refresh as expired, and actions then say "not connected" |
| MCP | Periodic refresh of every server's tools: a tool changed since review is switched off automatically and audited as a system event |
| Web | Integrations page: per-connection sync settings and "Sync now", last-sync status, expired connections flagged for reconnecting |

### Existing defects found and fixed

1. **Scheduled connector syncs never ran.** The scheduler started, but nothing ever registered a connector, so `sync_policy` did nothing, and its in-memory schedule would have been lost on restart anyway. It is now database-driven: each tick finds connectors whose policy interval has passed since their last sync job, never overlapping a running one. It works for native and Nango connections and on the leader replica only.
2. **Cross-workspace credential race.** The provider registry handed every sync the same provider instance, and `Initialize`/`Authenticate` store the token, repository and site on it. Two workspaces syncing the same app at the same time could run with each other's credentials, and ingest into the wrong workspace. Providers are now registered by constructor and every use gets a fresh instance (with a regression test).
3. **A connector panic crashed the API.** Syncs run in their own goroutine with no `recover`; a provider panic (seen with GitHub's unchecked SHA slicing) would take the whole process down. It now fails that job, and the slicing is guarded.
4. **Sync job status always read as empty.** `GetSyncJob` scanned the state into a local variable and never set it.
5. Actions no longer lose a Nango connection because a sync changed the row's state. Only Disconnected, Disabled or Expired block them.

### Testing

| Suite | Result |
|---|---|
| Go unit + integration (fresh DB, 82 migrations) + vet + contract | ✅ all packages. New: transport (rewrite, prefixing, dropped provider Authorization, refused hosts, status and headers passthrough, templates), fresh provider instances, panic recovery, DB-driven scheduler, Gmail sync, reconcile marks expired and recovers, periodic MCP refresh disables a changed tool (system audit). **End to end against Postgres:** a Nango GitHub connection is configured, due by policy, synced by the real GitHub connector through a fake Nango proxy (every call carrying the connection's headers, none carrying a Breno token), content ingested into the right workspace, the job recorded, not due again until its interval, still usable for actions; another workspace can't sync it; an app without a syncing connector is refused clearly |
| Live, real Nango | The proxy transport against a real Nango connection (echo upstream): path and query forwarded, `Notion-Version` and `Accept` forwarded via the prefix, credentials injected by Nango, the provider's own token never forwarded |
| Web `tsc` + Playwright | ✅ 39 specs (new: configure sync, then sync now) |

A real sync from GitHub, Slack and the rest needs real connections: the developer apps in `infra/docker/nango/.env`, then `setup-integrations.sh`.

### Phase 4 status

The plan's Phase 4 is complete: routines, the MCP client with per-agent grants, a registry-driven catalog through Nango, and Nango for connections, OAuth, API execution and now sync. Native adapters stay as the syncing code; their hand-built OAuth is superseded by Nango connections, and they can be retired app by app once real Nango connections replace them. Next per the plan: Phase 5 (mobile, done early) and Phase 6 (skills, Teach Breno), plus billing once ADR‑014's questions are decided.

## 27. Phase 6 — Skills and Teach Breno (2026‑09‑28)

Phase 5 was assessed rather than finished: the native apps already cover sign-in, real states, Ask with sources and voice, private/shared capture, and an approvals inbox that shows exactly what will send — meeting the phase's first acceptance test (capture a commitment by voice, retrieve it by asking). Push notifications (the phase's second acceptance test), photo capture, mobile commitments and streaming answers remain, tracked with what they need in the new `docs/backlog.md`. Per the product owner ("focus on what matters now"), work moved to Phase 6 rather than finishing Phase 5's remainder first.

Design: [ADR‑019](../adr/adr-019-skills-and-teach-breno.md), migrations 083–084. Phase 6's acceptance criterion — "a drafted skill can't be used by any agent until approved; each skill version is auditable and revertible" — is met and was verified live (last row of Testing, below).

### Delivered

| Area | Change |
|---|---|
| Data | `skills` + `skill_versions` (RLS): candidate → approved / rejected / superseded, at most one approved version per skill (DB constraint), full history kept. `agent_versions.skill_ids`. `teach_sessions` for Teach Breno's background processing |
| Skills service | Draft (by anyone above viewer), approve/reject/restore/archive (owners and admins only), validate (confirm still accurate). Steps may name only registered tools (core connector actions or enabled MCP tool keys) |
| Governance | Attaching a skill to a custom agent version requires it to be approved and every tool its procedure uses to already be granted — checked at save time and again at run time, so a skill can never grant authority beyond the agent's own grants. The agent's prompt gets each followed skill's procedure, told to stop at its approval points; every run records which skill versions it followed |
| Teach Breno | `/skills/teach`: notes, a voice recording, or a screen recording with narration → a candidate draft, processed in the background (poll the session). Video is split into audio (transcribed) and up to 8 sampled frames (described by the vision model); the recording is deleted right after processing, keeping only the transcript/frame notes as the reviewer's evidence. Model output is parsed tolerantly, since real models don't always match a strict schema |
| Web | `/skills` (nav rail): write a skill or Teach Breno, review a draft against the approved version with changes highlighted, approve/reject with a note, version history with restore, validate, archive. The agent editor gets a "Skills it follows" picker (approved skills only, flags missing tool grants) and shows attached skills on each agent card |

### Findings fixed during this step

1. **Real model output didn't match the strict draft schema.** A live run against the workspace's actual model returned `success_metrics` as a newline-separated string instead of a list, which failed the original strict decode. Draft parsing is now tolerant (a list as a single string, a step as a plain string, `null` for an empty list) — a real bug live testing caught before merge, not a hypothetical.
2. **Teach Breno required a transcriber even for a silent screen recording.** A workspace without transcription configured could not teach from any recording. Video now teaches from its screens (and notes) when no transcriber is available; only a plain audio upload requires one.

### Testing

| Suite | Result |
|---|---|
| Go unit + integration (fresh DB, 84 migrations) + vet | ✅ all packages. New: skill lifecycle against Postgres (draft → approve → new draft while agents keep the old version → reject → approve v3 → restore v1 as v4, exactly one approved row throughout, cross-workspace isolation, full audit trail), rendering, agent attachment (draft skill refused, missing tool grant refused, only Custom runtime, approved skill's procedure reaches `VersionFor`), agent output records the skill versions it followed, Teach from notes and from a real `ffmpeg`-generated screen recording (audio extracted and transcribed, frames sampled and described, both reaching the draft, recording deleted afterward), teaching without a transcriber, tolerant JSON parsing of realistic model output shapes |
| OpenAPI drift + BFF contract | ✅ |
| Web `tsc` + Playwright | ✅ 3 new specs: review a taught draft against the approved version and approve it (diff highlighting, evidence panel), Teach Breno from notes through a polled background session, a member can draft but not approve |
| Live, real model and real screen recording | A synthetic screen recording (a rendered admin-panel screenshot showing order #1042, $120, paid 12 days ago + synthesized narration audio) was taught through the real running API with the real drafting and vision models (no transcriber was configured in this environment, correctly exercising the notes+frames-only path — confirming that fallback live, not just in a test). The first attempt surfaced finding 1 above (fixed, with a regression test); the retried attempt succeeded end to end: 8 frames sampled and correctly read ("Order #1042, Ada Obi, $120.00, Paid, 12 days ago"), combined with the spoken/typed notes into a draft with the right steps, the right $200/90‑day decision rules, `jira:jira_issue_create` correctly tagged on the one step that creates the ticket, and four genuinely ambiguous points correctly flagged as `"Unclear: …"` exceptions rather than invented. The draft showed `approved_version: null` (unusable) until approved via `POST /skills/{id}/versions/1/approve`, after which `approved_version: 1`, the version history and the audit trail (`skill.drafted`, `skill.approved`) were all correct. The uploaded recording was confirmed deleted from the server after processing |

### Next

The rest of the backlog (`docs/backlog.md`): Phase 5's push notifications and mobile remainder (needs Apple/Firebase keys from the product owner), moving old sync sources fully onto Nango, MCP bulk review, skill decay, Temporal for long-running workflows, billing once ADR‑014 is decided.

## 28. Phase 5 remainder — photo capture (2026‑09‑28)

Per the product owner ("go with your recommendation, keep track of what's not done"): Phase 5's mobile remainder, starting with photo capture. Design notes: addendum to [ADR‑012](../adr/adr-012-native-mobile.md).

### Delivered

| Area | Change |
|---|---|
| API | `POST /photo/describe` (multipart, PNG/JPEG/WEBP, ≤15 MiB): reads a photo with the vision model and returns its text, the same shape as `/voice/transcribe`. `ImageVisionExtractor.ExtractText` (new): the same provider-calling logic `Extract` already uses, but fails clearly instead of degrading to a labeled placeholder — a capture flow must never hand someone placeholder text to save as if it were their photo's content |
| iOS | `PhotoButton`: camera or Photos library, sends to `/photo/describe`, the text joins the same editable field and private/shared choice voice capture uses. Camera option hidden when unavailable (Simulator, no-camera devices) instead of crashing |
| Android | `PhotoButton`: the system Photo Picker (no storage permission) or the camera via a new `FileProvider` (no `CAMERA` permission needed — an implicit intent, not direct hardware access). Gallery picks are normalized to JPEG and downscaled so the server always receives a supported, bounded upload |

### Testing

| Suite | Result |
|---|---|
| Go unit (extractor + handler) | ✅ new: `ExtractText` unconfigured / success / configured-but-fails (error and empty-response cases) without changing `Extract`'s existing placeholder-degrading contract (its own tests still pass unmodified); handler auth, unconfigured, no-provider-configured (never leaks the placeholder text), success, provider failure, empty upload, unsupported type. Full suite + vet + format clean on a fresh DB; OpenAPI drift test updated and passing |
| iOS | ✅ builds (`xcodebuild build`) and 11/11 unit tests (new: `PhotoDescription` decode) |
| Android | ✅ debug and R8 release builds (3.26 MB, unchanged from baseline) and 21/21 JVM unit tests (new: `PhotoDescription` decode) |
| Live, real vision model | `POST /photo/describe` against the real running API and real vision model, given the same rendered admin-panel screenshot used for Teach Breno: returned the order details accurately. No auth → 401; an audio file → 400 `UNSUPPORTED_IMAGE`; an empty file → 400 `INVALID_IMAGE`. (Mobile UI itself wasn't driven live this round — the endpoint contract both apps call was verified for real instead) |

### Backlog status

`docs/backlog.md` updated: photo capture removed from the Phase 5 remainder list. Still open there: push notifications (needs Apple/Firebase keys), commitments on mobile, streaming answers, realtime voice (deferred by design), and everything else already tracked.

## 29. Phase 5 remainder — commitments on mobile (2026‑09‑28)

Continuing "close the gap": list, mark-done and snooze for commitments (`memory_records` with key prefix `commitment:`), on both apps. Design notes: addendum to [ADR‑012](../adr/adr-012-native-mobile.md).

### Delivered

| Area | Change |
|---|---|
| API | `PATCH /commitments/{id}/status` extended: `due` in the body is optional. `due` alone resets `status` to `pending` with the new due date — snooze, reusing `ListDueWithHorizon`'s existing `status == pending` + `IsDue(due, …)` filter as-is, no new status enum or filtering path. A bare PATCH still defaults to `status: done`. `due` in the past → 400 `INVALID_DUE`. `docs/openapi.yaml` and its embedded copy updated; drift test passing |
| iOS | `CommitmentsView`: Open/Done sections reached from Home's "You promised" card (a "See all" link when populated, a plain "Commitments" card when nothing's due soon — always discoverable, never just the briefing's slice). Snooze via a 3-option sheet (later today / tomorrow morning / next week), both actions real `PATCH` calls. Fixed two latent bugs while building it: `APIClient.encoder` had no `dateEncodingStrategy` (would have sent Unix timestamps instead of RFC 3339 — never previously hit because no request had encoded a `Date` before); a Swift property was initially cased `artifactId` instead of the Go tag's literal `artifactID` |
| Android | `CommitmentsScreen`: same Open/Done + snooze design, reached the same way from `HomeScreen` via local toggle state (the app has no `NavHost`, so this stays scoped rather than introducing one for a single screen). `ScreenScaffold` gained an optional back button for it. A **real bug, not just latent**: `ApiClient`'s `JsonNamingStrategy.SnakeCase` transforms `@SerialName` values too — it does not exempt them — so `@SerialName("artifactID")` on a `dueAt`/`artifactId`/`artifactTitle`-shaped field still produced `artifact_id`, silently decoding the API's actual camelCase keys as null (confirmed by a diagnostic test before shipping). Fixed with `@JsonNames`, which is used as a literal decode key regardless of the naming strategy — verified by direct diagnostic (`@SerialName("Xyz…")` round-tripped as `xyz_…`; `@JsonNames("Xyz…")` matched the literal key) before trusting the fix |

### Testing

| Suite | Result |
|---|---|
| Go unit | ✅ new: `TestUpdateCommitmentStatus_Snooze` (store → snooze with future due → status/due/text verified → excluded from a 24h `ListDueCommitments` horizon → status-only update leaves due untouched), `TestUpdateCommitmentStatus_NotFound`, `TestHandlerUpdateStatus` (bare PATCH → done; `due`-alone → pending + due set; past due → 400; explicit status+due → status honored), `TestHandlerUpdateStatus_Unauthorized`. Full package suite: 24/24 |
| iOS | ✅ builds (`xcodebuild build`) and 13/13 unit tests (new: `Commitment` decode pinning the literal `artifactID` casing, `UpdateCommitmentRequest` RFC 3339 date encoding) |
| Android | ✅ debug and R8 release builds, 25/25 JVM unit tests (new: `commitmentDecoding` — pins the `@JsonNames` fix against the Go API's literal camelCase shape — and `updateCommitmentRequestOmitsUnsetFields`, confirming a mark-done PATCH never accidentally carries a stale `due`) |
| Live | Not run against a live server this round — the backend commitment store/handler logic was already covered end-to-end by the Go suite above (unchanged from prior work), and the one real defect this step surfaced (Android's naming-strategy/`@SerialName` interaction) was in the client's JSON mapping, now pinned by a contract test built from the API's literal documented wire shape rather than an assumption |

### Backlog status

`docs/backlog.md` updated: commitments on mobile removed from the Phase 5 remainder list. Still open: push notifications (needs Apple/Firebase keys), streaming answers (web and mobile — next), realtime voice (deferred by design).

## 30. Phase 5 remainder — streaming answers, mobile (2026‑09‑28)

Checking scope first turned up that this item was half-done already: `GET /search/ask/stream` (SSE, gated behind the org-scoped `streaming_answers` flag, fails closed) and the whole web side — the BFF proxy (`app/api/search/ask/stream/route.ts`, streams the backend body straight through, no buffering), the `useAsk().askStream()` hook (chunk-by-chunk SSE parse, falls back to the blocking `POST` on any failure), and all five web surfaces that call it — were already built and wired, from work this audit trail hadn't captured a report for. Only iOS and Android were still asking with a single blocking `POST search/ask`. This step closes that gap, bringing both native apps to parity with web.

### Delivered

| Area | Change |
|---|---|
| iOS | `APIClient.askStream(question:conversationId:onChunk:)`: opens the SSE request with `URLSession.bytes(for:)`, walks `bytes.lines` (an `AsyncSequence<String>` that already assembles complete UTF-8 lines regardless of how TCP chunks arrive), dispatches `chunk`/`done`/`error` frames, hops to `@MainActor` for each `onChunk` call since the method runs on the `APIClient` actor. `AskView.Turn` gained `streamingText`; `TurnView` renders it live in a card while no final `answer` has landed. Any streaming failure (flag off, dropped connection, no `done` event) falls back to the existing blocking `POST`, exactly like web |
| Android | `ApiClient.askStream(...)`: reads the SSE body via OkHttp's `ResponseBody.source()` (okio `BufferedSource.readUtf8Line()`, same complete-line guarantee), same event dispatch and same blocking-`POST` fallback on any failure. `AskScreen`'s `Turn` gained `streamingText`, rendered the same way while no answer has landed |
| Both | The `done` event's JSON is the bare `SearchAnswerData` shape, not wrapped in the usual `{success,data,error}` envelope (confirmed live, see below) — both clients decode it directly rather than through their normal envelope decoder |

### Testing

| Suite | Result |
|---|---|
| iOS | ✅ builds (`xcodebuild build`) and existing 13/13 unit tests pass (the SSE parser itself isn't unit-testable without a mock `URLSession` supporting `AsyncBytes`, so it leans on the live check below instead, matching how the web hook's `askStream` also has no dedicated unit test) |
| Android | ✅ debug and R8 release builds. New: 4 tests against a real `MockWebServer` HTTP server (not mocked at the parsing level) — chunks delivered in order then a `done` Answer; throws (so the caller falls back) on a non-200/non-SSE response, a stream that ends without a `done` event, and an `error` event. Full suite: 29/29 |
| Live, real model | The actual blocker for trusting either client's SSE parser: enabled `streaming_answers` for a throwaway test org in `company_brain_dev` (org-scoped flag row, not global), registered a test user, called `GET /search/ask/stream` for real against the real model. Confirmed live: `event: chunk` / `data: {"text":"…"}` frames arrive incrementally (including multi-byte UTF-8 — curly quotes, an emoji — split cleanly across frames), followed by one `event: done` carrying the unwrapped `Answer` JSON (`insufficient_evidence: true` correctly set for a question with no matching evidence). This is exactly the shape both mobile parsers were built against — confirms the assumption rather than leaving it as one. Test org, user and flag override deleted afterward |

### Backlog status

`docs/backlog.md` updated: streaming answers removed from the Phase 5 remainder list entirely (web already done, mobile now done too). Phase 5 remainder: push notifications only (needs Apple/Firebase keys from the product owner) and realtime voice (deferred by design, plan §Realtime voice).

## 31. Phase 5 close — push notifications (2026‑09‑29)

Per the product owner ("close phase 5, and add what you need from it in .env"): device registry, real APNs and FCM senders, wired into approvals and routine failures, both apps registering their device token — everything buildable without the product owner's actual Apple/Firebase artifacts, which this step scaffolds `.env` for rather than fabricates. Design notes: addendum to [ADR‑012](../adr/adr-012-native-mobile.md).

### Delivered

| Area | Change |
|---|---|
| API | Migration 085: `device_tokens` (one row per install, keyed to a user not a workspace — the same phone stays registered as its owner switches workspaces). New `internal/push` package: a real APNs sender (ES256-signed JWT provider auth per RFC 7515, spoken over HTTP/2 via `golang.org/x/net/http2`) and a real FCM sender (Firebase HTTP v1, authenticated through the service account's OAuth2 flow via `golang.org/x/oauth2/google` — already a project dependency, so no new module for that half). Both are entirely optional: no Apple/Firebase config means `SendToUser` is a silent no-op, same degrade pattern as every other integration in this codebase. `POST /devices` / `DELETE /devices/{token}` register and unregister a token, scoped to the caller |
| Approvals | New `approvals.Notifier` interface + `SetNotifier`: `Request` now best-effort pushes whoever can currently decide (resolved by approver role from `organization_members`, plus the requester when self-approval is allowed) — backgrounded with a detached context, since reaching Apple/Google is real network latency that has no business sitting on the path that opens an approval |
| Routines | The existing `routines.Notifier` (in-app inbox only, on run failure) is now wrapped by `push.NotifierWithPush`, which best-effort also pushes — the in-app write stays the source of truth, a push failure is logged, never surfaced as the routine's own error |
| iOS | `APIClient.askStream`'s sibling: `AppModel` requests notification permission once per launch after sign-in, registers for remote notifications, and a new `PushDelegate` (`@UIApplicationDelegateAdaptor`) bridges `didRegisterForRemoteNotificationsWithDeviceToken` to `AppModel.registerPushToken`, which `POST`s `/devices`. Unregisters on sign-out. `project.yml` gained the Push Notifications entitlement (`aps-environment: development`) |
| Android | `PushService` (`FirebaseMessagingService`) registers a *new* token via `onNewToken`; `AppModel.registerCurrentPushToken` proactively registers whatever token FCM already has right after sign-in (the token can predate the sign-in, so relying on `onNewToken` alone would miss it), unregisters on sign-out. Firebase Messaging is wired in but **conditionally**: `app/build.gradle.kts` only applies the `google-services` Gradle plugin when `google-services.json` is present, and a `BuildConfig.FIREBASE_CONFIGURED` flag gates the actual registration call — the app builds and runs identically with or without the product owner's Firebase project file. `POST_NOTIFICATIONS` requested once at launch (Android 13+) |
| `.env` | New optional section: `APNS_KEY_ID`, `APNS_TEAM_ID`, `APNS_BUNDLE_ID`, `APNS_PRIVATE_KEY_PATH`, `APNS_ENVIRONMENT`, `FCM_PROJECT_ID`, `FCM_SERVICE_ACCOUNT_JSON_PATH` — every one optional, documented in `.env.example` with where in the Apple Developer portal / Firebase console to get each one. Blank placeholders appended to the real `.env` (never read, only appended to) so the product owner can drop values straight in |

### Testing

| Suite | Result |
|---|---|
| Go unit | ✅ new (`internal/push`, 16 tests): the APNs JWT is verified *cryptographically* against the signing key's own derived public key (not just "3 dot-separated segments" — a wrong R‖S encoding would have silently failed every real push) and its caching; APNs and FCM request shape (URL, headers, body, and the empty‑`Data` omission FCM needs) verified against real HTTP(S) test servers, including error-response paths; device registry (upsert-by-token reassignment, unregister scoped to the owner) and approver-role resolution (excludes soft-deleted memberships and other orgs) against a throwaway Postgres DB; handler auth/validation. Full backend suite (91 packages) + `go vet` clean on the same throwaway DB; `docs/openapi.yaml` (and its embedded copy) documents `/devices`, drift test passing |
| iOS | ✅ builds (`xcodebuild build`, now with the Push Notifications entitlement applied) and 14/14 unit tests (new: `DeviceRegisterRequest` encodes `{platform,token}`) |
| Android | ✅ debug and R8 release builds — critically, **both succeed with no `google-services.json` present**, proving the conditional plugin/flag gating actually works rather than assuming it. 29/29 JVM tests (new: a real register-then-unregister round trip against `MockWebServer`, verifying method, path and request body) |
| Live | Not run — real delivery needs the product owner's actual Apple/Firebase artifacts (APNs key, Firebase project), which don't exist yet. Everything short of that (JWT correctness, HTTP request shape, DB registry semantics, full app builds on both platforms) was verified for real rather than assumed |

### Backlog status

`docs/backlog.md` updated: push notifications removed from the Phase 5 remainder list. **Phase 5 is now fully built**; its only remaining item, realtime voice (LiveKit), is deferred by design per the plan ("only after push-to-talk proves value") rather than blocked or unfinished. Push notifications themselves will stay silent until the product owner adds their own Apple APNs key and Firebase project file — the `.env` section and this report say exactly what's needed and where to get it.

## 32. Phase 7 start — coin wallet and the Nigeria payment rail (2026‑09‑29)

Per the product owner ("let's start phase 7, just analyze the nigerian market and choose the best price model" → "go ahead, all the registrations will be done letter, just tell me when you need them"): researched the Nigerian market first (payment infrastructure, purchasing power, the NRS's new digital-services VAT law, naira volatility), then built ADR-014's coin wallet from scratch — none of it existed before this step, only the design doc did — with both a USD/global rail (Stripe) and a Nigeria-specific rail (Paystack). Full research and reasoning: [ADR-014's Nigeria addendum](../adr/adr-014-credits-pricing.md#addendum-nigeria-pricing-and-payment-rail-2026-09-29).

### Delivered

| Area | Change |
|---|---|
| Wallet/ledger | Migration 086: `coin_wallets` (cached balance) + `coin_ledger` (append-only source of truth). New `internal/billing` package: `Purchase`/`Grant`/`Debit`/`Refund`, every write idempotent by `(org_id, idempotency_key)` so a retried webhook or job can't double-post. `Debit` checks the balance under a `SELECT ... FOR UPDATE` row lock in the same transaction as the write — concurrent spenders can't overspend a wallet |
| Stripe (USD) | One-time Checkout Sessions via the official `stripe-go` SDK (added as a real dependency — webhook signature verification is exactly the kind of security-critical wire format better handled by a vetted library than reimplemented) |
| Paystack (NGN) | A thin hand-written REST client (no official Go SDK exists) — `transaction/initialize` to start checkout, `x-paystack-signature` (HMAC-SHA512 of the raw body) to verify webhooks |
| Pricing | `USDPacks` ($5/$20/$50/$100, linear per ADR-014) and `NGNPacks`, the latter priced at Nigeria's PPP "Tier 3" discount rather than a raw FX conversion — e.g. the 500-coin pack is ₦4,500, not the ~₦6,500+ a straight conversion of $5 would give. Nigeria's 7.5% non-resident digital-services VAT (NRS, effective 2026-01-01) is added on top at checkout as its own line, never folded in |
| API | `GET /billing/wallet`, `GET /billing/packs` (only lists currencies with a configured provider), `POST /billing/checkout` (owner/admin-only — spending the workspace's money is an administrative act), `POST /billing/webhooks/{stripe,paystack}` (registered-but-inert without real keys, same contract as the Zoom/WhatsApp webhooks already in this codebase) |
| `.env` | New "Coin wallet billing" section: `STRIPE_SECRET_KEY`/`STRIPE_WEBHOOK_SECRET`, `PAYSTACK_SECRET_KEY`, plus success/cancel/callback URLs — every one optional, with exactly where in each dashboard to find it |

### Testing

| Suite | Result |
|---|---|
| Go unit | ✅ new (`internal/billing`, 27 tests): wallet/ledger against a throwaway Postgres DB (idempotent purchase replay leaves the balance and ledger unchanged after 3 retried webhook deliveries; a debit that would go negative is refused and leaves the balance untouched; **20 concurrent debits against a balance that can only satisfy 10 of them — exactly 10 succeed, balance lands at exactly 0, never negative**); Paystack request shape and webhook-signature verification against a real HMAC computation (not just "does it not crash" — a forged signature and a tampered body are both confirmed to fail); Stripe webhook signature verification via the real SDK; VAT math (NGN packs get 7.5% added, USD packs don't; NGN packs confirmed meaningfully cheaper than a raw FX conversion, not just currency-converted); handler auth, role gate, unknown-pack and unconfigured-currency paths. Full backend suite: 93/93 packages, `go vet` clean, OpenAPI documents all 6 new routes, drift test passing |
| Live | Not run — real payment delivery needs the product owner's actual Stripe and Paystack accounts, which don't exist yet (registrations deferred by agreement: "tell me when you need them" — now: see `.env.example`'s billing section). Everything short of that was verified for real rather than assumed |

### Not delivered this pass (see the ADR addendum for the full list)

The metering→ledger wiring for the actual rate card (an answer = 1 coin, etc. — `metering.Service` still only logs events; nothing yet calls `billing.Service.Debit`), reserve/settle for agent runs, zero-balance enforcement anywhere, and web/mobile wallet UI. The rate card was already flagged in ADR-014 as "to be tuned with real cost data," so wiring it before that tuning would mean re-wiring it later — flagging this explicitly rather than quietly leaving it half-done.

### Backlog status

`docs/backlog.md` updated: Stripe/Paystack account creation added to "Needs the product owner." Phase 7 remainder: custom roles + permission-matrix UI, 2FA enforcement, sessions UI, the metering→ledger wiring above, outcome analytics, OpenTelemetry end-to-end tracing, credential re-seal job, load tests, threat-model refresh.

## 33. Phase 7 — rate-card metering, reserve/settle, zero-balance enforcement (2026‑09‑29)

Per the product owner ("wire metering into the ledger... make the wallet actually spend"), closing the gap §32 flagged. Full design and reasoning: [ADR-014's metering addendum](../adr/adr-014-credits-pricing.md#addendum-rate-card-metering-reservesettle-and-zero-balance-enforcement-2026-09-29).

### Delivered

Every operation on ADR-014's rate card now debits the ledger for real, through a narrow per-package `Billing` interface (structurally satisfied by `*billing.Service` — same pattern as `Notifier`/`Roles` elsewhere in this codebase) wired once in `bootstrap.go`.

| Operation | Where | Enforcement |
|---|---|---|
| Answer (Ask, streaming or not) | `answer_service.go` — 1 coin after success | Refused *before* generation if the wallet can't cover 1 coin (`search_handler.go`), so a broke workspace never burns a real model call |
| Agent run | `orchestrator.go` — real **reserve/settle**: 2 coins reserved before the task is even saved, settled (extra debit or full refund on failure) once actual cost is known | A workspace that can't cover the reserve never gets a task queued — no ghost task left behind |
| Connector action | `actions/service.go` — 1 coin after execution | Not refused for low balance — already approved by a person; ADR-014 is explicit that approved actions still execute. Best-effort/logged instead |
| Voice transcription | `voice_handler.go` — 1 coin/minute after success | Refused before transcribing on a zero balance. One known gap: no persisted record to key idempotency off, so a lost-response client retry can double-charge — documented, not hidden |
| Document ingestion | `document_ingestion_service.go` — 1 coin/page after success | Best-effort post-success (page count isn't known until after extraction) |

### Testing

| Suite | Result |
|---|---|
| Go unit | ✅ 8 new tests for the two genuinely novel pieces of logic: `orchestrator_billing_test.go` (4 — a real `Orchestrator` against a wallet-backed fake: expensive run settles the extra, cheap run settles nothing extra, failed run refunds the full reserve, an unaffordable reserve leaves no task persisted at all — not just an error returned) and `search_handler_test.go` (4 — an empty wallet gets 402 before either `Ask` or `AskStream` reaches the answer service; a funded or unconfigured wallet is proven to pass through by actually reaching the (deliberately nil in-test) answer service, not by inspecting a status code a refusal would also have produced). Full backend suite: 93/93 packages, `go vet` and `gofmt` clean on a fresh throwaway DB |
| Live | Not run — same reasoning as §32: real spend only matters once real coins can be purchased, which needs the product owner's Stripe/Paystack accounts. The state-machine correctness of reserve/settle/refund/refusal was verified for real against a real `Orchestrator` instead of assumed |

### Not delivered this pass

Pricing itself remains provisional (ADR-014 flagged the whole rate card as "to be tuned with real cost data" from the start — this closed the wiring gap, not the pricing one). Web/mobile wallet UI, starter coins, plan-tier interaction, and personal spending caps are all still open (ADR-014's original questions 1–3, plus UI).

### Backlog status

`docs/backlog.md` updated: metering→ledger wiring, reserve/settle and zero-balance enforcement all removed from the Phase 7 remainder list. Still open: web/mobile wallet UI, ADR-014's remaining open questions, custom roles + permission-matrix UI, 2FA enforcement, sessions UI, outcome analytics, OpenTelemetry tracing, credential re-seal job, load tests, threat-model refresh.

## 34. Frontend-backend wiring audit, and closing what it found (2026‑09‑29)

Per the product owner ("check what is wired and what is not.. trace all the backend end points"), every documented route group (49 groups, ~236 paths in `docs/openapi.yaml`) was cross-referenced against the web app's BFF proxy routes (`apps/web/app/api/**/route.ts`) and actual page usage, using the original Cyndra UX-comparison table from §1–§19 as the bar for what a competitive knowledge-work product surfaces. Two genuine gaps were found — backend and BFF-capable, but with no UI ever built — plus one documentation-drift item and one real backend bug, both caught only by testing this pass rather than by the existing automated checks.

### Gaps found and closed

| Gap | Backend state before | Closed by |
|---|---|---|
| **Sensitivity labels** | `internal/governance/labels` fully implemented (create/list/delete labels, grant/revoke, enforcement middleware) since an earlier phase; zero UI, zero BFF routes | New BFF routes (`/api/labels`, `/api/labels/[id]`, `/api/labels/grants`, `/api/labels/grants/[id]`) and two new sections on `/governance`: "Sensitivity labels" (one per tier: public/internal/confidential/restricted) and "Who can read what" (grant creation/revocation) |
| **Knowledge spaces** | `internal/application/spaces` + `spaces_handler.go` fully implemented (CRUD, membership, document assignment/sharing) per ADR-010; no BFF, no UI, no workspace-hub entry | New BFF routes (`/api/spaces`, `/api/spaces/[id]/members`, `/api/spaces/[id]/members/[user_id]`) and a new `/spaces` page (create space, per-space member list/add/remove); linked from the Workspace hub |

**Deliberate scoping decision**: the labels UI supports only **user-level** grants, not role-level, because `label_grants.role_id` references a legacy global `roles` table (Super Admin/Organization Owner/Standard User) predating Phase 1's role canonicalization (owner/admin/member/viewer) — the two vocabularies don't map cleanly, and exposing a role picker that doesn't match the roles shown everywhere else in the product would be actively misleading. Reconciling the two role systems is a backend decision, not a UI one — left open, not hidden.

**Deliberate scoping decision**: space membership uses a user-ID text field rather than a picker, since a proper picker needs the same people-search component used on the Members page — noted inline in the UI as a follow-up, not silently shipped as if finished.

### Documentation drift found and fixed

`GET /me` and `PUT /me` (the caller's own profile) were live, implemented, and used by the web app, but **undocumented in `docs/openapi.yaml`** — missed by `TestOpenAPI_NoUndocumentedRouteGroups` because that test only asserts route *groups* exist in the spec, not that every path within a documented group is itself present. Added both to `docs/openapi.yaml` and the embedded copy; `TestEmbeddedSpecMatchesRepo` and the full `internal/apidocs` suite confirmed both stay byte-identical.

### Real bug found and fixed

Live-testing label creation (`POST /labels`) as part of closing the gap above surfaced a pre-existing bug, not something introduced this pass: `CreateLabel` and `GrantLabel` in `internal/governance/labels/repository.go` used a plain `Exec` with no `RETURNING`, so the `created_at` field on the returned object — and therefore in the API response — was always the Go zero-value (`0001-01-01T00:00:00Z`), never the real timestamp. No existing test asserted on the actual value, so it went undetected until this pass's live curl check. Fixed by switching both to `QueryRow(...).Scan(&CreatedAt)` with `RETURNING created_at`; the two unit tests that mocked the old `Exec` path (`TestPGRepositoryCreateLabel`, `TestPGRepositoryGrantAndRevoke`) were updated to mock `QueryRow` instead, matching the corrected implementation rather than the bug.

### Testing

| Suite | Result |
|---|---|
| Go unit | `internal/governance/labels/...`: 18/18 tests pass on a fresh throwaway DB, including the two updated for the `created_at` fix. Full backend suite: 93/93 packages pass, `go vet ./...` clean, `gofmt -l` clean |
| Live (real binary, real DB, real curl) | Registered a user, created a `confidential` label (`created_at` confirmed as a real timestamp, not the zero-value), created and listed a user-level grant, revoked it, deleted the label. Created a `restricted` space, listed it, invited a second user into the org, added them to the space as `contributor` (member_count 1→2), listed members, removed them (member_count 2→1). Every response shape matched the handler/service contracts read beforehand |
| BFF proxy | Not independently curled beyond the pattern already established for every other route in this codebase (`backendUrl()` + `authHeaders()` passthrough) — the pages themselves are client-rendered (`'use client'` + `useEffect`), so pixel-level confirmation would need a connected browser, which wasn't available this pass |

### Cleanup

Live API process killed, both throwaway databases (`breno_gap_check_*`, `breno_labels_test_*`) dropped, temp binaries and logs removed — no state left running or on disk beyond the source changes.

### Backlog status

No `docs/backlog.md` changes needed: Labels UI and Spaces UI weren't tracked as backlog items before this pass — they were undiscovered gaps until this audit found them, and are now closed rather than deferred.
