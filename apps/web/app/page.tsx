import { CustomCursor } from "@/components/chrome/CustomCursor";
import { Navbar } from "@/components/chrome/Navbar";
import { Preloader } from "@/components/chrome/Preloader";
import { ScrollProgress } from "@/components/chrome/ScrollProgress";
import { SmoothScroll } from "@/components/chrome/SmoothScroll";

// Import the new Series A (v2) sections
import { Hero } from "@/components/sections-v2/Hero";
import { TrustedBy } from "@/components/sections-v2/TrustedBy";
import { Problem } from "@/components/sections-v2/Problem";
import { Solution } from "@/components/sections-v2/Solution";
import { Pipeline } from "@/components/sections-v2/Pipeline";
import { Showcase } from "@/components/sections-v2/Showcase";
import { Capabilities } from "@/components/sections-v2/Capabilities";
import { Audience } from "@/components/sections-v2/Audience";
import { Architecture } from "@/components/sections-v2/Architecture";
import { WhyArvix } from "@/components/sections-v2/WhyArvix";
import { Testimonials } from "@/components/sections-v2/Testimonials";
import { Security } from "@/components/sections-v2/Security";
import { CTA } from "@/components/sections-v2/CTA";
import { Footer } from "@/components/sections-v2/Footer";

export default function Home() {
  return (
    <div className="dark bg-[#0A0A0F] text-[#F5F6FA] min-h-screen">
      <SmoothScroll>
        <Preloader />
        <ScrollProgress />
        <CustomCursor />
        <Navbar />
        <main className="relative noise">
          {/* Global Tailwind-style background mesh grid */}
          <div className="absolute inset-0 tailwind-grid opacity-20" style={{ maskImage: "none", WebkitMaskImage: "none" }} />
          
          <Hero />
          <TrustedBy />
          <Problem />
          <Solution />
          <Pipeline />
          <Showcase />
          <Capabilities />
          <Audience />
          <Architecture />
          <WhyArvix />
          <Testimonials />
          <Security />
          <CTA />
        </main>
        <Footer />
      </SmoothScroll>
    </div>
  );
}
