import { SITE, SITE_URL } from "@/lib/site";
import { ScrollObserver } from "@/components/landing/ScrollObserver";
import { CardFx } from "@/components/landing/CardFx";
import { Hero } from "@/components/landing/Hero";
import { BentoGrid } from "@/components/landing/BentoGrid";
import { Integrations } from "@/components/landing/Integrations";
import { Certifications } from "@/components/landing/Certifications";
import { UseCases } from "@/components/landing/UseCases";
import { Solutions } from "@/components/landing/Solutions";
import { Cta } from "@/components/landing/Cta";

/**
 * Structured data for the Breno homepage.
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
 * Breno Landing Page.
 *
 * Built with the Next.js component system, communicating Breno's core identity:
 * an Organizational Intelligence & Persistent Memory Layer.
 */
export default function HomePage() {
  return (
    <div className="lp">
      <script
        type="application/ld+json"
        dangerouslySetInnerHTML={{ __html: JSON.stringify(jsonLd) }}
      />
      <ScrollObserver />
      <CardFx />
      <Hero />
      <BentoGrid />
      <Integrations />
      <Certifications />
      <UseCases />
      <Solutions />
      <Cta />
    </div>
  );
}
