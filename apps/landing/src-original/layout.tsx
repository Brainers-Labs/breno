import type { Metadata } from "next";
import "@/app/styles/bundle.css";
import Nav from "@/app/components/Nav";
import ConsentBanner from "@/app/components/ConsentBanner";
import ClientInteractions from "@/app/components/ClientInteractions";
import Script from "next/script";

export const metadata: Metadata = {
  metadataBase: new URL("https://legencymedia.com"),
  // No title.template: every page supplies a complete, already-branded title
  // (matching the legacy export), so a template appended "| Legency Media" twice.
  title: "Legency Media | Webflow Agency & Enterprise Partner",
  description:
    "Webflow development, SEO, AI visibility and conversion optimisation for B2B marketing teams. A shared plan and monthly reporting on results.",
  icons: {
    icon: "/favicon.png",
    apple: "/apple-touch-icon.png",
  },
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" className="lenis">
      <head>
        <link
          rel="preload"
          href="/fonts/PPFrama-Medium.woff2"
          as="font"
          type="font/woff2"
          crossOrigin="anonymous"
        />
        <link
          rel="preload"
          href="/fonts/PPFramaText-Regular.woff2"
          as="font"
          type="font/woff2"
          crossOrigin="anonymous"
        />
        <link
          rel="alternate"
          type="application/rss+xml"
          title="Legency Media"
          href="/rss.xml"
        />
        <script
          dangerouslySetInnerHTML={{
            __html: `window.sl = window.sl || function () { (window.sl.q = window.sl.q || []).push(arguments); };`,
          }}
        />
        <script
          defer
          src="https://t.rialtodata.com/sl.js"
          data-site="legency"
          data-consent="off"
        />
      </head>
      <body>
        <div className="transition" aria-hidden="true" />
        <Nav />
        {children}
        <ConsentBanner />
        <ClientInteractions />
        <Script
          src="/_astro/Base.astro_astro_type_script_index_0_lang.CQQDpJBx.js"
          type="module"
          strategy="afterInteractive"
        />
        <Script
          src="/_astro/Base.astro_astro_type_script_index_1_lang.Xy3r-aH8.js"
          type="module"
          strategy="afterInteractive"
        />
        <Script
          src="/_astro/Footer.astro_astro_type_script_index_0_lang.QLgbxcz6.js"
          type="module"
          strategy="afterInteractive"
        />
        {/* The nav's own Astro module is deliberately NOT loaded: the React Nav
            component already owns the toggle, accordion and focus trap, so the
            module's duplicate listeners would open and close the menu in the
            same click. Only its dither canvas is wanted, so the module is
            imported directly and just that entry point is called. */}
        <Script id="nav-dither-boot" type="module" strategy="afterInteractive">
          {`import { t as initNavDither } from "/_astro/nav-dither.DfmOHrp2.js";
var nav = document.querySelector("[data-twostep-nav]");
if (nav) initNavDither(nav);`}
        </Script>
      </body>
    </html>
  );
}
