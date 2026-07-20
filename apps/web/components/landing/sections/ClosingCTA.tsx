"use client";

import React from "react";
import { ArrowRight } from "lucide-react";
import { GradientButton, GhostButton, GradientText, Reveal } from "../primitives";

export function ClosingCTA() {
  return (
    <section id="cta" className="relative overflow-hidden py-32 sm:py-40">
      <div aria-hidden className="pointer-events-none absolute inset-0 -z-10">
        <div className="absolute left-1/2 top-1/2 h-[520px] w-[820px] -translate-x-1/2 -translate-y-1/2 rounded-full bg-av-glow blur-2xl" />
      </div>
      <div className="mx-auto max-w-3xl px-6 text-center lg:px-8">
        <Reveal>
          <p className="text-sm font-medium uppercase tracking-[0.22em] text-av-mist">The operating system for human intelligence</p>
        </Reveal>
        <Reveal delay={0.06}>
          <h2 className="mt-6 font-satoshi text-[clamp(2.5rem,6vw,4.5rem)] font-black leading-[1] tracking-[-0.03em] text-av-fog">
            Give your knowledge
            <br />
            <GradientText>a mind of its own.</GradientText>
          </h2>
        </Reveal>
        <Reveal delay={0.12}>
          <p className="mx-auto mt-7 max-w-xl text-lg leading-relaxed text-av-mist">
            Start free as an individual. Scale to your whole organization when
            you're ready. Your second brain is one click away.
          </p>
        </Reveal>
        <Reveal delay={0.18}>
          <div className="mt-10 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <GradientButton href="/register" className="!px-7 !py-3.5">
              Get started free <ArrowRight className="h-4 w-4" />
            </GradientButton>
            <GhostButton href="/pricing">View pricing</GhostButton>
          </div>
        </Reveal>
      </div>
    </section>
  );
}
