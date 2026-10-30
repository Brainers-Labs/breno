---
title: MCP server
description: Breno's Model Context Protocol server: the endpoint, protocol versions, authentication, the ten tools and what each returns, documents as resources, and the prompts library.
---

The Breno MCP server lets any MCP client search, read, ask, export and capture into your workspace, under the same access rule as the app.

## Endpoint and protocol

The server is **Streamable HTTP**, at `/mcp` on your Breno host (also reachable at `/api/v1/mcp/external`). It speaks protocol version `2025-06-18` and negotiates `2025-03-26` and `2024-11-05`.

- Sessions are identified by a signed `Mcp-Session-Id`, so any replica can serve a session. A client ends a session with `DELETE`.
- Replies are JSON or server-sent events, and batching follows the protocol version.
- Tool failures come back as results with `isError`.
- The `Origin` header is checked against an allow-list.
- A request without a valid token gets `401` with a `WWW-Authenticate` header that points at the resource metadata.

## Authentication

Send a personal token as a bearer token. See [Tokens](/docs/connect-ai/tokens). Clients that add a server by URL can use OAuth 2.1 with dynamic client registration; the tokens that flow issues work on MCP only.

## Tools

Ten tools, all under the shared read rule.

| Tool | Scope | What it does |
|---|---|---|
| `search` | `read` | Hybrid keyword and semantic retrieval over documents, notes, links, meetings and synced sources. Returns ranked results, one per item, each with the best-matching passage. No answer is generated and no coins are spent. |
| `fetch` | `read` | Reads one item in full by id. Returns its text, address and metadata, including provenance (source, author, dates), and its AI `summary` when one exists. When `metadata.truncated` is true, call again with `offset` set to `metadata.next_offset`. |
| `list_documents` | `read` | Lists items newest first, filtered by source, space or date, with paging (page size 1 to 100). |
| `read_document` | `read` | Reads an item by document id: its summary, when there is one, and its extracted content. Prefer `fetch`. |
| `list_sources` | `read` | Lists connected sources with sync state, last sync, last error, consecutive failures and how many of each source's items this token can read. |
| `ask_knowledge` | `ask` | Answers a question with confidence and citations (`document_id`, `title`, `url`, `text`). Spends workspace coins. |
| `export_knowledge` | `export` | Exports what this token can read in the portable v2 format. Small sets are returned inline with their text; large sets return an export job to poll. Audit-logged. |
| `capture_note` | `write` | **Proposes** a note (Markdown or plain text) for the workspace's knowledge — it does not save anything. Returns `draft_id`, `status: "proposed"` and `expires_at` (24h). |
| `capture_confirm` | `write` | Saves a previously proposed note, after a person approved it. Returns the saved item (`id`, `status`, `duplicate`, `url`). Confirming an already-confirmed draft returns the saved item again; rejected or expired drafts are refused. |
| `capture_url` | `write` | Saves a web page, video or file link; Breno fetches and reads it in the background. Reports duplicates the same way as confirm. |

> [!IMPORTANT]
> Note capture is propose-then-approve. `capture_note` files a draft; show the
> user exactly what will be saved (title, content, visibility) and ask for a
> clear yes, then call `capture_confirm` with the `draft_id`. Nothing reaches
> the workspace's knowledge until that approval happens — in the chat, or from
> the workspace's approval inbox on the web. The same rule is written into the
> tool description; the server-side gate is what enforces it.

> [!TIP]
> For a plain lookup use `search` then `fetch`: neither spends coins. Use `ask_knowledge` when you want an answer written for you.

Viewers cannot capture. Capture and confirm calls are recorded in the audit log with the token's id.

## Resources

Items are also exposed as resources at `breno://document/{id}`, as Markdown, so a client that browses resources can read them without calling a tool.

## Prompts

Three prompts ship today, advertised by `prompts/list` and rendered by `prompts/get`. A prompt is instruction text only — it never reads tenant data itself, so the tools it names still enforce the token's scopes. Required arguments are enforced by the server (a missing one returns a `invalid params` error naming it).

| Prompt | Arguments (all optional) | What it renders |
|---|---|---|
| `propose-capture` | — | The propose-then-approve capture cadence: draft → `capture_note` (a 24h draft) → labelled preview to the user → `capture_confirm` only on a clear yes. |
| `work-briefing` | `since` (the reference point, in your words), `focus` (a topic) | A "what changed since I last asked" briefing built from `list_documents`, `search` and `fetch`, refusing to invent activity when the tools return nothing. |
| `digest-review` | `digest`, `findings` (quoted verbatim; if absent the reviewer reads them from the approvals inbox first) | A structured read of a pending digest approval for the human approver, with degraded steps flagged explicitly, not smoothed over. |

## Try it

```bash title="Initialize a session, then list the tools" 
curl -s https://<your-breno-host>/mcp \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"curl","version":"0"}}}'
```

The response carries an `Mcp-Session-Id` header; send it on later requests such as `tools/list`.

## For registries

`GET /.well-known/mcp` (no authentication, cached for 5 minutes) describes the
whole MCP surface in one document: the protocol versions the server actually
speaks, both endpoints (`/mcp` for OAuth connectors, `/api/v1/mcp/external`
for personal tokens), the authentication methods with their metadata URLs and
scopes, and the registered tool, prompt and resource names with read-only
hints. A registry — or any client — can check what Breno serves and how to
authenticate before attempting a connection. The document is assembled from
the server's live registry and configuration at request time, so it cannot
drift from what the server really offers.

Listing in the public MCP registry additionally requires the one-time
developer registration and submission check, with the deployment's public
origin: that step belongs to whoever operates the deployment (this
repository's server code needs no changes for it).

## What has been tested

The endpoint is covered by scripted-client tests for each scope (a read, ask,
export and write matrix) and by integration tests for the capture gate: a
propose saves nothing and files exactly one pending approval, a confirm
executes with the right ownership/visibility, repeats stay idempotent, web
rejection closes the draft, and viewers/read-only tokens are refused. The
prompts are covered by wire-shape tests (`prompts/list` shape, `prompts/get`
rendering, required-argument and no-session refusals) and by library tests for
their content. It has not been run through the MCP Inspector. See
[Connect a client](/docs/connect-ai/connect-a-client).
