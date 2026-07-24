import dynamic from "next/dynamic";
import { CustomCursor } from "@/components/chrome/CustomCursor";
import { Navbar } from "@/components/chrome/Navbar";
import { Preloader } from "@/components/chrome/Preloader";
import { ScrollProgress } from "@/components/chrome/ScrollProgress";
import { SmoothScroll } from "@/components/chrome/SmoothScroll";
import { Hero } from "@/components/sections/Hero";

// Real mobile testing (a screen-recorded video from an actual phone) showed
// Hero itself taking ~45s to become interactive, with sections below it
// staying visibly blank for even longer — on a real device/connection, the
// whole page's JS (every section, all statically imported here) had to be
// downloaded, parsed, and hydrated before the main thread was free enough
// for anything to settle, Hero included. `next/dynamic` still server-renders
// each of these (ssr defaults to true — full HTML content on first response,
// no SEO or no-JS regression) but splits each one's CLIENT hydration JS into
// its own chunk loaded independently of Hero's, instead of one monolithic
// page bundle competing for the same parse/execute budget up front.
const Problem = dynamic(() => import("@/components/sections/Problem").then((m) => m.Problem));
const Solution = dynamic(() => import("@/components/sections/Solution").then((m) => m.Solution));
const PlatformDemo = dynamic(() => import("@/components/sections/PlatformDemo").then((m) => m.PlatformDemo));
const Integrations = dynamic(() => import("@/components/sections/Integrations").then((m) => m.Integrations));
const HowItWorks = dynamic(() => import("@/components/sections/HowItWorks").then((m) => m.HowItWorks));
const WhyDifferent = dynamic(() => import("@/components/sections/WhyDifferent").then((m) => m.WhyDifferent));
const Security = dynamic(() => import("@/components/sections/Security").then((m) => m.Security));
const FAQ = dynamic(() => import("@/components/sections/FAQ").then((m) => m.FAQ));
const ClosingCTA = dynamic(() => import("@/components/sections/ClosingCTA").then((m) => m.ClosingCTA));
const UpdatedFooter = dynamic(() => import("@/components/sections/UpdatedFooter").then((m) => m.UpdatedFooter));

export default function Home() {
  return (
    <div className="dark bg-space text-text-primary min-h-screen">
      <SmoothScroll>
        <Preloader />
        <ScrollProgress />
        <CustomCursor />
        <Navbar />
        <main className="relative noise">
          {/* Global Tailwind-style background mesh grid */}
          <div className="absolute inset-0 tailwind-grid opacity-30" style={{ maskImage: "none", WebkitMaskImage: "none" }} />
          <Hero />
          <Problem />
          <Solution />
          <PlatformDemo />
          <Integrations />
          <HowItWorks />
          <WhyDifferent />
          <Security />
          <FAQ />
          <ClosingCTA />
        </main>
        <UpdatedFooter />
      </SmoothScroll>
    </div>
  );
}
