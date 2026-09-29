import type { MetadataRoute } from "next";

// PWA manifest (Next.js App Router's native /manifest.webmanifest route —
// no plugin needed for this part). background_color/theme_color match the
// dark "space" tone components/chrome/Preloader.tsx already boots into on
// the marketing site, so the install/launch experience feels continuous
// with the brand's existing boot screen rather than introducing a new one.
export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "Breno — The Operating System for Human Intelligence",
    short_name: "Breno",
    description:
      "Your intelligence layer with receipts — capture, connect, and recall what you save, answered with real citations.",
    start_url: "/library",
    display: "standalone",
    orientation: "portrait",
    background_color: "#071412",
    theme_color: "#071412",
    icons: [
      {
        src: "/icons/icon-192.png",
        sizes: "192x192",
        type: "image/png",
        purpose: "any",
      },
      {
        src: "/icons/icon-512.png",
        sizes: "512x512",
        type: "image/png",
        purpose: "any",
      },
      {
        src: "/icons/icon-maskable-512.png",
        sizes: "512x512",
        type: "image/png",
        purpose: "maskable",
      },
    ],
  };
}
