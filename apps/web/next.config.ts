import type { NextConfig } from "next";

// Screens that moved when the app adopted the Agents-first layout keep
// working: every old route lands on its new home instead of 404ing.
const MOVED: { source: string; destination: string }[] = [
  { source: "/dashboard", destination: "/agents" },
  { source: "/assistant", destination: "/chat" },
  { source: "/search", destination: "/chat" },
  { source: "/library", destination: "/knowledge" },
  { source: "/documents", destination: "/knowledge" },
  { source: "/capture", destination: "/knowledge?add=voice" },
  { source: "/timeline", destination: "/memory?tab=timeline" },
  { source: "/graph", destination: "/memory?tab=graph" },
  { source: "/review", destination: "/memory?tab=review" },
  { source: "/approvals", destination: "/workflows?tab=approvals" },
  { source: "/actions", destination: "/workflows?tab=approvals" },
  { source: "/workspace", destination: "/settings" },
  { source: "/admin/users", destination: "/team" },
  { source: "/admin/audit", destination: "/audit" },
  { source: "/admin/usage", destination: "/analytics" },
  { source: "/admin/settings", destination: "/settings" },
  { source: "/admin/providers", destination: "/settings?tab=ai" },
  { source: "/admin/api-keys", destination: "/settings?tab=developers" },
  { source: "/ai-access", destination: "/settings?tab=developers" },
  { source: "/admin/events", destination: "/settings?tab=developers" },
  { source: "/admin/plugins", destination: "/settings?tab=developers" },
  { source: "/admin/compliance", destination: "/settings?tab=compliance" },
  { source: "/admin/integrations", destination: "/integrations" },
  { source: "/admin/connectors", destination: "/integrations?tab=installed" },
  { source: "/scheduled-tasks", destination: "/routines" },
];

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
  async redirects() {
    return MOVED.map((m) => ({ ...m, permanent: false }));
  },
};

export default nextConfig;
