import type { NextConfig } from "next";

// Every old route lands on its new home instead of 404ing.
const MOVED: { source: string; destination: string }[] = [
  { source: "/dashboard", destination: "/home" },
  { source: "/assistant", destination: "/chat" },
  { source: "/search", destination: "/chat" },
  { source: "/library", destination: "/knowledge" },
  { source: "/documents", destination: "/knowledge" },
  // Item pages moved to /knowledge/:id. One segment only, and never
  // "shared": the public share page /library/shared/[token] stays put.
  { source: "/library/:id((?!shared$)[^/]+)", destination: "/knowledge/:id" },
  { source: "/documents/:id", destination: "/knowledge/:id" },
  { source: "/capture", destination: "/knowledge" },
  { source: "/timeline", destination: "/memory?tab=timeline" },
  { source: "/graph", destination: "/memory?tab=graph" },
  { source: "/review", destination: "/memory?tab=review" },
  { source: "/workspace", destination: "/settings" },
  { source: "/admin/users", destination: "/team" },
  { source: "/admin/audit", destination: "/audit" },
  { source: "/admin/usage", destination: "/analytics" },
  { source: "/admin/settings", destination: "/settings" },
  { source: "/admin/providers", destination: "/settings?tab=ai" },
  { source: "/admin/compliance", destination: "/settings?tab=compliance" },
  { source: "/admin/api-keys", destination: "/connect-ai" },
  { source: "/ai-access", destination: "/connect-ai" },
  { source: "/admin/integrations", destination: "/integrations" },
  { source: "/admin/connectors", destination: "/integrations/sources" },
  { source: "/knowledge/portability", destination: "/export" },
];

// The MVP is knowledge preservation and portability. These surfaces stay in
// the codebase (and their APIs keep working) but are hidden from the product.
// /approvals is surfaced as the Inbox for the Company OS C0 slice.
const HIDDEN = [
  "/agents",
  "/routines",
  "/scheduled-tasks",
  "/workflows",
  "/actions",
  "/skills",
  "/teach",
  "/artifacts",
  "/brands",
  "/admin/events",
  "/admin/plugins",
];

const HIDDEN_REDIRECTS = HIDDEN.flatMap((path) => [
  { source: path, destination: "/knowledge" },
  { source: `${path}/:rest*`, destination: "/knowledge" },
]);

const nextConfig: NextConfig = {
  reactStrictMode: true,
  // Emit a self-contained server bundle (.next/standalone) so the production
  // image can run `node server.js` without node_modules or the Next CLI.
  output: "standalone",
  // The e2e build points this at a separate dir (.next-e2e) so an `npm run
  // build` never clobbers the `.next` a `next dev` server is using — otherwise
  // the dev server serves HTML whose hashed CSS chunk paths no longer exist
  // (404s → unstyled page). Defaults to .next for dev and prod image builds.
  distDir: process.env.NEXT_DIST_DIR || ".next",
  // The OAuth consent screen must never render inside another site's frame
  // (clickjacking an "Approve" click), and its URL carries a request handle
  // that must not leak through Referer.
  async headers() {
    return [
      {
        source: "/oauth/:path*",
        headers: [
          { key: "Content-Security-Policy", value: "frame-ancestors 'none'" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Referrer-Policy", value: "no-referrer" },
          { key: "Cache-Control", value: "no-store" },
        ],
      },
    ];
  },
  async redirects() {
    return [...MOVED, ...HIDDEN_REDIRECTS].map((m) => ({ ...m, permanent: false }));
  },
};

export default nextConfig;
