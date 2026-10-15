---
title: Connect a client
description: What to give an MCP client (a URL and a bearer token), the two ways to add Breno, and exactly what has and has not been tested against Claude.ai, ChatGPT and Cursor.
---

Most MCP clients need two things from you: the **server URL** and a **credential**. The file or screen where you enter them differs from client to client, so follow your client's own instructions and give it these.

## The two values

```json title="The shape, not any one client's file"
{
  "url": "https://<your-breno-host>/mcp",
  "headers": { "Authorization": "Bearer sirmx_mcp_…" }
}
```

Create the token in **Connect AI**. See [Tokens](/docs/connect-ai/tokens).

## Two ways to add Breno

### 1. With a token (supported)

Give the client the URL and the token as a bearer header, as above. This route works with any client that supports a remote MCP server with custom headers, and it is the one to use today.

### 2. By URL, with OAuth (built, not yet proven live)

Some tools let you add a connector by URL alone and sign in through your browser. Breno supports OAuth 2.1 with dynamic client registration for that.

> [!IMPORTANT]
> This flow is built and tested with scripted clients, but it has **not yet been exercised against live Claude.ai or ChatGPT**, which needs a public HTTPS deployment. The MCP Inspector has not been run against it, and redirect addresses with a custom scheme (such as `cursor://`) are not accepted. If a client's URL-based sign-in does not work, use the token route.

## Clients that only speak stdio

If your client can only start a local program, use the CLI bridge. See [CLI](/docs/connect-ai/cli).

## After you connect

Ask your tool something that needs your knowledge, for example "search Breno for our data retention policy". The tool calls `search` and `fetch`. If nothing comes back, see [Troubleshooting](/docs/help/troubleshooting).

## What you are granting

Whoever holds the token can do what its scopes allow, as you. Give a tool a token with only the scopes it needs, name it after the tool, and revoke it when you stop using it.
