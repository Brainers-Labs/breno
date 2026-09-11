# Breno Go SDK — @company-brain/sdk-go

Go client for Breno's Knowledge Portability layer (MCP + Context API seed).

## Workspace discipline (arch §4)

Every retrieval is explicit: `workspace_id, actor, permissions, scope, sensitivity`.
The SDK never relies on a server-side "current workspace" implicit — you must pass
`workspace_id` per call or configure it once on the client.

```go
import sdk "company-brain/sdk-go/client"

// Per-client workspace (personal)
personalID := "workspace-personal-uuid"
client := sdk.NewClient(sdk.Config{
    BaseURL: "https://api.breno.ai/api/v1",
    Token:   os.Getenv("BRENO_TOKEN"),
}, sdk.WithWorkspace(personalID))

// Explicit per-call override — takes precedence over client default
records, err := client.Memory.Recall(ctx, orgWorkspaceID, "proposal Q3")
if err != nil {
    var apiErr *errors.APIError
    if errors.AsAPIError(err, &apiErr) && apiErr.Code == errors.CodeForbidden {
        // 403 / workspace boundary / sensitivity denied
    }
}

// Switch workspace on same client (e.g., after workspace switcher)
client.WithWorkspace(orgWorkspaceID)
ok, err := client.Memory.ConsolidateWithWorkspace(ctx, orgWorkspaceID)

// Backward compat: no workspace set logs WARN and falls back to JWT active workspace.
// Do not rely on fallback in production — always set workspace.
```

## Headers

`X-Workspace-ID` is sent on every request when a workspace is configured, either via
`WithWorkspace` or per-method `workspaceID` param. Server validates `workspace_id`
against token's `org_id` / `mcp_tokens.workspace_id` and `labelEnforcer`.

## Errors

Typed `*errors.APIError` with `Code`:

- `FORBIDDEN` — generic 403
- `WORKSPACE_BOUNDARY` — cross-workspace attempt (`boundary` in body)
- `SENSITIVITY_DENIED` — `sensitivity` label not granted (`confidential`/`restricted`)
- `NOT_FOUND`, `INVALID_REQUEST`

Use `errors.IsForbidden(err)` to handle all 403 variants.

## What can be retrieved per workspace type

| Workspace | Can retrieve | Requires grant / scope |
|---|---|---|
| personal | memory recall (own), document read (own), graph search (own) | `read:documents` if via MCP `read` scope |
| organization | same + spaces + workflow execution + export bundle | `read:memory`/`read:documents` via MCP `read`, `ask` for grounded Q&A, `export` for bundles; `confidential` docs need `label_grants` |

Cross-workspace reads require explicit `ContextBridge` consent — not via SDK/MCP alone.
