/** @type {import('next').NextConfig} */
const nextConfig = {
  reactStrictMode: true,
  poweredByHeader: false,
  // The Go API is reached from route handlers (server-side) and from the
  // browser only through the BFF, so no rewrites or image domains are needed.
  images: {
    // No remote images are used — the whole site is type, rules and inline SVG.
    unoptimized: true,
  },
};

export default nextConfig;
