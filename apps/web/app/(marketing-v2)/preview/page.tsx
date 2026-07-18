import { NavbarV2 } from "@/components/landing/chrome/NavbarV2";
import { Hero } from "@/components/landing/sections/Hero";
import { TrustedBy } from "@/components/landing/sections/TrustedBy";
import { Problem } from "@/components/landing/sections/Problem";
import { Solution } from "@/components/landing/sections/Solution";
import { IntelligencePipeline } from "@/components/landing/sections/IntelligencePipeline";
import { ProductShowcase } from "@/components/landing/sections/ProductShowcase";
import { Capabilities } from "@/components/landing/sections/Capabilities";
import { Audiences } from "@/components/landing/sections/Audiences";
import { Architecture } from "@/components/landing/sections/Architecture";
import { WhyArvix } from "@/components/landing/sections/WhyArvix";
import { Testimonials } from "@/components/landing/sections/Testimonials";
import { SecuritySection } from "@/components/landing/sections/SecuritySection";
import { ClosingCTA } from "@/components/landing/sections/ClosingCTA";
import { FooterV2 } from "@/components/landing/chrome/FooterV2";

// The new Arvix landing page — built in parallel at /preview so the live site at
// / stays untouched until we swap. Sections are added phase by phase.
export default function ArvixPreview() {
  return (
    <>
      <NavbarV2 />
      <main className="relative">
        <Hero />
        <TrustedBy />
        <Problem />
        <Solution />
        <IntelligencePipeline />
        <ProductShowcase />
        <Capabilities />
        <Audiences />
        <Architecture />
        <WhyArvix />
        <Testimonials />
        <SecuritySection />
        <ClosingCTA />
      </main>
      <FooterV2 />
    </>
  );
}
