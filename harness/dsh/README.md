# DSH harness integration

This directory is the seam between Breno and DeepSeek Harness (DSH). DSH is the
execution kernel; Breno is the control plane. Nothing here stores credentials.

## Vendoring status (2026-11-15)

The full DSH runtime **cannot be installed cleanly from public npm today**:
`@deepseek-ai/dsh-headless` depends on
`@deepseek-ai/dsh-code-runtime-worker`, which is not published (404). The
desktop installer bundles it; the public package graph does not.

That leaves three honest options:

1. **Use the installed DSH runtime** (the desktop app's `app.asar` +
   `app.asar.unpacked`) as the execution environment for the spike. This is what
   the patch below targets. It works on this machine but is not a portable
   build.
2. **Build a pinned runtime image** from the DSH desktop installer (Linux) or a
   checksummed runtime tarball, publish it to Breno's registry, and reference
   the image digest. The repo keeps the Dockerfile, profile and checksum, not
   the ~680 MB of binaries.
3. **Vendor the whole desktop app into git** — not recommended: 203 MB
   `app.asar` + 235 MB executable + 243 MB unpacked native modules,
   platform-specific, with an updater and DeepSeek branding.

The full runtime footprint measured on this machine: **~681 MB**. The `dsh`
npm package itself is small (76 KB), but its dependency graph is incomplete in
the public registry.

Until option 1 or 2 is chosen, `harness/dsh` contains only the profile patch
and the profiles; there is no buildable Dockerfile.

## Spike: call Breno's MCP server from DSH headless

1. Mint a read-scoped MCP token (the token is shown once, never commit it):

   ```powershell
   $login = Invoke-RestMethod -Uri http://127.0.0.1:8080/api/v1/auth/login `
     -Method Post -ContentType application/json `
     -Body (@{ email = 'admin@company-brain.dev'; password = 'password123' } | ConvertTo-Json)
   $tok = Invoke-RestMethod -Uri http://127.0.0.1:8080/api/v1/mcp/tokens `
     -Method Post -ContentType application/json `
     -Headers @{ Authorization = "Bearer $($login.data.access_token)" } `
     -Body (@{ name = 'dsh-spike'; scopes = @('read'); ttl_days = 1 } | ConvertTo-Json)
   $env:BRENO_MCP_TOKEN = $tok.data.token
   ```

2. Run DSH headless with the patch in this directory:

   ```powershell
   dsh --profile headless --patch harness/dsh/breno.patch.yml --json `
     "Use the breno MCP search tool to find documents about 'Breno'. Report the tool name and the result count. Do not guess."
   ```

3. Expected: the NDJSON event stream contains a tool call named
   `mcp__breno__search`, and the final answer cites the result. If the tool is
   absent, the MCP client did not connect; check the token, the URL and
   `failOnStartupError`.

## Patch

`breno.patch.yml` mounts `@deepseek-ai/dsh-mcp-client` against Breno's
streamable HTTP MCP endpoint. The Authorization header is read from
`BRENO_MCP_TOKEN`; the token must never be written to this file.

For a containerised session, replace `127.0.0.1` with the API host reachable
from the container (for example `host.docker.internal`) and use a per-session,
read/write-scoped token.

## What this proves, and what it does not

Proves: DSH can discover and call Breno MCP tools, and its events are
observable. Does not prove: approval bridging, event persistence, billing,
tenancy or multi-session isolation. Those are the next increments.
