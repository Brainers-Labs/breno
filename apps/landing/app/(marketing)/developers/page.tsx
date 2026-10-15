import type { Metadata } from "next";

import { CodeBlock } from "@/components/developers/CodeBlock";
import DocPage from "@/components/marketing/doc-page";
import { CardFx } from "@/components/landing/CardFx";
import { APP_URL } from "@/lib/site";
import "@/components/marketing/about.css";
import "@/components/developers/dev.css";

export const metadata: Metadata = {
  title: "Developers",
  description:
    "Build on what Breno keeps: a REST API with personal tokens and scopes, an MCP server, Go and TypeScript SDKs, a CLI, and an export format documented member by member.",
};

const Arrow = () => (
  <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <path d="m6 3 5 5-5 5" />
  </svg>
);

/**
 * `/developers`: the hub. Everything here is taken from the repository's own
 * documentation (docs/api/README.md, docs/api/export-format.md) and the code it
 * describes, and links to the page that carries the detail. The quick start is
 * the three calls a new integration makes first.
 */
export default function DevelopersPage() {
  return (
    <DocPage
      label="Developers"
      title={["Build on", "what Breno keeps."]}
      lede="Your knowledge stays with you, and so does the way in: the same access rules as the app, one token for the API and for MCP, and an export you can read without us."
      wide="full"
    >
      <div className="ab">
        <CardFx />
        <h2 id="surfaces">Four ways in</h2>
        <div className="ab-grid ab-grid--4">
          <a className="ab-card dv-link" data-theme="dark" href="/developers/api">
            <span className="ab-tag">REST</span>
            <h3>REST API</h3>
            <p>Seventeen operations behind personal tokens, with scopes, rate limits and an audit trail.</p>
            <span className="dv-more">Read the reference <Arrow /></span>
          </a>
          <a className="ab-card dv-link" data-theme="dark" href="/developers/mcp">
            <span className="ab-tag">MCP</span>
            <h3>MCP server</h3>
            <p>A Streamable HTTP endpoint with search, fetch, ask, export and capture, under the same read rule.</p>
            <span className="dv-more">Connect a client <Arrow /></span>
          </a>
          <a className="ab-card dv-link" data-theme="dark" href="/developers/api#sdks">
            <span className="ab-tag">SDKs and CLI</span>
            <h3>Go and TypeScript</h3>
            <p>Typed clients for the public API, and a CLI that bridges MCP over stdio with a scoped token.</p>
            <span className="dv-more">See the examples <Arrow /></span>
          </a>
          <a className="ab-card dv-link" data-theme="light" href="/developers/export-format">
            <span className="ab-tag">Format</span>
            <h3>Export format</h3>
            <p>The archive Breno writes and reads: Markdown, JSONL, original files and checksums.</p>
            <span className="dv-more">Read the format <Arrow /></span>
          </a>
        </div>

        <h2 id="quick-start">Quick start</h2>
        <p className="ab-intro">
          Three steps from nothing to a first answer. A token belongs to you in one workspace and
          sees exactly what you can see.
        </p>
        <div className="ab-grid ab-grid--3">
          <article className="ab-card" data-theme="dark">
            <span className="ab-num">01</span>
            <h3>Create a token</h3>
            <p>
              In Breno, open <b>Settings, then Connect AI</b>. Name the token, choose its scopes and
              expiry, and copy it: it starts with <code>sirmx_mcp_</code> and is shown once.
            </p>
          </article>
          <article className="ab-card" data-theme="dark">
            <span className="ab-num">02</span>
            <h3>Send it as a bearer token</h3>
            <p>
              The same token works on the REST API and on the MCP endpoint. Revoke it and it stops
              at once.
            </p>
          </article>
          <article className="ab-card" data-theme="light">
            <span className="ab-num">03</span>
            <h3>Ask something</h3>
            <p>Search returns passages with no model involved. Ask returns an answer with citations.</p>
          </article>
        </div>
        <CodeBlock
          lang="bash"
          label="Search, then ask"
          code={`export BRENO=https://<your-breno-host>/api/v1   # the address of your instance
export TOKEN=sirmx_mcp_…

# Search without generating an answer (scope: read)
curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \\
  -d '{"query":"data retention policy"}' "$BRENO/search/query"

# Ask, with citations (scope: ask)
curl -s -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' \\
  -d '{"question":"What did we decide about the Q3 launch?"}' "$BRENO/search/ask"`}
        />

        <h2 id="rules">What holds everywhere</h2>
        <div className="ab-grid ab-grid--3">
          <article className="ab-card" data-theme="dark">
            <h3>One read rule</h3>
            <p>Tokens see only the spaces and sensitivity labels you can, plus your own private items. No model decides access.</p>
          </article>
          <article className="ab-card" data-theme="dark">
            <h3>Narrow by design</h3>
            <p>Anything outside the seventeen public operations refuses a token, so a leaked token cannot administer your workspace.</p>
          </article>
          <article className="ab-card" data-theme="light">
            <h3>Audited</h3>
            <p>Uploads, captures, note edits and exports made with a token are recorded in the workspace audit log with the token&rsquo;s id.</p>
          </article>
        </div>
        <p className="ab-intro" style={{ marginTop: 20 }}>
          The full contract is the OpenAPI document in the repository (<code>docs/openapi.yaml</code>),
          and a test fails if the router, the token allowlist and the spec disagree. Questions about
          using it go to the <a href="/contact">contact page</a>; the product is at{" "}
          <a href={APP_URL}>{APP_URL.replace(/^https?:\/\//, "")}</a>.
        </p>
      </div>
    </DocPage>
  );
}
