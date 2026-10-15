import type { Metadata } from "next";

import { DocsSearch } from "@/components/docs/DocsSearch";
import { sectionsWithPages } from "@/lib/docs/content";
import { APP_URL } from "@/lib/site";

export const metadata: Metadata = {
  title: { absolute: "Breno documentation" },
  description:
    "Everything about Breno in one place: quickstart, step-by-step guides, how it works, the REST API and MCP server, reference, administration, and how your data is protected.",
};

const START = [
  { href: "/docs/get-started/quickstart", title: "Quickstart", text: "Create a workspace, put something in, ask it a question and check the source. About ten minutes." },
  { href: "/docs/get-started/core-concepts", title: "Core concepts", text: "Workspaces, items, sources, spaces, sensitivity, memory and tokens, in plain words." },
  { href: "/docs/connect-ai/overview", title: "Connect your AI tools", text: "Use what Breno keeps from Claude, ChatGPT, Cursor and your own scripts." },
  { href: "/docs/api/overview", title: "REST API", text: "Seventeen operations behind personal tokens, with scopes, limits and an audit trail." },
];

/** `/docs`: the front page. Every number and name here comes from the pages it links to. */
export default function DocsHome() {
  const sections = sectionsWithPages();
  const pages = sections.reduce((n, s) => n + s.items.length, 0);
  return (
    <main className="dx-home">
      <section className="dx-hero">
        <p className="dx-eyebrow">Documentation</p>
        <h1>How can we help you keep what you know?</h1>
        <p className="dx-hero__lede">
          {pages} pages on capturing, keeping, asking and exporting what an organization knows, and on the API,
          the MCP server and the controls around them.
        </p>
        <DocsSearch variant="hero" />
      </section>

      <section aria-labelledby="start-here">
        <h2 id="start-here" className="dx-h">Start here</h2>
        <div className="dx-cards dx-cards--lg">
          {START.map((c) => (
            <a className="dx-card" href={c.href} key={c.href}>
              <b>{c.title}</b>
              <span>{c.text}</span>
            </a>
          ))}
        </div>
      </section>

      <section aria-labelledby="browse">
        <h2 id="browse" className="dx-h">Browse by what you need</h2>
        <div className="dx-sections">
          {sections.map((s) => (
            <div className="dx-sec" key={s.id}>
              <h3><a href={`/docs/${s.items[0].slug}`}>{s.title}</a></h3>
              <p>{s.blurb}</p>
              <ul>
                {s.items.slice(0, 5).map((i) => (<li key={i.slug}><a href={`/docs/${i.slug}`}>{i.title}</a></li>))}
                {s.items.length > 5 ? <li className="dx-sec__more"><a href={`/docs/${s.items[0].slug}`}>All {s.items.length} pages</a></li> : null}
              </ul>
            </div>
          ))}
        </div>
      </section>

      <section className="dx-help" aria-labelledby="help">
        <div>
          <h2 id="help">Cannot find it?</h2>
          <p>Search covers every page. If the answer is not here, tell us what you were looking for, so the docs get better and you get an answer.</p>
        </div>
        <div className="dx-help__actions">
          <a className="dx-btn" href="/contact?topic=support">Contact us</a>
          <a className="dx-link" href={APP_URL}>Open Breno</a>
        </div>
      </section>
    </main>
  );
}
