import type { NextConfig } from "next";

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
};

export default nextConfig;
