"use client";

import React from "react";
import { SectionShell, Eyebrow, Reveal, GlassCard } from "../primitives";

// Placeholder testimonials — minimal, premium, clearly swappable.
const QUOTES = [
  {
    quote: "Arvix became the memory our company never had. Onboarding went from months to days.",
    name: "Head of Operations",
    org: "Series B SaaS",
  },
  {
    quote: "It's the first tool that actually understands our knowledge instead of just storing it.",
    name: "VP Engineering",
    org: "Fintech",
  },
  {
    quote: "My whole research life lives in Arvix now. It's genuinely a second brain.",
    name: "Independent Researcher",
    org: "",
  },
];

export function Testimonials() {
  return (
    <SectionShell id="testimonials">
      <div className="mx-auto mb-16 max-w-2xl text-center">
        <Reveal>
          <Eyebrow>Testimonials</Eyebrow>
        </Reveal>
        <Reveal delay={0.05}>
          <h2 className="mt-5 font-satoshi text-[clamp(2rem,4.5vw,3.25rem)] font-bold leading-[1.05] tracking-[-0.02em] text-av-fog">
            Built for people who think for a living.
          </h2>
        </Reveal>
      </div>

      <div className="grid gap-4 md:grid-cols-3">
        {QUOTES.map((q, i) => (
          <Reveal key={i} delay={i * 0.08}>
            <GlassCard className="flex h-full flex-col p-8">
              <p className="font-satoshi text-lg leading-relaxed text-av-fog">“{q.quote}”</p>
              <div className="mt-6 border-t border-white/[0.06] pt-5">
                <div className="text-sm font-semibold text-av-fog">{q.name}</div>
                {q.org && <div className="text-xs text-av-faint">{q.org}</div>}
              </div>
            </GlassCard>
          </Reveal>
        ))}
      </div>
    </SectionShell>
  );
}
