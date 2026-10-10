# ADR-013: Governed agents and one approval system

**Status:** Accepted (2026-09-25) · **Source:** Master Documentation 08 (Agents and
Governance) §3–§7 and §10, 11 (Security); audit Phase 2.

## Context

- **Autonomy was guessed.** Before this change, an action's autonomy "ladder level" came from a keyword heuristic
  (`attention.RuleScorer`) run over the payload text.
- **Only the requester could decide, and it was invisible to others.** Every action needed its own requester's confirmation, and nobody else could see it or decide it.
- **Workflow approvals were unsafe.** Workflow `HumanApproval` gates had no approver rules and no expiry. The step was looked up
  without a workspace check (a cross-workspace IDOR), and the approver was recorded as `"CLI/API"`.
- **Agents were code only.** They were registered runtimes with no owner, no instructions, no tool limits and no
  policy.
- **Nothing was actually sent.** Connector executors were shared, never-authenticated instances that returned `{"ok":true,
  "stub":true}`, so every executed action reported success without sending anything.

## Decision

> The model proposes. Policy authorizes. Systems execute.

1. **Risk registry (`governance/actionpolicy`).**
   - Every connector action has a registered risk:
     - Slack post, GitHub/Jira issue and calendar event are **medium**.
     - Email and WhatsApp are **high**.
   - Every agent runtime also has a registered risk:
     - Read, summarize and notify-the-requester runtimes are **low**.
     - Publishing into the knowledge base is **medium**.
   - Confidential or restricted content raises the risk one level, up to high. **Critical** is reserved for operations registered as critical.
   - An action that isn't in the registry can't run.
2. **One deterministic rule, `Decide(risk, requester, agent policy, tool)` → allow | approve | deny.** No LLM is involved.
   - Viewers and non-members are denied.
   - A person's own action waits for their own confirmation. Critical steps always need a second person (owner or admin).
   - An agent is denied any tool it isn't granted and anything above its risk ceiling. Otherwise its version's per-risk policy applies, and critical is never "allow".
   - A member who launched an agent may sign off its medium-risk proposals. High and critical need an approver role.
3. **Agent definitions (`agentdefs`, tables `agent_definitions` and `agent_versions`).**
   - Each definition has a name, owner and runtime, plus immutable versions carrying instructions, tool grants, max risk, per-risk policy, approver roles and approval TTL.
   - Presets:
     - **Observe:** reads only.
     - **Supervised** (the default): low-risk steps run; medium and high need approval.
     - **Trusted:** medium-risk steps run on their own; high needs approval.
   - Only owners and admins create or change agents, and every change is a new version.
   - Tasks and actions record the definition and version they ran under.
   - A new **Custom** runtime follows a definition's instructions over the workspace's memory, documents and graph, as the person who launched it. It can only *propose* actions for granted tools. Each proposal goes through `Decide`, and the outcomes are recorded on the task.
4. **One approvals system (`approvals`, table `approvals`).**
   - Connector actions and workflow approval gates both open an approval. Each approval records its subject, risk, requester (person, agent or workflow), agent version, the exact payload, evidence, approver roles, whether the requester may decide, the policy decision and an expiry.
   - Decisions are one conditional `UPDATE` (still pending, unexpired, same workspace), so there are no double decisions and no late approvals.
   - A sweeper closes lapsed approvals per workspace, and their subjects become expired or failed.
   - Every step is written to `audit_logs`, with the agent, requester, approver, approval ID and policy decision in `after_state`.
5. **Execution through the workspace's own connection.**
   - Each execution builds a fresh adapter, initialized and authenticated with that workspace's connector credential, opened with the credential cipher.
   - Without a usable connection, the action stays approved and the person is told plainly that nothing was sent.
   - Provider stubs no longer report success.
6. **The attention engine only decides how loudly to surface events.** It is no longer consulted for authorization.

## Consequences

- **API:**
  - New routes: `/approvals` (inbox, approve, reject), `/agents/definitions` (CRUD, versions, catalog, pause, resume, run) and `/agents/workflows/steps/{id}/reject`.
  - `/actions/{id}/confirm` is kept as the requester's shortcut; approvers use `/approvals`.
  - `GET /actions/{id}` is workspace-scoped.
- **Clients:**
  - The web Approvals inbox replaces the Actions page (`/actions` redirects to `/approvals?tab=actions`).
  - The Agents page gains governed agents.
  - Both phone apps read `/approvals`.
- **Behaviour changes:**
  - Actions that used to "execute" in stub mode now fail with `CONNECTOR_NOT_CONNECTED` until the workspace connects the integration.
  - Existing rows whose `result` contains `"stub": true` never actually happened.
- **Deferred:**
  - Push notifications to approvers (Phase 5, device registry).
  - Delegated approvers beyond roles (named people or groups).
  - Workspace-level policy overrides for people's own actions.
  - Skills attached to definitions (Phase 6).
