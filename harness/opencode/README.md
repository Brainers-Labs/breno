# OpenCode coding employee

OpenCode is the coding runtime (D14). It connects to Breno's MCP server and
opens pull requests; it never merges.

## Setup

```powershell
# Install once (Bun is already on this machine), or use the npm CLI.
bun add -g @opencode/cli@2.3.0

# Per-session credentials: never commit these.
$env:BRENO_MCP_TOKEN = '<short-lived MCP token with read + write scope>'
$env:GOOGLE_GENERATIVE_AI_API_KEY = '<Gemini API key>'
$env:OPENCODE_SERVER_PASSWORD = '<server password>'

# Run from the repository workspace with this config.
opencode serve --hostname 127.0.0.1 --port 4097
```

The API root is `/api`. Point the Go API at it:

```powershell
$env:OPENCODE_URL = 'http://host.docker.internal:4097/api'
$env:OPENCODE_PASSWORD = '<same server password>'
```

The config reads `BRENO_MCP_TOKEN` through `{env:BRENO_MCP_TOKEN}`. The token is
org- and session-scoped; do not reuse a long-lived token.

## What the employee may do

- read, edit, run tests, create a branch, commit, push the branch;
- open a PR with `gh pr create`, comment, request review;
- call `breno_company_context`, `breno_search`, `breno_request_approval`,
  `breno_approval_status`.

## What it may not do

- merge, close, force-push, reset hard, deploy, sudo, or read secrets;
- touch a directory outside the workspace;
- open a PR without an approved `breno_request_approval`.

The `permissions` block is the first line of defence. Breno's action policy and
the PR branch protection are the second; do not rely on the prompt.

## Model

The config uses `google/gemini-2.5-pro`. Change it once the Gemini model catalog
is confirmed; the provider key is `GOOGLE_GENERATIVE_AI_API_KEY` (or the
provider's configured equivalent).

## Not yet wired

- The Go adapter that starts `opencode serve`, creates the session, streams
  `/event` and maps events into `agent_events` is the next C0 slice.
- `breno_request_approval` is live; it files a real `harness_session` approval,
  and deciding it resumes the session and queues a resume job.

## Why the split

OpenCode is MIT, has public source, a headless server/SDK and a real permission
engine; DSH has the stronger office/document skills. See
`docs/product/HARNESS-BOILERPLATE-OPTIONS.md` and D14.
