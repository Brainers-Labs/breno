import type { Metadata, Viewport } from "next";
import { Fraunces, Inter, JetBrains_Mono, Inter_Tight } from "next/font/google";

import { AskBreno } from "@/components/ask-breno/AskBreno";
import { SITE, SITE_URL } from "@/lib/site";

import "./tokens.css";
import "./globals.css";

/**
 * Display, sans, mono, and tight grotesque fonts.
 */
const display = Fraunces({
  subsets: ["latin"],
  variable: "--font-display",
  display: "swap",
});

const sans = Inter({
  subsets: ["latin"],
  variable: "--font-sans",
  display: "swap",
});

const mono = JetBrains_Mono({
  subsets: ["latin"],
  variable: "--font-mono",
  display: "swap",
  weight: ["400", "500"],
});

const interTight = Inter_Tight({
  subsets: ["latin"],
  variable: "--font-inter-tight",
  display: "swap",
  weight: ["500", "600", "700"],
});

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  title: {
    default: `${SITE.name} — ${SITE.tagline}`,
    template: `%s — ${SITE.name}`,
  },
  description: SITE.description,
  applicationName: SITE.name,
  keywords: [
    "knowledge preservation",
    "context",
    "provenance",
    "knowledge portability",
    "persistent intelligence",
    "Breno",
  ],
  alternates: { canonical: "/" },
  openGraph: {
    type: "website",
    siteName: SITE.name,
    title: `${SITE.name} — ${SITE.tagline}`,
    description: SITE.description,
    url: SITE_URL,
    locale: "en",
  },
  twitter: {
    card: "summary_large_image",
    title: `${SITE.name} — ${SITE.tagline}`,
    description: SITE.description,
  },
  icons: {
    // Chosen by the system colour scheme: the dark-scheme icon for dark tabs,
    // the light-scheme icon for light ones.
    icon: [
      { url: "/brand/fav-dark.png", type: "image/png", media: "(prefers-color-scheme: dark)" },
      { url: "/brand/fav-light.png", type: "image/png", media: "(prefers-color-scheme: light)" },
    ],
    // iOS does not accept SVG here — it ignores the link and falls back to a
    // screenshot of the page — so this one is a PNG.
    apple: [{ url: "/brand/fav-light.png", type: "image/png", sizes: "836x836" }],
  },
  robots: {
    index: true,
    follow: true,
  },
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  // One theme, one colour. The landing has no dark mode: it is a single-public-
  // page site whose whole argument is that what you put in is what is still
  // there later, and a second palette bought nothing but a second set of
  // contrast decisions. `apps/web` still has its own theme, under its own
  // tokens, and is untouched by this.
  themeColor: "#FFFFFF",
};

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    <html
      lang="en"
      className={`${display.variable} ${sans.variable} ${mono.variable} ${interTight.variable}`}
    >
      {/*
        No `bg-canvas text-ink` here. The migrated stylesheet sets both on
        `body` as element rules, and a utility class on this attribute would
        outrank them — the marketing page would paint on Tailwind's canvas
        instead of the design's. `globals.css` still sets both in `@layer base`
        for the surfaces built from components, which is the layer the
        stylesheet is meant to override.
      */}
      <body className="min-h-screen">
        {children}
        <AskBreno endpoint="/api/ask-breno" />
      </body>
    </html>
  );
}
