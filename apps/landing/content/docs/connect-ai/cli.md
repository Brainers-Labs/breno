---
title: CLI
description: Work with your Breno workspace from the terminal — browser sign-in, ask, search, capture, export, MCP token management and a stdio MCP bridge.
---

The Breno CLI lives in the repository at `apps/cli` and ships as the `breno`
binary. Everything it prints comes from a real call against your workspace —
there are no simulated successes.

## Sign in

```bash title="Browser sign-in (OAuth 2.1 + PKCE)"
breno login
```

A browser opens; sign in and approve the CLI on the consent screen. The CLI
registers itself dynamically, starts a temporary listener on `127.0.0.1`, and
receives an MCP-scoped personal access token plus a refresh token. The token is
stored in your OS keyring (with an encrypted-file fallback), and the access
token is refreshed automatically as it expires. No password ever passes through
the terminal. `breno logout` clears everything.

## Ask, search, capture, export

These commands ride the same public REST API as the SDK, with your stored
sign-in token (or `--token` / `BRENO_MCP_TOKEN` to override):

```bash title="The day-to-day commands"
breno search "pricing decision"                 # retrieval only, no credits
breno ask "why did we drop the free tier?"      # grounded answer, with citations
breno capture note --title "Decision" --content "# Decision …"
echo "# Notes from standup" | breno capture note --title "Standup"
breno capture url https://example.com/post --depth detailed
breno export --out knowledge.zip                # portable bundle, real zip
```

**Ask may spend workspace credits** — the same engine powers `ask_knowledge`.
Search never generates anything.

Capture is the human path: a note saves directly. The AI-assistant path is
different by design — see [MCP server](/docs/connect-ai/mcp-server), where
`capture_note` only *proposes* a draft for your approval.

## Manage MCP tokens

```bash title="Token management from the terminal"
breno mcp token create --name "CI export" --scopes read,export
breno mcp token list
breno mcp token revoke <token-id>
```

`create` prints the token value exactly once — only a hash is stored
server-side. These commands need a workspace session, because the API keeps
token management session-only: pass `--email` and pipe the password in with
`--password-stdin`, or `--session-token`. The CLI uses it for that one command
and stores nothing.

## Bridge an stdio MCP client

Run a local MCP server over **stdio** that forwards every request to your
Breno endpoint with your token, for clients that can launch a program but
cannot connect to a remote server:

| Setting | Flag | Environment variable |
|---|---|---|
| Token | `--token` | `BRENO_MCP_TOKEN` |
| Endpoint | `--url` | `BRENO_MCP_URL` |

The token must start with `sirmx_mcp_`; the command refuses anything else. The
endpoint defaults to your profile's API address followed by `/mcp/external`.

```json title="A stdio client's server entry"
{
  "mcpServers": {
    "breno": {
      "command": "breno",
      "args": ["serve", "mcp"],
      "env": { "BRENO_MCP_TOKEN": "sirmx_mcp_…" }
    }
  }
}
```

Restart the client. The ten tools appear as they would over the remote
endpoint. See [MCP server](/docs/connect-ai/mcp-server).

## Good to know

- The bridge adds nothing: your token's scopes and access are exactly what
  they are on the remote endpoint.
- Revoke the token in **Connect AI** or with `breno mcp token revoke` and the
  bridge stops working at once.
- Logs go to standard error, so they never mix with the protocol stream.
- `breno update` checks GitHub for a published release and says so plainly;
  with no releases published it reports exactly that.
- Some commands (`analyze`, `ingest`, `sync`, …) are honest preview stubs
  behind `--preview` — they print what they are rather than pretending to run.
