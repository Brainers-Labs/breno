# Connecting an MCP Client (e.g. Claude Desktop)

BrainersOS exposes a Model Context Protocol server over two transports:

- **stdio** — for desktop clients that launch a subprocess (Claude Desktop).
- **SSE** — for network clients (`GET /api/v1/mcp/sse`), authenticated and
  tenant-scoped like the rest of the API.

## Protocol

JSON-RPC 2.0. Supported methods: `initialize`, `tools/list`, `tools/call`,
`prompts/list`, `prompts/get`, `resources/list`, `resources/read`. Standard
error codes are returned (`-32601` method not found, `-32602` invalid params).
The wire contract is locked by the conformance suite in
`apps/api/internal/interfaces/mcp/server/conformance_test.go`, which runs in
CI on every push.

Every method except `initialize` requires an authenticated session bound to an
organization (see the tenant-isolation tests) — a client must complete auth
before calling tools.

## Claude Desktop configuration (stdio)

Add to `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "brainers": {
      "command": "brainers",
      "args": ["mcp", "serve", "--stdio"]
    }
  }
}
```

The CLI forwards the authenticated session (from `brainers login`) into the
MCP session so tool calls are org-scoped.

## Verifying a connection

`brainers mcp diagnose` performs the `initialize` handshake and lists tools,
printing the negotiated protocol version and advertised capabilities — the
same handshake the conformance suite asserts.

> Live-client validation: the conformance suite covers the protocol contract
> deterministically in CI. An end-to-end check against a running Claude
> Desktop build is part of the release checklist, not CI, because it requires
> the desktop app.
