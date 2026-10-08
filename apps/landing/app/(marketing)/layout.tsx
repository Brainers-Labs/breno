import ClientInteractions from "@/components/marketing/client-interactions";
import Nav from "@/components/marketing/nav";
import { readContent } from "@/lib/content";

// The original design's own stylesheets, recoloured to Breno's monochrome
// palette. Everything structural — grid, type scale, spacing, motion — is the
// source design untouched.
import "./styles/bundle.css";
import "./styles/components.css";
// Generated from the two above by scripts/build-dark-theme.js: the same rules,
// scoped to html.dark with lightness inverted. Loaded after them so it wins.
import "./styles/theme-dark.css";
// Breno additions. Nothing here changes the layout.
import "./styles/breno.css";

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
      <main id="main">{children}</main>
      <div dangerouslySetInnerHTML={{ __html: footerHtml }} />
      <ClientInteractions />
    </>
  );
}
