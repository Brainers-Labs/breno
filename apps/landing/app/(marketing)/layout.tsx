import ClientInteractions from "@/components/marketing/client-interactions";
import CookieNotice from "@/components/marketing/cookie-notice";
import Nav from "@/components/marketing/nav";
import { readContent } from "@/lib/content";

// The original design's own stylesheets, recoloured to Breno's monochrome
// palette. Everything structural — grid, type scale, spacing, motion — is the
// source design untouched.
import "./styles/bundle.css";
import "./styles/components.css";
// Breno additions. Nothing here changes the layout.
import "./styles/breno.css";
// New landing theme and components styling
import "./styles/landing-theme.css";
import "./styles/mobile.css";
// Depth for the demo cards (stacked shadows, rim, arrival).
import "@/components/landing/depth.css";

/**
 * Chrome for the public marketing surface.
 *
 * Unlike the auth shell this is not composed from React components: the
 * navigation, the page body and the footer are the migrated site's markup,
 * rendered as it was written. `ClientInteractions` supplies the behaviour the
 * markup expects.
 */
export default function MarketingLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  const navHtml = readContent("nav");
  const footerHtml = readContent("footer");

  return (
    <>
      <a href="#main" className="skip-link">
        Skip to content
      </a>
      <Nav html={navHtml} />
      {/* `tabIndex={-1}` is what makes the skip link above do its job: without
          it the browser scrolls to `#main` but leaves focus on the link, so the
          next Tab returns to the navigation the reader just skipped. */}
      <main id="main" tabIndex={-1}>
        {children}
      </main>
      <div dangerouslySetInnerHTML={{ __html: footerHtml }} />
      <CookieNotice />
      <ClientInteractions />
    </>
  );
}
