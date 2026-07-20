"use client";

import React from "react";
import { X, Check } from "lucide-react";
import { SectionShell, Eyebrow, GradientText, Reveal, GlassCard } from "../primitives";
import { LogoMark } from "../chrome/Logo";

const WITHOUT = [
  "Knowledge scattered across a dozen tools",
  "Answers you have to hunt for — and can't trust",
  "Context lost the moment someone leaves",
  "AI that guesses, with no sources",
  "Every team re-learning what others already knew",
];
const WITH = [
  "One connected graph across every source",
  "Grounded answers with citations and confidence",
  "Institutional memory that persists",
  "Reasoning anchored in your own knowledge",
  "Collective intelligence that compounds",
];

export function WhyArvix() {
  return (
    <SectionShell id="why">
      <div className="mx-auto mb-16 max-w-2xl text-center">
        <Reveal>
          <Eyebrow>Why Arvix</Eyebrow>
        </Reveal>
        <Reveal delay={0.05}>
          <h2 className="mt-5 font-satoshi text-[clamp(2rem,4.5vw,3.25rem)] font-bold leading-[1.05] tracking-[-0.02em] text-av-fog">
            Not another chatbot.
            <br />
            <GradientText>The end of fragmentation.</GradientText>
          </h2>
        </Reveal>
        <Reveal delay={0.1}>
          <p className="mx-auto mt-6 max-w-xl text-lg leading-relaxed text-av-mist">
            Arvix doesn't compete with your AI tools — it competes with the chaos
            of knowledge scattered everywhere.
          </p>
        </Reveal>
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        <Reveal>
          <GlassCard hover={false} className="h-full p-8">
            <div className="mb-6 text-sm font-medium uppercase tracking-[0.18em] text-av-faint">Without Arvix</div>
            <ul className="space-y-4">
              {WITHOUT.map((t) => (
                <li key={t} className="flex items-start gap-3 text-[15px] text-av-mist">
                  <span className="mt-0.5 flex h-5 w-5 flex-shrink-0 items-center justify-center rounded-full bg-white/[0.04]">
                    <X className="h-3 w-3 text-av-faint" />
                  </span>
                  {t}
                </li>
              ))}
            </ul>
          </GlassCard>
        </Reveal>

        <Reveal delay={0.08}>
          <div className="relative h-full overflow-hidden rounded-2xl border border-av-grad-2/20 bg-av-gradient/[0.05] p-8">
            <div className="absolute -right-16 -top-16 h-48 w-48 rounded-full bg-av-glow blur-2xl" />
            <div className="mb-6 flex items-center gap-2">
              <LogoMark size={18} />
              <span className="text-sm font-medium uppercase tracking-[0.18em] text-av-fog">With Arvix</span>
            </div>
            <ul className="space-y-4">
              {WITH.map((t) => (
                <li key={t} className="flex items-start gap-3 text-[15px] text-av-fog">
                  <span className="mt-0.5 flex h-5 w-5 flex-shrink-0 items-center justify-center rounded-full bg-av-gradient">
                    <Check className="h-3 w-3 text-white" />
                  </span>
                  {t}
                </li>
              ))}
            </ul>
          </div>
        </Reveal>
      </div>
    </SectionShell>
  );
}
