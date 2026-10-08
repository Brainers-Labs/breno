/**
 * Site-level configuration: identity, canonical origin, and the navigation
 * model. Copy that belongs to a single section lives with that section; this
 * file holds only what more than one surface needs.
 */

/**
 * Canonical origin for metadata, robots and sitemap. Set
 * NEXT_PUBLIC_SITE_URL in production so Open Graph images and canonical URLs
 * resolve to the real host rather than localhost.
 */
export const SITE_URL = (
  process.env.NEXT_PUBLIC_SITE_URL || "http://localhost:3001"
).replace(/\/+$/, "");

/**
 * Where the Breno product application lives. The landing site authenticates
 * against the same Go API as the app, then hands the visitor over to this
 * origin after a successful sign-in or sign-up.
 */
export const APP_URL = (
  process.env.NEXT_PUBLIC_APP_URL || "http://localhost:3000"
).replace(/\/+$/, "");

export const SITE = {
  name: "Breno",
  tagline: "Intelligence that stays with you.",
  description:
    "Breno is a persistent intelligence platform. It preserves the knowledge and context that matters, keeps it connected to where it came from, and makes it available across the tools you already use.",
} as const;

export type NavItem = { href: string; label: string };

/** In-page section links — the landing is one document, not a page tree. */
export const PRIMARY_NAV: NavItem[] = [
  { href: "/#problem", label: "Why Breno" },
  { href: "/#how-it-works", label: "How it works" },
  { href: "/#knowledge", label: "Knowledge" },
  { href: "/#trust", label: "Trust" },
  { href: "/#vision", label: "Vision" },
];

export const FOOTER_NAV: { title: string; items: NavItem[] }[] = [
  {
    title: "Product",
    items: [
      { href: "/#problem", label: "Why Breno" },
      { href: "/#how-it-works", label: "How it works" },
      { href: "/#knowledge", label: "What it preserves" },
      { href: "/#portability", label: "Portability" },
    ],
  },
  {
    title: "Trust",
    items: [
      { href: "/#trust", label: "Control & provenance" },
      { href: "/#vision", label: "Where this goes" },
    ],
  },
];
