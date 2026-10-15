import type { Metadata } from "next";

import { DocsSearch } from "@/components/docs/DocsSearch";
import { MenuToggle, ThemeToggle } from "@/components/docs/DocsChrome";
import { Sidebar } from "@/components/docs/Sidebar";
import { sectionsWithPages } from "@/lib/docs/content";
import { APP_URL, CONTACT_EMAIL } from "@/lib/site";
import "@/components/developers/dev.css";
import "@/components/docs/docs.css";

export const metadata: Metadata = {
  title: { default: "Documentation", template: "%s · Breno docs" },
  description:
    "Documentation for Breno: get started, step-by-step guides, how it works, the REST API and MCP server, reference, administration, and how your data is protected.",
  alternates: { canonical: "/docs" },
};

/**
 * `/docs`: the documentation, with a header and footer of its own.
 *
 * This route lives outside the marketing group on purpose. It does not load the
 * marketing stylesheets or chrome, so the two cannot affect each other, and it
 * is served from the same origin (breno.ng/docs) rather than a separate domain.
 * It follows the system colour scheme (set before first paint by the inline
 * script, so there is no flash) and offers a toggle that is not stored anywhere.
 */
export default function DocsLayout({ children }: { children: React.ReactNode }) {
  const sections = sectionsWithPages().map((s) => ({
    id: s.id,
    title: s.title,
    items: s.items.map((i) => ({ slug: i.slug, title: i.title })),
  }));

  return (
    <div className="dx" data-theme="light" suppressHydrationWarning>
      <script
        dangerouslySetInnerHTML={{
          __html:
            "(function(){var r=document.currentScript.parentElement;if(window.matchMedia&&matchMedia('(prefers-color-scheme: dark)').matches){r.setAttribute('data-theme','dark')}})()",
        }}
      />
      <a className="dx-skip" href="#dx-main">Skip to content</a>

      <header className="dx-head">
        <MenuToggle />
        <a className="dx-logo" href="/docs" aria-label="Breno documentation home">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img className="brand-logo-img" src="/brand/web-logo-icon.png" width={24} height={24} alt="" aria-hidden="true" />
          <span className="dx-logo__word">Breno</span>
          <span className="dx-logo__tag">Docs</span>
        </a>
        <div className="dx-head__search"><DocsSearch /></div>
        <nav className="dx-head__links" aria-label="Related">
          <a href="/docs/api/overview">API</a>
          <a href="/docs/connect-ai/overview">MCP</a>
          <a href="/changelog">Changelog</a>
          <a href="/">breno.ng</a>
        </nav>
        <ThemeToggle />
        <a className="dx-open" href={APP_URL}>Open Breno</a>
      </header>

      <div className="dx-body">
        <Sidebar sections={sections} />
        <div className="dx-scrim" aria-hidden="true" />
        <div className="dx-main-wrap" id="dx-main">{children}</div>
      </div>

      <footer className="dx-foot">
        <div className="dx-foot__grid">
          <div className="dx-foot__brand">
            <a className="dx-logo" href="/docs">
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img className="brand-logo-img" src="/brand/web-logo-icon.png" width={22} height={22} alt="" aria-hidden="true" />
              <span className="dx-logo__word">Breno</span>
              <span className="dx-logo__tag">Docs</span>
            </a>
            <p>Documentation for the Breno memory layer. Written against what the product does today, including what it does not do yet.</p>
            <a className="dx-foot__mail" href={`mailto:${CONTACT_EMAIL}`}>{CONTACT_EMAIL}</a>
          </div>
          <nav aria-label="Documentation">
            <h2>Documentation</h2>
            <a href="/docs/get-started/quickstart">Quickstart</a>
            <a href="/docs/guides/capture-knowledge">Guides</a>
            <a href="/docs/api/overview">API reference</a>
            <a href="/docs/connect-ai/overview">Connect AI tools</a>
            <a href="/docs/help/troubleshooting">Troubleshooting</a>
          </nav>
          <nav aria-label="Breno">
            <h2>Breno</h2>
            <a href="/">Home</a>
            <a href="/pricing">Pricing</a>
            <a href="/changelog">Changelog</a>
            <a href="/about">About</a>
            <a href="/contact">Contact</a>
          </nav>
          <nav aria-label="Legal">
            <h2>Legal</h2>
            <a href="/privacy">Privacy notice</a>
            <a href="/terms">Terms of service</a>
            <a href="/cookies">Cookie notice</a>
            <a href="/docs/security/data-subject-requests">Your data rights</a>
            <a href="/docs/security/report-a-vulnerability">Report a vulnerability</a>
          </nav>
        </div>
        <div className="dx-foot__bottom">
          <span>&copy; {new Date().getFullYear()} Breno</span>
          <span className="dx-foot__legal">
            <a href="/privacy">Privacy</a>
            <a href="/terms">Terms</a>
            <a href="/cookies">Cookies</a>
          </span>
        </div>
      </footer>
    </div>
  );
}
