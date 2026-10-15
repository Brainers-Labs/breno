import type { Metadata } from "next";

import { CodeBlock, CodeTabs } from "@/components/developers/CodeBlock";
import { DevRail } from "@/components/developers/DevRail";
import { APP_URL } from "@/lib/site";
import "@/components/developers/dev.css";

export const metadata: Metadata = {
  title: "Developers",
  description:
    "Build on what Breno keeps: a REST API with personal tokens and scopes, an MCP server, Go and TypeScript SDKs, a CLI, and an export format documented member by member.",
};

/**
 * `/developers`: the hub, written the way a developer reads documentation: a first
 * call you can copy, then each surface with its own sample. Everything here is taken
 * from the published API and MCP documentation (content/docs/api and connect-ai) and
 * the OpenAPI contract; the detail pages are linked at the end. The contents rail and
 * the headings are written from the one SECTIONS list, so they cannot drift.
 */

const SECTIONS = [
  { id: "quick-start", title: "Quick start" },
  { id: "authentication", title: "Authentication" },
  { id: "search", title: "Search" },
  { id: "ask", title: "Ask" },
  { id: "write", title: "Capture and edit" },
  { id: "export", title: "Export" },
  { id: "mcp", title: "MCP server" },
  { id: "sdks", title: "SDKs and CLI" },
  { id: "errors", title: "Errors and limits" },
  { id: "reference", title: "Reference" },
];

const Arrow = () => (
  <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d="m6 3 5 5-5 5" />
  </svg>
);

const ASK_CURL = `export BRENO=https://<your-breno-host>/api/v1   # your instance
export TOKEN=sirmx_mcp_…                        # from Connect AI

curl -s -H "Authorization: Bearer $TOKEN" \\
  -H 'Content-Type: application/json' \\
  -d '{"question":"What did we decide about the Q3 launch?"}' \\
  "$BRENO/search/ask"`;

const ASK_TS = `import { BrenoClient } from '@brainers/sdk-ts';

const breno = new BrenoClient({
  baseUrl: 'https://<your-breno-host>',
  token: process.env.BRENO_TOKEN!,
});

const answer = await breno.ask('What did we decide about the Q3 launch?');
console.log(answer.answer);
answer.evidence.forEach((c) => console.log(c.title, c.source?.url));`;

const ASK_GO = `c := client.NewClient(client.Config{
	BaseURL: "https://<your-breno-host>",
	Token:   os.Getenv("BRENO_TOKEN"),
})

it := c.Documents(client.ListOptions{SourceType: "note"})
for it.Next(ctx) {
	fmt.Println(it.Document().Title)
}`;

export default function DevelopersPage() {
  return (
    <div className="dev">
      <div className="dev-wrap">
        <header className="dev-hero">
          <div>
            <p className="dev-eyebrow">Developers</p>
            <h1>
              Build on <span>what Breno keeps.</span>
            </h1>
            <p className="dev-lede">
              Your knowledge stays with you, and so does the way in: the same access rules as the app, one token for the API and
              for MCP, and an export you can read without us.
            </p>
            <div className="dev-cta">
              <a className="dev-btn dev-btn--primary" href={`${APP_URL}/connect-ai`}>
                Create a token <Arrow />
              </a>
              <a className="dev-btn dev-btn--ghost" href="/docs/api/overview">
                API reference
              </a>
            </div>
            <ul className="dev-facts">
              <li>REST and MCP</li>
              <li>Go and TypeScript</li>
              <li>Scoped, revocable tokens</li>
            </ul>
          </div>
          <CodeTabs
            title="Ask a question"
            tabs={[
              { label: "curl", lang: "bash", code: ASK_CURL },
              { label: "TypeScript", lang: "ts", code: ASK_TS },
              { label: "Go", lang: "go", code: ASK_GO },
            ]}
          />
        </header>

        <div className="dev-body">
          <DevRail items={SECTIONS} />

          <div className="dev-main">
            <section className="dev-sec" id="quick-start">
              <h2>Quick start</h2>
              <p>Three steps from nothing to a first answer. A token belongs to you in one workspace and sees exactly what you can see.</p>
              <ol className="dev-steps">
                <li>
                  <b>Create a token.</b> In Breno open <b>Connect AI</b>, name the token, choose its scopes and expiry, and copy it. It
                  starts with <code>sirmx_mcp_</code> and is shown once.
                </li>
                <li>
                  <b>Send it as a bearer token.</b> The same token works on the REST API and on the MCP endpoint. Revoke it and it stops
                  at once.
                </li>
                <li>
                  <b>Search, then ask.</b> Search returns passages and calls no model. Ask returns an answer with citations.
                </li>
              </ol>
              <CodeBlock
                lang="bash"
                label="Search, then ask"
                code={`export BRENO=https://<your-breno-host>/api/v1
export TOKEN=sirmx_mcp_…

# Search without generating an answer (scope: read)
curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \\
  -d '{"query":"data retention policy"}' "$BRENO/search/query"

# Ask, with citations (scope: ask)
curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \\
  -d '{"question":"What did we decide about the Q3 launch?"}' "$BRENO/search/ask"`}
              />
            </section>

            <section className="dev-sec" id="authentication">
              <h2>Authentication</h2>
              <p>
                Every request carries a personal token as a bearer token. A token has one or more scopes, chosen when it is created, and
                a call outside them returns <code>403 INSUFFICIENT_SCOPE</code>.
              </p>
              <CodeBlock lang="http" label="Every request" code={`Authorization: Bearer sirmx_mcp_…`} />
              <div className="dv-scroll">
                <table>
                  <thead>
                    <tr><th>Scope</th><th>Allows</th></tr>
                  </thead>
                  <tbody>
                    <tr><td><code>read</code></td><td>Listing and reading items, passage search, listing connectors and connected sources.</td></tr>
                    <tr><td><code>ask</code></td><td>Answers with citations, including the streamed form. These spend coins.</td></tr>
                    <tr><td><code>export</code></td><td>JSON and ZIP exports, and asynchronous export jobs and their download.</td></tr>
                    <tr><td><code>write</code></td><td>Upload, link capture, and editing notes the token&rsquo;s owner created.</td></tr>
                  </tbody>
                </table>
              </div>
              <p style={{ marginTop: 14 }}>
                Everything else (deleting, sharing, members, settings, token management) refuses a token with{" "}
                <code>403 SESSION_REQUIRED</code>, so a leaked token cannot administer your workspace.
              </p>
            </section>

            <section className="dev-sec" id="search">
              <h2>Search</h2>
              <p>
                <code>POST /search/query</code> returns ranked passages and calls no model, so it costs no coins. Filters narrow retrieval
                before ranking, so you get the best passages within the filter.
              </p>
              <CodeBlock
                lang="json"
                label="POST /search/query"
                code={`{
  "query": "data retention policy",
  "filters": {
    "source_providers": ["notion"],
    "date_from": "2026-01-01"
  }
}`}
              />
              <div className="dv-scroll">
                <table>
                  <thead>
                    <tr><th>Filter</th><th>Meaning</th></tr>
                  </thead>
                  <tbody>
                    <tr><td><code>space_ids</code></td><td>Only items in these spaces.</td></tr>
                    <tr><td><code>source_providers</code></td><td>Only items synced from these providers, such as <code>slack</code>, <code>google_drive</code>, <code>notion</code>, <code>github</code>.</td></tr>
                    <tr><td><code>source_types</code></td><td><code>upload</code>, <code>note</code>, <code>link</code>, <code>meeting</code>, <code>voice</code>, <code>photo</code>, <code>import</code>, <code>connector</code>.</td></tr>
                    <tr><td><code>tags</code>, <code>owner_ids</code></td><td>Items carrying every tag, or saved by these users.</td></tr>
                    <tr><td><code>visibility</code></td><td><code>workspace</code> or <code>private</code>.</td></tr>
                    <tr><td><code>date_from</code>, <code>date_to</code></td><td>Items changed in this range.</td></tr>
                  </tbody>
                </table>
              </div>
            </section>

            <section className="dev-sec" id="ask">
              <h2>Ask</h2>
              <p>
                <code>POST /search/ask</code> answers from your own material, with numbered citations. When the evidence is not there,{" "}
                <code>insufficient_evidence</code> is true and the answer says so. Asking spends coins; a workspace with none returns{" "}
                <code>402</code>.
              </p>
              <CodeBlock
                lang="bash"
                label="Ask, then read the sources"
                code={`curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \\
  -d '{"question":"What is our refund policy?"}' "$BRENO/search/ask" \\
  | jq '.data | {answer, confidence, sources: [.evidence[] | {title, url: .source.url}]}'`}
              />
              <div className="dv-scroll">
                <table>
                  <thead>
                    <tr><th>Answer field</th><th>Meaning</th></tr>
                  </thead>
                  <tbody>
                    <tr><td><code>answer</code></td><td>The text, with numbered markers.</td></tr>
                    <tr><td><code>evidence</code></td><td>The cited passages, each with its item and provenance.</td></tr>
                    <tr><td><code>confidence</code></td><td>How strongly the evidence supports the answer.</td></tr>
                    <tr><td><code>insufficient_evidence</code></td><td>True when the knowledge did not support an answer.</td></tr>
                    <tr><td><code>suggestions</code></td><td>Follow-up questions.</td></tr>
                  </tbody>
                </table>
              </div>
              <p style={{ marginTop: 14 }}>
                <code>GET /search/ask/stream</code> returns the same answer as server-sent events: <code>chunk</code> events as it is
                written, then one <code>done</code> event.
              </p>
            </section>

            <section className="dev-sec" id="write">
              <h2>Capture and edit</h2>
              <p>
                These need the <code>write</code> scope; each is recorded in the audit log with the token&rsquo;s id. Send an{" "}
                <code>Idempotency-Key</code> on upload and capture, so a retry after a timeout cannot create two items.
              </p>
              <CodeTabs
                title="Write"
                tabs={[
                  {
                    label: "Capture a link",
                    lang: "bash",
                    code: `curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \\
  -H "Idempotency-Key: $(uuidgen)" \\
  -d '{"url":"https://example.com/article","visibility":"workspace"}' \\
  "$BRENO/documents/capture"`,
                  },
                  {
                    label: "Upload a file",
                    lang: "bash",
                    code: `curl -s -H "Authorization: Bearer $TOKEN" -H "Idempotency-Key: $(uuidgen)" \\
  -F file=@report.pdf "$BRENO/documents/upload"`,
                  },
                  {
                    label: "Edit a note",
                    lang: "bash",
                    code: `curl -s -X PATCH -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \\
  -d '{"plain_text":"Updated meeting notes…"}' "$BRENO/documents/$ID/content"`,
                  },
                ]}
              />
              <p>
                Capture returns <code>202</code> with a <code>document_id</code>, a <code>job_id</code> and <code>duplicate</code>: when
                it is true the link was already captured. With a token you can edit only notes your account created.
              </p>
            </section>

            <section className="dev-sec" id="export">
              <h2>Export</h2>
              <p>
                Your knowledge can always leave. Small sets come back at once; everything, or more than 500 items, runs as a background
                job you download when it finishes. The archive is Markdown, JSONL, the original files and checksums, and you can read it
                without Breno.
              </p>
              <CodeBlock
                lang="bash"
                label="Export as a ZIP"
                code={`# up to 500 items, synchronously (scope: export)
curl -s -X POST -H "Authorization: Bearer $TOKEN" -o breno-export.zip "$BRENO/knowledge/export/zip"`}
              />
              <p>
                The format is documented member by member in <a href="/developers/export-format">Export format</a>.
              </p>
            </section>

            <section className="dev-sec" id="mcp">
              <h2>MCP server</h2>
              <p>
                Any MCP client can search, read, ask, export and capture under the same access rule as the app. The server is Streamable
                HTTP at <code>/mcp</code> on your Breno host; give your client the URL and the token.
              </p>
              <CodeBlock
                lang="json"
                label="A remote MCP client's server entry"
                code={`{
  "url": "https://<your-breno-host>/mcp",
  "headers": { "Authorization": "Bearer sirmx_mcp_…" }
}`}
              />
              <p>A client that can only start a local program uses the CLI bridge instead:</p>
              <CodeBlock
                lang="json"
                label="A stdio client's server entry"
                code={`{
  "mcpServers": {
    "breno": {
      "command": "brainers",
      "args": ["serve", "mcp"],
      "env": { "BRENO_MCP_TOKEN": "sirmx_mcp_…" }
    }
  }
}`}
              />
              <h3>The nine tools</h3>
              <div className="dv-scroll">
                <table>
                  <thead>
                    <tr><th>Tool</th><th>Scope</th><th>What it does</th></tr>
                  </thead>
                  <tbody>
                    <tr><td><code>search</code></td><td><code>read</code></td><td>Ranked results, one per item, each with its best passage. No coins.</td></tr>
                    <tr><td><code>fetch</code></td><td><code>read</code></td><td>One item in full, with provenance.</td></tr>
                    <tr><td><code>list_documents</code></td><td><code>read</code></td><td>Items newest first, filtered and paged.</td></tr>
                    <tr><td><code>read_document</code></td><td><code>read</code></td><td>An item&rsquo;s summary and extracted content.</td></tr>
                    <tr><td><code>list_sources</code></td><td><code>read</code></td><td>Connected sources with sync state.</td></tr>
                    <tr><td><code>ask_knowledge</code></td><td><code>ask</code></td><td>An answer with confidence and citations. Spends coins.</td></tr>
                    <tr><td><code>export_knowledge</code></td><td><code>export</code></td><td>What this token can read, in the portable format.</td></tr>
                    <tr><td><code>capture_note</code></td><td><code>write</code></td><td>Saves a note, and reports duplicates.</td></tr>
                    <tr><td><code>capture_url</code></td><td><code>write</code></td><td>Saves a link, and Breno reads it in the background.</td></tr>
                  </tbody>
                </table>
              </div>
              <p style={{ marginTop: 14 }}>
                For a plain lookup use <code>search</code> then <code>fetch</code>: neither spends coins.
              </p>
            </section>

            <section className="dev-sec" id="sdks">
              <h2>SDKs and CLI</h2>
              <p>
                Go and TypeScript clients cover the public API, with paging helpers and typed errors. The CLI&rsquo;s <code>serve mcp</code>{" "}
                bridges stdio clients to your workspace. They live in the Breno repository and are not published to a package registry,
                so check the repository for how to add them to your project.
              </p>
              <CodeTabs
                title="SDK examples"
                tabs={[
                  {
                    label: "TypeScript",
                    lang: "ts",
                    code: `import { BrenoClient, RateLimitError } from '@brainers/sdk-ts';

const breno = new BrenoClient({
  baseUrl: 'https://<your-breno-host>',
  token: process.env.BRENO_TOKEN!,
});

for await (const doc of breno.iterateDocuments({ owner: 'me' })) console.log(doc.title);

await breno.captureNote('Standup 8 Oct', '- shipped the REST API');`,
                  },
                  {
                    label: "Go",
                    lang: "go",
                    code: `c := client.NewClient(client.Config{
	BaseURL: "https://<your-breno-host>",
	Token:   os.Getenv("BRENO_TOKEN"),
})

it := c.Documents(client.ListOptions{SourceType: "note"})
for it.Next(ctx) {
	fmt.Println(it.Document().Title)
}

bundle, err := c.Export(ctx)`,
                  },
                  {
                    label: "CLI",
                    lang: "bash",
                    code: `export BRENO_MCP_TOKEN=sirmx_mcp_…
brainers serve mcp`,
                  },
                ]}
              />
              <p>Without an SDK the API is plain HTTP and JSON, so any language works.</p>
            </section>

            <section className="dev-sec" id="errors">
              <h2>Errors and limits</h2>
              <p>
                Responses use one envelope: <code>{`{ "success": true, "data": … }`}</code> or{" "}
                <code>{`{ "success": false, "error": { "code", "message" } }`}</code>.
              </p>
              <div className="dv-scroll">
                <table>
                  <thead>
                    <tr><th>Status</th><th>Code</th><th>What to do</th></tr>
                  </thead>
                  <tbody>
                    <tr><td>401</td><td><code>INVALID_TOKEN</code></td><td>Unknown, expired or revoked. Create a new token.</td></tr>
                    <tr><td>402</td><td>none</td><td>Out of coins (ask). Top up, or use search, which is free.</td></tr>
                    <tr><td>403</td><td><code>INSUFFICIENT_SCOPE</code></td><td><code>details.required_scope</code> names the scope the token lacks.</td></tr>
                    <tr><td>403</td><td><code>SESSION_REQUIRED</code></td><td>Not part of the public API.</td></tr>
                    <tr><td>404</td><td><code>NOT_FOUND</code></td><td>No such item, or one you cannot read; the two look the same on purpose.</td></tr>
                    <tr><td>422</td><td><code>SOURCE_UNSUPPORTED</code></td><td>A link Breno cannot read. Nothing was saved.</td></tr>
                    <tr><td>429</td><td><code>RATE_LIMIT_EXCEEDED</code></td><td>Wait for <code>Retry-After</code> seconds.</td></tr>
                  </tbody>
                </table>
              </div>
              <p style={{ marginTop: 14 }}>
                Limits are <b>120 requests a minute per token</b> and <b>300 per IP address</b> for token traffic. Page instead of
                polling, back off on <code>429</code> and <code>5xx</code> with a little jitter, and prefer search to ask for lookups.
              </p>
              <CodeBlock lang="http" label="A rate-limited response" code={`HTTP/1.1 429 Too Many Requests\nRetry-After: 12`} />
            </section>

            <section className="dev-sec" id="reference">
              <h2>Reference</h2>
              <p>
                The full contract is the OpenAPI document, and a test fails if the router, the token allowlist and the spec disagree.
                Stuck on something? Use the <b>Ask Breno</b> button at the bottom right, or <a href="/contact">write to us</a>.
              </p>
              <ul className="dev-list">
                <li><a href="/docs/api/overview">API overview</a><span>Base URL, the seventeen operations, idempotency</span></li>
                <li><a href="/docs/api/authentication">Authentication</a><span>Tokens, scopes, how they end</span></li>
                <li><a href="/docs/api/search-and-ask">Search and ask</a><span>Filters, fields, streaming</span></li>
                <li><a href="/docs/api/errors">Errors</a><span>Every code and what it means</span></li>
                <li><a href="/docs/connect-ai/mcp-server">MCP server</a><span>Protocol, tools, resources</span></li>
                <li><a href="/developers/export-format">Export format</a><span>The archive, member by member</span></li>
                <li><a href="/docs">All documentation</a><span>Guides, concepts and reference</span></li>
              </ul>
            </section>
          </div>
        </div>
      </div>
    </div>
  );
}
