# ADR-017: Governed MCP gateway for the long tail of tools

- Status: Accepted (2026-09-28)
- Related: [ADR-013](adr-013-governed-agents-and-approvals.md) (policy and approvals), [ADR-015](adr-015-adopt-nango.md) (Nango), Master Documentation 09 §2 and §4

## Context

Core tools (Slack, Gmail, Calendar, GitHub, Jira) are Breno actions executed through Nango's proxy (ADR-015). The long tail of 1,000+ apps can't be hand-mapped the same way. Many vendors now publish remote MCP servers (Streamable HTTP) that describe their own tools.

The docs set the rules. MCP is the interoperability boundary behind a Tool Broker (09 §2), and Breno must "not expose every tool automatically" (09 §4). Consequential steps stay governed: registered risk → policy → approvals → audit (08, ADR-013).

MCP adds risks beyond our own tools:
- **Tool poisoning:** a description carries instructions aimed at the model.
- **Rug pulls:** a tool changes after it was approved.
- **SSRF:** the server URL points at internal services.
- **Token leakage.**

## Decision

1. **A workspace registers remote MCP servers** (`/integrations/mcp`, owners and admins).
   - Transport is Streamable HTTP (protocol 2025-06-18), https only.
   - Private, loopback, link-local and CGNAT addresses are refused. The check runs on the resolved address at connect time, so DNS tricks and redirects can't get around it.
   - `MCP_ALLOW_PRIVATE_NETWORKS=true` lifts this for local development only; it is ignored when `APP_ENV=production`.
2. **Sign-in reuses Nango.**
   - A server is either public, or signed in with one of the workspace's Nango connections. Its token is fetched per call and never stored or logged by Breno.
   - No second credential store.
3. **Discovery never enables anything.**
   - Tools are stored disabled at *high* risk.
   - An owner or admin reviews each tool (description, input schema, the server's own hints) and enables it with a risk level. This is the per-workspace extension of the risk registry.
   - Server annotations (`readOnlyHint`, …) are shown as the server's claims. They never lower risk automatically.
4. **Reviews pin the definition.**
   - Enabling records a hash of the tool's description, schema and annotations.
   - When a refresh finds a different definition, the tool is disabled and flagged "changed since review" until someone reviews it again. A database CHECK makes an enabled-but-unreviewed tool impossible.
   - Tools the server drops are marked removed.
5. **One governed path.**
   - An enabled tool is the action `mcp:<server slug>/<tool>` with the tool's arguments as payload.
   - It goes through the same `actionpolicy.Decide` → approvals → audit as every action. Execution re-checks that the tool is still enabled, so disabling it stops approved-but-unrun calls.
   - Tool errors (`isError`) are failures, never success.
6. **Agents get MCP tools only by grant.**
   - Custom agents can be granted enabled tools. Grants to tools that aren't enabled are refused, and policy re-checks at every proposal.
   - The agent sees each granted tool's description and schema, framed as data about the tool with instructions to ignore any instructions inside it.

## Consequences

- Any vendor with a remote MCP server works without Breno code: register it, review its tools, grant them.
- Reviewing is a real admin task. For large servers, a later step can add bulk review and suggested risks from the tool's verbs, applied only when a person confirms.
- Each call opens a short MCP session (initialize, call, close). That's simple and stateless; session reuse can come later if latency matters.
- Out of scope for now:
  - stdio/local servers, which never run inside Breno
  - MCP resources and prompts
  - OAuth dynamic client registration for servers Nango doesn't cover
  - reading tool results into memory
