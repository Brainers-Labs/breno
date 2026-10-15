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
  process.env.NEXT_PUBLIC_SITE_URL ||
  (process.env.NODE_ENV === "production" ? "https://breno.ng" : "http://localhost:3001")
).replace(/\/+$/, "");

/**
 * Where the Breno product application lives. The landing site authenticates
 * against the same Go API as the app, then hands the visitor over to this
 * origin after a successful sign-in or sign-up.
 */
export const APP_URL = (
  process.env.NEXT_PUBLIC_APP_URL ||
  (process.env.NODE_ENV === "production" ? "https://app.breno.ng" : "http://localhost:3222")
).replace(/\/+$/, "");

/**
 * How to reach a person, and where the office is. One place, so the footer, the
 * call to action, the contact page and the form's own destination cannot drift.
 * The address is the one the owner gave for the office (2026-10-15); the legal
 * notices carry it too (lib/legal.ts).
 */
export const CONTACT_EMAIL = "contact@breno.ng";
export const OFFICE = {
  lines: ["No 6A, Old CBN Road", "After House Of Assembly", "Jos, Plateau State", "Nigeria"],
  /** Single line, for a map query and a postal address. */
  oneLine: "No 6A, Old CBN Road, After House Of Assembly, Jos, Plateau State, Nigeria",
} as const;

export const SITE = {
  name: "Breno",
  tagline: "Intelligence that stays with you.",
  description:
    "Breno is a persistent intelligence platform. It preserves the knowledge and context that matters, keeps it connected to where it came from, and makes it available across the tools you already use.",
} as const;

/**
 * The two tokens the marketing markup can carry that resolve to something only
 * this module knows.
 *
 * The footer used to hardcode its year behind a `data-dynamic-year` hook that
 * no script consumed. A filename is not a place to put an origin or a date, so
 * the markup names the token and the value is substituted at render.
 *
 * `<!--breno:app-url-->` resolves to `APP_URL` rather than to a path on this
 * site. It is retained for markup that genuinely belongs to the application —
 * a "back to your workspace" link, say — and no longer appears in
 * `src/content`: the landing serves its own privacy, terms and cookie notices
 * at `/privacy`, `/terms` and `/cookies`, written for what this site actually
 * does, so linking a visitor out to the application's copies of those documents
 * would describe a different surface than the one they are reading.
 *
 * Note that `/` is statically prerendered, so the year is baked at build time.
 * That is still better than the literal it replaces — it is right on every
 * deploy rather than until somebody notices.
 */
export const APP_URL_TOKEN = "<!--breno:app-url-->";
export const YEAR_TOKEN = "<!--breno:year-->";

export function inlineSite(html: string): string {
  return html
    .split(APP_URL_TOKEN)
    .join(APP_URL)
    .split(YEAR_TOKEN)
    .join(String(new Date().getFullYear()));
}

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
