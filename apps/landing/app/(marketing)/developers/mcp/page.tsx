import type { Metadata } from "next";

import { CodeBlock } from "@/components/developers/CodeBlock";
import DocPage, { type DocSection } from "@/components/marketing/doc-page";
import "@/components/developers/dev.css";

export const metadata: Metadata = {
  title: "MCP server",
  description:
    "Breno's Model Context Protocol server: the endpoint, how to authenticate, the nine tools and what each returns, documents as resources, and what has and has not been tested against real clients.",
};

const SECTIONS: DocSection[] = [
  { id: "endpoint", title: "Endpoint and protocol" },
  { id: "auth", title: "Authentication" },
  { id: "tools", title: "Tools" },
  { id: "resources", title: "Resources" },
  { id: "clients", title: "Connecting a client" },
  { id: "status", title: "What has been tested" },
];

const TOOLS: [string, string, string][] = [
  ["search", "read", "Hybrid keyword and semantic retrieval over documents, notes, links, meetings and synced sources. Results are ranked, one per item, with the best-matching passage. No answer is generated and no coins are spent."],
  ["fetch", "read", "Read one item in full by id. Returns its text, url and metadata, including provenance (source, author, dates). When metadata.truncated is true, call again with offset set to metadata.next_offset."],
  ["list_documents", "read", "List items newest first, filtered by source, space or date, with paging (page size 1 to 100)."],
  ["read_document", "read", "Read an item by document id: its summary, when there is one, and its extracted content. Prefer fetch."],
  ["list_sources", "read", "List connected sources with sync state, last sync, last error, consecutive failures and how many of each source's items this token can read."],
  ["ask_knowledge", "ask", "Ask a question in natural language and get an answer with confidence and citations. Spends workspace coins, so use search and fetch for plain lookups."],
  ["export_knowledge", "export", "Export what this token can read in the portable v2 format. Small sets come back inline with their text; large sets return an export job to poll. Audit-logged."],
  ["capture_note", "write", "Save a note (Markdown or plain text), owned by the token's owner. Reports duplicate=true, and returns the existing item, when identical content was already saved."],
  ["capture_url", "write", "Save a web page, video or file link; Breno fetches and reads it in the background. Reports duplicates the same way."],
];

/**
 * `/developers/mcp`. Every fact here is read from the server's code
 * (apps/api/internal/interfaces/mcp) and from docs/mvp/feature-inventory-and-
 * milestones.md (M4), including its caveats, which are stated on this page rather
 * than left out: the OAuth connector flow is built and tested with scripted
 * clients, and has not yet been exercised against the live Claude.ai or ChatGPT.
 */
export default function McpPage() {
  return (
    <DocPage
      label="Developers"
      title={["The Breno", "MCP server."]}
      lede="Use what Breno keeps from any client that speaks the Model Context Protocol: search it, read it, ask it, capture into it and export it, all under the same access rule as the app."
      sections={SECTIONS}
      wide
    >
      <h2 id="endpoint">Endpoint and protocol</h2>
      <p>
        The server is Streamable HTTP, at <code>/mcp</code> on your Breno host. It speaks protocol
        version <code>2025-06-18</code> and negotiates <code>2025-03-26</code> and{" "}
        <code>2024-11-05</code>. Sessions are identified by a signed <code>Mcp-Session-Id</code>, so
        any replica can serve them, and a client ends a session with <code>DELETE</code>. Replies are
        JSON or server-sent events, tool failures come back as results with <code>isError</code>,
        and the <code>Origin</code> header is checked against an allow-list.
      </p>

      <h2 id="auth">Authentication</h2>
      <p>
        Send a personal token as a bearer token. Create one in <strong>Settings, then Connect
        AI</strong>; it starts with <code>sirmx_mcp_</code>, is shown once, and carries the scopes
        you choose (<code>read</code>, <code>ask</code>, <code>export</code>, <code>write</code>).
        It sees exactly what you can see and stops at once when revoked, expired, or when you leave
        the workspace. A request without a valid token gets <code>401</code> with a{" "}
        <code>WWW-Authenticate</code> header pointing at the resource metadata.
      </p>
      <p>
        For clients that add a server by URL, the server also supports OAuth 2.1 with dynamic client
        registration. Tokens it issues work on MCP only, and the REST API refuses them.
      </p>

      <h2 id="tools">Tools</h2>
      <p>
        Nine tools, all under the shared read rule: a confidential item is invisible to a token
        without the grant, and nothing here decides access with a model.
      </p>
      <div className="dv-scroll">
        <table>
          <thead><tr><th>Tool</th><th>Scope</th><th>What it does</th></tr></thead>
          <tbody>
            {TOOLS.map(([name, scope, desc]) => (
              <tr key={name}><td><code>{name}</code></td><td><code>{scope}</code></td><td>{desc}</td></tr>
            ))}
          </tbody>
        </table>
      </div>
      <p>
        Viewers cannot capture. Capture and export calls are written to the workspace audit log with
        the token&rsquo;s id.
      </p>

      <h2 id="resources">Resources</h2>
      <p>
        Items are also exposed as resources at <code>breno://document/{"{id}"}</code>, as Markdown, so
        a client that browses resources can read them without calling a tool.
      </p>

      <h2 id="clients">Connecting a client</h2>
      <p>
        Most clients take a server URL and an <code>Authorization</code> header; the exact file and
        field names differ from client to client, so follow your client&rsquo;s own instructions and
        give it these two values:
      </p>
      <CodeBlock
        lang="json"
        label="The shape, not any one client's file"
        code={`{
  "url": "https://<your-breno-host>/mcp",
  "headers": { "Authorization": "Bearer sirmx_mcp_…" }
}`}
      />
      <p>
        A client that only speaks stdio can use the CLI (<code>apps/cli</code>), whose{" "}
        <code>serve mcp</code> command bridges stdio to the endpoint with a scoped token.
      </p>

      <h2 id="status">What has been tested</h2>
      <div className="dv-note">
        <b>Be exact about this.</b> The endpoint is covered by scripted-client tests for each scope
        and by a live session (discovery, initialize, <code>capture_note</code>, <code>search</code>,{" "}
        <code>fetch</code>, end session). The OAuth flow for adding Breno to Claude.ai and ChatGPT by
        URL is built and tested the same way, but <strong>has not yet been exercised against the live
        services</strong>, which needs a public HTTPS deployment. The MCP Inspector has not been run
        against it, and redirects with a custom scheme (such as <code>cursor://</code>) are not
        accepted. Until those are done, treat the bearer-token route as the supported one.
      </div>
    </DocPage>
  );
}
