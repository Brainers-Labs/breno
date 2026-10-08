import type { Metadata, Viewport } from "next";
import { Fraunces, Inter, JetBrains_Mono } from "next/font/google";

import { ThemeProvider } from "@/components/theme/theme-provider";
import { SITE, SITE_URL } from "@/lib/site";
import { themeInitScript } from "@/lib/theme";

import "./globals.css";

/**
 * Three faces, three jobs: Fraunces carries the editorial display voice,
 * Inter stays neutral under it for body copy, and JetBrains Mono marks
 * anything that is evidence rather than prose — section numerals, provenance
 * keys, captions.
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
    icon: [
      { url: "/icon.svg", type: "image/svg+xml" },
      { url: "/favicon.png", type: "image/png", sizes: "96x96" },
    ],
    shortcut: "/icon.svg",
    // iOS does not accept SVG here — it ignores the link and falls back to a
    // screenshot of the page — so this one is the 180x180 PNG.
    apple: [{ url: "/apple-touch-icon.png", type: "image/png", sizes: "180x180" }],
  },
  robots: {
    index: true,
    follow: true,
  },
};

export const viewport: Viewport = {
  width: "device-width",
  initialScale: 1,
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#FFFFFF" },
    { media: "(prefers-color-scheme: dark)", color: "#000000" },
  ],
};

export default function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  return (
    // The inline script below mutates <html>'s class before React hydrates, so
    // the class list intentionally differs from the server's — that difference
    // is the point, and suppressHydrationWarning is what keeps it from being
    // reported as a mismatch.
    <html
      lang="en"
      className={`${display.variable} ${sans.variable} ${mono.variable}`}
      suppressHydrationWarning
    >
      <head>
        <script dangerouslySetInnerHTML={{ __html: themeInitScript }} />
      </head>
      {/*
        No `bg-canvas text-ink` here. The migrated stylesheet sets both on
        `body` as element rules, and a utility class on this attribute would
        outrank them — the marketing page would paint on Tailwind's canvas
        instead of the design's. `globals.css` still sets both in `@layer base`
        for the surfaces built from components, which is the layer the
        stylesheet is meant to override.
      */}
      <body className="min-h-screen">
        <ThemeProvider>{children}</ThemeProvider>
      </body>
    </html>
  );
}
