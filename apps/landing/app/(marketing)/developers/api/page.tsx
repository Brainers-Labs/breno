import type { Metadata } from "next";

import { CodeBlock } from "@/components/developers/CodeBlock";
import DocPage, { type DocSection } from "@/components/marketing/doc-page";
import "@/components/developers/dev.css";

export const metadata: Metadata = {
  title: "REST API",
  description:
    "The Breno public API: get a personal token, the seventeen operations and their scopes, curl, TypeScript and Go examples, rate limits and the error envelope.",
};

const SECTIONS: DocSection[] = [
  { id: "token", title: "Get a token" },
  { id: "scopes", title: "Scopes and operations" },
  { id: "examples", title: "Examples" },
  { id: "sdks", title: "SDKs" },
  { id: "limits", title: "Rate limits" },
  { id: "errors", title: "Errors" },
  { id: "contract", title: "Keeping the contract honest" },
];

const OPS: [string, string, string][] = [
  ["read", "List documents (filters, paging)", "GET /api/v1/documents"],
  ["read", "List documents as cards, with summaries", "GET /api/v1/documents/cards"],
  ["read", "Get a document", "GET /api/v1/documents/{id}"],
  ["read", "Full extracted text", "GET /api/v1/documents/{id}/text"],
  ["read", "Note content", "GET /api/v1/documents/{id}/content"],
  ["read", "Search passages (no generation)", "POST /api/v1/search/query"],
  ["read", "List native connectors", "GET /api/v1/connectors"],
  ["read", "List connected sources with sync status", "GET /api/v1/integrations/connections"],
  ["ask", "Grounded answer with citations", "POST /api/v1/search/ask"],
  ["ask", "Streamed answer (server-sent events)", "GET /api/v1/search/ask/stream"],
  ["export", "JSON bundle", "POST /api/v1/knowledge/export"],
  ["export", "ZIP of Markdown files", "POST /api/v1/knowledge/export/zip"],
  ["export", "Start an asynchronous export", "POST /api/v1/knowledge/exports"],
  ["export", "Download a finished export archive", "GET /api/v1/knowledge/exports/{id}/download"],
  ["write", "Upload a file", "POST /api/v1/documents/upload"],
  ["write", "Capture a link", "POST /api/v1/documents/capture"],
  ["write", "Edit one of your own notes", "PATCH /api/v1/documents/{id}/content"],
];

const ERRORS: [string, string, string][] = [
  ["400", "INVALID_FILTER, INVALID_BODY, …", "Bad request"],
  ["401", "INVALID_TOKEN", "Unknown, expired or revoked token, or you lost access to the workspace"],
  ["401", "TOKEN_AUDIENCE_MISMATCH", "An OAuth connector token used on the REST API"],
  ["403", "INSUFFICIENT_SCOPE", "The token lacks the scope (details.required_scope)"],
  ["403", "SESSION_REQUIRED", "The endpoint is not part of the public API"],
  ["403", "TOKEN_OWN_NOTES_ONLY", "A token can edit only notes its owner created"],
  ["403", "READ_ONLY_ROLE", "Viewers cannot make changes"],
  ["404", "NOT_FOUND", "No such item, or one you cannot read"],
  ["422", "SOURCE_UNSUPPORTED", "A link Breno cannot read; nothing was saved"],
  ["429", "RATE_LIMIT_EXCEEDED", "Slow down; retry after the Retry-After header"],
];

/**
 * `/developers/api`: docs/api/README.md for the web. The tables are the README's
 * tables; the examples are its examples. A test in the repository
 * (internal/apidocs/public_api_test.go) fails if the real router and spec drift
 * from that file, so this page is only as stale as that README.
 */
export default function ApiPage() {
  return (
    <DocPage
      label="Developers"
      title={["The Breno", "REST API."]}
      lede="The public API lets your own scripts and tools take knowledge out of Breno and put it back in, with the same access rules as the app."
      sections={SECTIONS}
      wide
    >
      <h2 id="token">Get a token</h2>
      <ol>
        <li>In Breno, open <strong>Settings, then Connect AI</strong>.</li>
        <li>Create a token, give it a name and choose its scopes and expiry.</li>
        <li>Copy it. It starts with <code>sirmx_mcp_</code> and is shown only once.</li>
      </ol>
      <p>The same token works on the MCP endpoint and on the REST API. Send it as:</p>
      <CodeBlock lang="http" code={`Authorization: Bearer sirmx_mcp_…`} />
      <p>
        A token belongs to you in one workspace. It sees exactly what you can see: spaces you
        belong to, sensitivity labels you are cleared for, and your own private items. It stops
        working at once when you revoke it, it expires, you leave the workspace, your account is
        erased, or the workspace is deleted.
      </p>
      <p>
        Tokens issued to an OAuth connector (Claude.ai, ChatGPT) work only on the MCP endpoint; the
        REST API answers <code>401 TOKEN_AUDIENCE_MISMATCH</code>.
      </p>

      <h2 id="scopes">Scopes and operations</h2>
      <div className="dv-scroll">
        <table>
          <thead><tr><th>Scope</th><th>Operation</th><th>Route</th></tr></thead>
          <tbody>
            {OPS.map(([scope, op, route]) => (
              <tr key={route}><td><code>{scope}</code></td><td>{op}</td><td><code>{route}</code></td></tr>
            ))}
          </tbody>
        </table>
      </div>
      <p>
        Every other endpoint (deleting, sharing, members, settings, token management, connecting
        sources, and so on) refuses tokens with <code>403 SESSION_REQUIRED</code>, so a leaked token
        can never administer your workspace. Viewers cannot write with a token either.
      </p>
      <p>
        <code>GET /documents</code> filters: <code>source_type</code>, <code>status</code>,{" "}
        <code>space_id</code>, <code>tag</code>, <code>owner</code> (a user id or <code>me</code>),{" "}
        <code>q</code> (title contains), <code>updated_since</code> (RFC 3339), plus{" "}
        <code>limit</code> (max 200) and <code>offset</code>.
      </p>

      <h2 id="examples">Examples</h2>
      <CodeBlock
        lang="bash"
        label="curl"
        code={`export BRENO=https://<your-breno-host>/api/v1
export TOKEN=sirmx_mcp_…

# List your notes changed this week
curl -s -H "Authorization: Bearer $TOKEN" \\
  "$BRENO/documents?source_type=note&updated_since=2026-10-01T00:00:00Z&limit=50"

# Search without generating an answer
curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \\
  -d '{"query":"data retention policy"}' "$BRENO/search/query"

# Ask (scope ask)
curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \\
  -d '{"question":"What did we decide about the Q3 launch?"}' "$BRENO/search/ask"

# Export everything you can read as Markdown (scope export)
curl -s -X POST -H "Authorization: Bearer $TOKEN" -o breno-export.zip "$BRENO/knowledge/export/zip"

# Add knowledge (scope write)
curl -s -H "Authorization: Bearer $TOKEN" -F file=@report.pdf "$BRENO/documents/upload"
curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \\
  -d '{"url":"https://example.com/article"}' "$BRENO/documents/capture"`}
      />

      <h2 id="sdks">SDKs</h2>
      <p>
        Both SDKs are in the repository, cover the public API, and are tested against the spec&rsquo;s
        schemas: <code>packages/sdk-ts</code> and <code>packages/sdk-go</code>. The CLI
        (<code>apps/cli</code>) can bridge the MCP endpoint over stdio with a scoped token.
      </p>
      <CodeBlock
        lang="ts"
        label="TypeScript"
        code={`import { BrenoClient, RateLimitError } from '@brainers/sdk-ts';

const breno = new BrenoClient({ baseUrl: 'https://<your-breno-host>', token: process.env.BRENO_TOKEN! });

for await (const doc of breno.iterateDocuments({ owner: 'me' })) console.log(doc.title);
const answer = await breno.ask('What is our refund policy?');
answer.evidence.forEach((c) => console.log(c.source?.url ?? c.document_id));
await breno.captureNote('Standup 8 Oct', '- shipped the REST API');`}
      />
      <CodeBlock
        lang="go"
        label="Go"
        code={`c := client.NewClient(client.Config{BaseURL: "https://<your-breno-host>", Token: os.Getenv("BRENO_TOKEN")})
it := c.Documents(client.ListOptions{SourceType: "note"})
for it.Next(ctx) {
	fmt.Println(it.Document().Title)
}
bundle, err := c.Export(ctx)`}
      />

      <h2 id="limits">Rate limits</h2>
      <ul>
        <li>120 requests per minute per token, and 300 per minute per IP address for token traffic.</li>
        <li>The workspace&rsquo;s normal per-user limits also apply.</li>
        <li>Over the limit you get <code>429 RATE_LIMIT_EXCEEDED</code> with a <code>Retry-After</code> header, in seconds.</li>
      </ul>

      <h2 id="errors">Errors</h2>
      <p>Every error uses one envelope:</p>
      <CodeBlock
        lang="json"
        code={`{ "success": false, "error": { "code": "INSUFFICIENT_SCOPE", "message": "This token lacks the 'export' scope", "details": { "required_scope": "export" } } }`}
      />
      <div className="dv-scroll">
        <table>
          <thead><tr><th>Status</th><th>Code</th><th>Meaning</th></tr></thead>
          <tbody>
            {ERRORS.map(([status, code, meaning]) => (
              <tr key={status + code}><td>{status}</td><td><code>{code}</code></td><td>{meaning}</td></tr>
            ))}
          </tbody>
        </table>
      </div>

      <h2 id="contract">Keeping the contract honest</h2>
      <ul>
        <li>
          A test fails if the token allowlist, the router and the spec&rsquo;s public operations
          disagree, in either direction and including scopes, or if a public schema&rsquo;s fields
          differ from what the server writes.
        </li>
        <li>Both SDKs test their models against the spec&rsquo;s schemas.</li>
      </ul>
    </DocPage>
  );
}
