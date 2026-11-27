# C0 Implementation Plan - DSH Kernel and Breno Control Plane

**Status:** Active plan for C0 (weeks 0-6).
**Depends on:** `COMPANY_OS_SCOPE.md`, `DECISIONS-2026-11-15.md` D10,
`HARNESS-DSH-EVALUATION-2026-11-15.md`.

C0 proves one thing: **a governed employee can do a multi-step task, ask for
approval, survive a restart, and leave a complete audit trail.** Everything
else waits.

---

## 1. Work packages

| WP | What | Depends on | Acceptance |
|---|---|---|---|
| **WP0a** | DSH documents spike | a model key | A DSH headless session calls `mcp__breno__search` and returns the result |
| **WP0b** | OpenCode coding spike | a model key | `opencode serve` session calls the Breno MCP tool, permission ask/respond, abort/resume |
| **WP1** | Session/event schema + adapter | none | A fake harness session persists events and resumes without duplicating a write |
| **WP2** | Breno MCP bridge | WP1 | The harness discovers `breno_company`, `breno_memory`, `breno_actions`, `breno_approvals` |
| **WP3** | Approvals Inbox | WP1/WP2 | An approval reaches the right human, decision resumes the session |
| **WP4** | Employee builder v1 | WP1 | An employee is created, versioned and launchable |
| **WP5** | Coding employee alpha | WP0a/WP0b/WP2/WP3 | The harness opens a PR, cannot merge, review is human |
| **WP6** | Documents employee alpha | WP0a/WP2 | A DOCX/PPTX is produced, presented and stored as an artifact |

WP1 and WP2 can run in parallel with WP0. WP3 can start once the event contract
is stable. WP5 needs a model key and the coding container.

---

## 2. WP0a - DSH documents spike (blocked on a model key)

**Status:** patch built; MCP endpoint verified; headless model auth blocked.

What is already proven:

- Breno's MCP endpoint at `http://127.0.0.1:8080/mcp` accepts a read-scoped
  token and returns five tools: `search`, `fetch`, `list_documents`,
  `list_sources`, `read_document`.
- `mcp__breno__search` can be called over MCP and returns JSON.
- The DSH patch composes: `dsh --profile headless --patch harness/dsh/breno.patch.yml --dump-config`
  shows the `mcp-breno` entry.
- DSH headless starts, creates a session and reaches the model call. It fails
  with `MISSING_CREDENTIAL` (API-key route) or `ACCOUNT_SIGN_IN_REQUIRED`
  (account route) because this machine has no `DEEPSEEK_API_KEY` and the CLI
  cannot use the desktop login.

**Unblock:** set `DEEPSEEK_API_KEY` (or configure a pi-ai provider route) in the
environment, then run:

```powershell
$env:BRENO_MCP_TOKEN = '<read-scoped token>'
dsh --profile headless --patch harness/dsh/breno.patch.yml --json `
  "Call mcp__breno__search with query 'Breno' and limit 3; report the exact tool name and JSON."
```

**Pass:** the NDJSON contains `mcp__breno__search`; the final message reports the
result. **Fail:** no tool call, or `failOnStartupError` on MCP activation.

**Do not** commit the key or token. For production, Breno injects a per-session
key from the model gateway, not a global env var.

---

## 2b. WP0b - OpenCode coding spike

**Purpose:** prove the coding runtime and its permission/approval bridge.

```bash
git clone https://github.com/anomalyco/opencode
cd opencode && bun install
opencode serve --port 4096
```

Then:

1. Add Breno's MCP endpoint as an MCP server (`POST /mcp` or config) with a
   read-scoped token.
2. Create a session through the SDK or HTTP API.
3. Prompt it to call `mcp__breno__search`.
4. Watch `/event`; answer the permission `ask` via
   `POST /session/:id/permissions/:permissionID`.
5. Abort, resume, and inspect the session store.

**Pass:** the session calls the Breno MCP tool, the permission ask/response
works, and abort/resume leaves a coherent session. **Fail:** MCP tools are not
reachable, the permission path deadlocks, or the server cannot run headless
without a desktop.

**Gate:** both spikes must pass for their vertical. If one fails, fall back to
the other runtime for that employee and record the exception in D14; do not fork
before both are proven.

---

## 3. WP1 - Session/event schema and adapter

### 3.1 Migration

`migrations/postgres/111_harness_sessions.sql`:

- `agent_sessions`:
  - `id uuid pk`, `org_id uuid not null references organizations(id) on delete cascade`
  - `employee_id uuid null`, `employee_version int`
  - `created_by uuid null`
  - `harness text not null default 'dsh'`, `harness_version text not null`
  - `status text not null` (`queued|running|waiting_approval|completed|failed|cancelled`)
  - `task text not null`, `context jsonb not null default '{}'`
  - `model_provider text`, `model text`
  - `budget_coins int not null default 0`, `spent_coins int not null default 0`
  - `created_at`, `started_at`, `ended_at`, `last_heartbeat_at`
  - `error text`
- `agent_events`:
  - `id bigserial pk`, `org_id uuid not null`, `session_id uuid not null
    references agent_sessions(id) on delete cascade`
  - `seq bigint not null`, `type text not null`, `payload jsonb not null`
  - `created_at timestamptz not null default now()`
  - unique `(session_id, seq)`
- `agent_jobs`:
  - `id uuid pk`, `org_id uuid not null`, `session_id uuid not null`
  - `status text not null`, `available_at`, `lease_owner`, `lease_expires_at`,
    `attempts int not null default 0`
- Indexes: `(org_id, created_at desc)`, `(session_id, seq)`, `(status, available_at)`.

Must satisfy `TestEveryOrgTableCascades` (org FK with cascade).

### 3.2 Go package

`apps/api/internal/harness`:

```go
type Session struct { ... }
type Event struct { Seq int64; Type string; Payload json.RawMessage; At time.Time }
type StartRequest struct { OrgID, EmployeeID, UserID uuid.UUID; Task string; ... }
type Adapter interface {
    Start(ctx context.Context, req StartRequest) (*Session, error)
    Stream(ctx context.Context, sessionID uuid.UUID, sink func(Event) error) error
    Decide(ctx context.Context, sessionID, approvalID uuid.UUID, approved bool, note string) error
    Cancel(ctx context.Context, sessionID uuid.UUID) error
}
```

`Store` interface for sessions/events/jobs; Postgres implementation in
`harness/postgres`.

### 3.3 DSH adapter (first implementation)

`apps/api/internal/harness/dsh`:

- builds the command: `dsh --profile sdk --patch <profile>` with env
  `BRENO_MCP_TOKEN`, `DEEPSEEK_API_KEY`, `DSH_HOME` per session;
- starts the process, speaks JSON-RPC (or consumes `headless --json` for the
  first slice);
- maps events to `agent_events` (session, status, assistant, tool, approval,
  final);
- enforces wall time and max steps; kills the process on cancel;
- captures `present`ed files into the artifact store.

Start with the **headless `--json`** path for the spike, then move to SDK
JSON-RPC once event mapping is stable.

### 3.4 Tests

- Fake adapter emits a scripted sequence; the store persists it; a restart
  resumes at the last seq without duplicating a write.
- Cancel during a tool call marks the session cancelled and kills the process.
- Budget exhaustion marks the session failed with a clear error.
- Cross-org session access is denied.

---

## 4. WP2 - Breno MCP bridge

Extend the existing MCP server (`apps/api/internal/interfaces/mcp`) with a
company tool group. Keep the same token/scopes and read rule.

Tools for C0:

| Tool | Scope | Returns |
|---|---|---|
| `company_context` | read | org profile, caller role, member count, spaces, source count, recent items |
| `employee_context` | read | the employee's role, instructions summary, skills, allowed tools |
| `memory_search` | read | existing memory/graph recall with citations |
| `propose_action` | write | a dry-run action proposal + policy decision; does not execute |
| `request_approval` | write | files an approval, returns id/status; does not execute |
| `approval_status` | read | status/decision for an approval id |
| `publish_artifact` | write | stores a presented file and links it to the session |

`propose_action` and `request_approval` must not be able to bypass the action
policy. `request_approval` only files the request; execution happens after the
decision through the existing action service.

Tests: read scope cannot call write tools; a member cannot approve their own
critical request; a denied approval returns a normal result, not an error.

---

## 5. WP3 - Approvals Inbox

- Route `/inbox` in the app shell, visible when `company_os` is on.
- List: pending, approved, rejected, expired; filter by employee/risk/requester.
- Detail: payload diff, evidence, risk, cost, reversibility, policy decision,
  requester, approver chain, expiry.
- Actions: approve/reject with note; step-up MFA for R3+; delegation.
- Realtime: SSE/WebSocket update; the session resumes on decision.
- Empty/error/loading states; no fake rows.

Start with the existing approvals API; add a BFF route and a page. Do not
surface the old hidden workflow approvals panel; build the inbox as the single
approval surface.

---

## 6. WP4 - Employee builder v1

- Create/edit an employee: name, role, department, manager, instructions,
  skills, tools, model, autonomy, budget, schedule.
- Save as a new version (existing `agentdefs` versioning).
- Launch a session with the selected version.
- Show recent sessions, cost, approvals, artifacts.
- "Test run" in a sandbox with a fake/real model, clearly labelled.

This is mostly UI over existing `agentdefs` plus the new session API. Do not
invent a second agent model.

---

## 7. WP5 - Coding employee alpha

- Container image: DSH + git + gh + test toolchain; repo mounted at
  `/workspace/repo`; no host credentials.
- Short-lived GitHub App token scoped to one repo; branch prefix
  `agent/<employee>/<task>`.
- DSH profile: workspace-write, approval `ask` bridged to Breno, no
  `danger-full-access`.
- PR contract: conventional title, body (what/why/risk/test plan/rollback),
  `agent` label, CODEOWNERS review, CI required.
- The employee cannot merge, force-push, approve or deploy. A human merges.
- Post-merge: watch CI; if it fails, open a revert PR.

Acceptance: a real PR is opened by the employee, CI runs, a human reviews and
merges, and the session trace shows every command and tool call.

---

## 8. WP6 - Documents employee alpha

- DSH office skills + Breno brand/template skills.
- Input: brief, audience, format (DOCX/PPTX/PDF), deadline, approver.
- Pipeline: outline -> draft -> render -> human review -> publish.
- Store the source and rendered file as artifacts; link to the session.
- No external publication without approval.

Acceptance: a 5-page proposal and a 6-slide deck are produced, rendered, reviewed
and stored; the trace shows the office skill calls.

---

## 9. Order and parallelism

```
Week 1:  WP0a DSH spike + WP0b OpenCode spike | WP1 schema/types | WP2 company_context
Week 2:  integration gate | WP1 adapter + fake tests | WP2 actions/approvals | WP3 inbox shell
Week 3:  chosen harness real session | WP3 decisions/resume | WP4 builder
Week 4:  WP5 coding container | WP6 documents | hardening
Week 5-6: acceptance runs, audit, budgets, surface behind flag
```

WP0a/WP0b are the only items blocked on a model key. WP1/WP2/WP3/WP4 can start
today. Both spikes must pass before WP5.

---

## 10. First three days

1. **Today:** set a model key, run WP0a (DSH) and WP0b (OpenCode); compare the
   session, permission and event paths.
2. **Day 1-2:** migration 111 + `internal/harness` types + fake adapter test.
3. **Day 2-3:** `company_context` MCP tool + BFF route; verify the chosen
   harness discovers it.
4. **Day 3:** approvals inbox shell against the existing approvals API.
5. **End of week 1:** record the spike results and any fallback in D14.

---

## 11. Verification gates

- `GOOS=linux go build ./...`, `go vet ./...`, `gofmt -l .` clean.
- Web `tsc --noEmit` and `next build` clean.
- New migration applied twice on a fresh DB; cascade test passes.
- Fake adapter restart test passes.
- One live harness spike passes with a real key (DSH or OpenCode; manual,
  documented).
- No token or key in git; gitleaks clean.

---

## 12. Blockers and decisions

| Blocker | Owner | Workaround |
|---|---|---|
| No `DEEPSEEK_API_KEY` for DSH headless | owner/environment | set the key; or configure pi-ai with another provider |
| DSH account route not usable from CLI | DSH limitation | use API key/BYOK; desktop remains for interactive work |
| DSH pre-1.0 API churn | engineering | pin `0.2.2-rc.1`, SDK seam, contract tests |
| OpenCode Bun/Effect learning curve | engineering | timebox WP0b; one senior TS engineer; fall back to DSH |
| OpenCode coding assumptions | product/engineering | replace tools/prompts early; don't ship "build agent" language |
| LibreOffice MPL/LGPL | legal | notices/source offer; review before distribution |
| Coding container + GitHub App | engineering | start with a test repo and a fine-grained token |

---

*Start with WP0a/WP0b if the key is available; otherwise start WP1 and WP2 now.
The first code change should be migration 111 and the harness package, not another
UI surface. Both spikes must pass before WP5; record any fallback in D14.*
