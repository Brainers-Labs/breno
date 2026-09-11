# Breno TypeScript SDK — @brainers/sdk-ts

TypeScript client for Breno's Knowledge Portability layer (MCP + Context API seed).

## Workspace discipline (arch §4)

Every retrieval is explicit: `workspace_id, actor, permissions, scope, sensitivity`.
The SDK never relies on a server-side "current workspace" implicit — you must pass
`workspace_id` per call or configure it once on the client.

```ts
import { Client } from './src/client';

const personalWorkspaceId = 'workspace-personal-uuid';
const orgWorkspaceId = 'workspace-org-uuid';

// Per-client workspace (personal)
const client = new Client({
  baseURL: 'https://api.breno.ai/api/v1',
  token: process.env.BRENO_TOKEN,
  workspaceId: personalWorkspaceId,
});

// Explicit per-call override — takes precedence over client default
const records = await client.memory.recall(orgWorkspaceId, 'proposal Q3');

// Switch workspace on same client (e.g., after workspace switcher)
client.withWorkspace(orgWorkspaceId);
const ok = await client.memory.consolidate(orgWorkspaceId);

// Backward compat: no workspace set logs WARN (console.warn) and falls back to JWT active workspace.
// Do not rely on fallback in production — always set workspace.
```

## Headers

`X-Workspace-ID` is sent on every request when a workspace is configured, either via
`withWorkspace` or per-method `workspaceId` param. Server validates `workspace_id`
against token's `org_id` and `labelEnforcer`.

## Errors

Typed `SDKError` with `code`:

- `FORBIDDEN` — generic 403
- `WORKSPACE_BOUNDARY` — cross-workspace attempt
- `SENSITIVITY_DENIED` — `confidential`/`restricted` label not granted
- `NOT_FOUND`, `INVALID_REQUEST`

```ts
import { SDKError } from './src/client';
try { await client.memory.recall(wid, 'q'); } catch (e) {
  if (e instanceof SDKError && e.code === 'FORBIDDEN') { /* 403 */ }
}
```

## What can be retrieved per workspace type

| Workspace | Can retrieve | Requires grant / scope |
|---|---|---|
| personal | memory recall (own), document read (own), graph search (own) | `read:documents` if via MCP `read` scope |
| organization | same + spaces + workflow execution + export bundle | `read` / `ask` / `export` scopes via MCP token; `confidential` docs need `label_grants` |

Cross-workspace reads require explicit `ContextBridge` consent — not via SDK/MCP alone.
