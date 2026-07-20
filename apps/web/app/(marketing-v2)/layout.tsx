import type { Metadata } from "next";
import { satoshi, inter } from "@/lib/landing/fonts";
import { SmoothScroll } from "@/components/chrome/SmoothScroll";

// Scoped layout for the new Arvix landing. It sits under the root layout but
// establishes the brand's own type (Satoshi + Inter) and the near-black canvas,
// so the rebuild is fully isolated from the existing site until we swap.
export const metadata: Metadata = {
  title: "Arvix — The Operating System for Human Intelligence",
  description:
    "Arvix is your second brain — an Intelligence OS that captures, connects, and activates knowledge for individuals, teams, and organizations.",
  openGraph: {
    title: "Arvix — The Operating System for Human Intelligence",
    description:
      "Capture everything. Connect knowledge. Reason over it. Act. Arvix is intelligence infrastructure for people and organizations.",
    type: "website",
  },
};

export default function MarketingV2Layout({ children }: { children: React.ReactNode }) {
  return (
    <div
      className={`${satoshi.variable} ${inter.variable} min-h-screen bg-av-canvas font-av-body text-av-fog antialiased selection:bg-av-grad-2/30`}
    >
      <SmoothScroll>{children}</SmoothScroll>
    </div>
  );
}
