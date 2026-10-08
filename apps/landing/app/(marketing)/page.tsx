import { readContent } from "@/lib/content";
import { SITE, SITE_URL } from "@/lib/site";

/**
 * The homepage exports no metadata of its own, and that is deliberate.
 *
 * It would repeat the layout's title, description, `openGraph` and `twitter`
 * word for word, and repeating them does not merely duplicate the source: it
 * also *replaces* the layout's `openGraph` object, because Next merges these
 * fields shallowly. The `images` that `app/opengraph-image.tsx` contributes
 * live on that object, so declaring it here without images silently dropped
 * `og:image` and `twitter:image` from the homepage while the not-found page
 * kept them. Inheriting the layout's metadata is both less code and correct.
 */

/**
 * Structured data for the homepage.
 *
 * Only what is actually true is asserted here: the product, its name, and what
 * it does. The original page carried an Organization block with a Galway
 * address, a phone number and third-party profile links, none of which belong
 * to Breno — carrying it over would have published a false identity, and
 * inventing replacements would have published a false one too. So the graph
 * describes the software and the site, and claims nothing else.
 */
const jsonLd = {
  "@context": "https://schema.org",
  "@graph": [
    {
      "@type": "Organization",
      "@id": `${SITE_URL}/#organization`,
      name: SITE.name,
      url: SITE_URL,
      logo: `${SITE_URL}/img/breno-logo.svg`,
      description: SITE.description,
    },
    {
      "@type": "WebSite",
      "@id": `${SITE_URL}/#website`,
      url: SITE_URL,
      name: SITE.name,
      description: SITE.description,
      inLanguage: "en",
      publisher: { "@id": `${SITE_URL}/#organization` },
    },
  ],
};

/**
 * The homepage is the migrated site's own markup — see lib/content.ts for why
 * it is carried as HTML rather than JSX. `<main>` and `<footer>` were lifted
 * out into the layout, so what renders here is the run of sections between
 * them, in the original order.
 */
export default function HomePage() {
  const html = readContent("home");

  return (
    <>
      <script
        type="application/ld+json"
        // Serialised from a local literal, never from user input.
        dangerouslySetInnerHTML={{ __html: JSON.stringify(jsonLd) }}
      />
      <div dangerouslySetInnerHTML={{ __html: html }} />
    </>
  );
}
