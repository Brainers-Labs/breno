# Session Handoff - 2026-11-16

**Status:** day closed. C0 control-plane and coding-runtime slices landed; no
model key yet.

---

## 1. What shipped today

| Commit | What |
|---|---|
| `ecf0580` | Approvals Inbox page, nav entry, un-hidden `/approvals` |
| `5e7f652` | `mcp_capture` / `harness_session` approval subjects + org cascade fix |
| `8bd808c` | `request_approval` / `approval_status`, Postgres harness store, resume job |
| `5475f0e` | OpenCode coding-employee config, permissions and prompt |
| `4cdec7c` | OpenCode HTTP client + harness adapter |
| `1bfb52c` | `/api/v1/harness/sessions` launch/list/get/events/cancel API |
| `afd4b88` | OpenCode v2 API flow, basic auth, runtime-failure mapping |

## 2. Verified live

- Migration 111/112/113 applied on the dev database.
- `company_context` MCP tool returns the real workspace/role/counts.
- `request_approval` creates a real `harness_session` approval; approving it
  resumes the session and queues an `agent_jobs` resume row; rejecting cancels.
- `/approvals` renders the Inbox with an authenticated session; the BFF returns
  the real approval list.
- `TestEveryOrgTableCascades` passes on a fresh migrated database.
- OpenCode 2.3.0 installed locally; server starts on `127.0.0.1:4097`.
- The launch API creates a real OpenCode session and stores its
  `runtime_session_id`.
- With no model key, the adapter correctly marks the Breno session **failed**
  (`outcome: "failed"`), not completed.

## 3. Local runtime state

- Docker Desktop and the stack were started; API is on `:8080`, web dev on
  `:3000`.
- Backend was last run with the local override:

  ```text
  OPENCODE_URL=http://host.docker.internal:4097/api
  OPENCODE_PASSWORD=breno-local-pass
  ```

  The override is `.tools/opencode-override.yml` (not committed). Without it,
  the launch endpoint returns 503 `HARNESS_NOT_CONFIGURED`.
- The OpenCode server was **stopped** at day close (port 4097 closed).
- OpenCode binary:

  ```text
  .tools\opencode\node_modules\@opencode\cli-windows-x64\bin\opencode.exe
  ```

## 4. What is not done

- No `GEMINI_API_KEY` / `GOOGLE_GENERATIVE_AI_API_KEY` was present, so no agent
  loop actually ran.
- The coding employee's PR creation is still prompt-level: `gh pr create` is
  allowed after `breno_request_approval`, but not yet *impossible* without an
  approved approval. The next hardening is a PR action tool or an OpenCode
  permission bridge.
- No UI for employee sessions yet; the API exists.
- OpenCode permission/SSE streaming is not wired; the adapter uses the v2
  prompt → wait → messages flow.
- No commit was pushed.

## 5. Next session

1. Set the Gemini key (both names):

   ```powershell
   $env:GEMINI_API_KEY = '<key>'
   $env:GOOGLE_GENERATIVE_AI_API_KEY = '<key>'
   ```

2. Start OpenCode with a known password and the Breno MCP token:

   ```powershell
   $env:OPENCODE_SERVER_PASSWORD = 'breno-local-pass'
   $env:BRENO_MCP_TOKEN = '<read+write token>'
   .tools\opencode\node_modules\@opencode\cli-windows-x64\bin\opencode.exe `
     serve --hostname 0.0.0.0 --port 4097
   ```

3. Restart the backend with the override, launch a session, and verify the
   first real coding run.
4. Then enforce the PR gate: either a Breno `create_pull_request` action that
   checks an approved approval, or an OpenCode `permission.updated` bridge that
   files the approval and replies only after the decision.

## 6. Branch

`feat/company-os-c0`, clean. Do not push without the owner.
