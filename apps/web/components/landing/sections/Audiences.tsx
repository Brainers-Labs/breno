"use client";

import React from "react";
import { User, Users, Building2, Check } from "lucide-react";
import { SectionShell, Eyebrow, GradientText, Reveal, GlassCard } from "../primitives";

const AUDIENCES = [
  {
    icon: User,
    tag: "For individuals",
    title: "Your second brain.",
    copy: "Everything you read, watch, and decide — captured, connected, and instantly recallable.",
    points: ["Capture from anywhere", "Ask your own knowledge", "Never lose an insight"],
  },
  {
    icon: Users,
    tag: "For teams",
    title: "Shared intelligence.",
    copy: "One collective memory so the whole team knows what the whole team knows.",
    points: ["Shared knowledge graph", "Meeting decisions & actions", "Onboard in days, not months"],
  },
  {
    icon: Building2,
    tag: "For organizations",
    title: "The knowledge OS.",
    copy: "An enterprise operating system for institutional memory — governed, secure, and explainable.",
    points: ["Multi-tenant & RBAC", "Audit trails & governance", "Bring your own models"],
  },
];

export function Audiences() {
  return (
    <SectionShell id="who">
      <div className="mx-auto mb-16 max-w-2xl text-center">
        <Reveal>
          <Eyebrow>Who it's for</Eyebrow>
        </Reveal>
        <Reveal delay={0.05}>
          <h2 className="mt-5 font-satoshi text-[clamp(2rem,4.5vw,3.25rem)] font-bold leading-[1.05] tracking-[-0.02em] text-av-fog">
            One system that grows <GradientText>with you.</GradientText>
          </h2>
        </Reveal>
      </div>

      <div className="grid gap-4 lg:grid-cols-3">
        {AUDIENCES.map((a, i) => (
          <Reveal key={a.tag} delay={i * 0.08}>
            <GlassCard className="flex h-full flex-col p-8">
              <div className="mb-6 flex h-12 w-12 items-center justify-center rounded-2xl bg-av-gradient/[0.12] ring-1 ring-inset ring-av-grad-2/20">
                <a.icon className="h-5 w-5 text-av-violet" />
              </div>
              <div className="text-xs font-medium uppercase tracking-[0.18em] text-av-faint">{a.tag}</div>
              <h3 className="mt-2 font-satoshi text-2xl font-bold text-av-fog">{a.title}</h3>
              <p className="mt-3 text-[15px] leading-relaxed text-av-mist">{a.copy}</p>
              <ul className="mt-6 space-y-2.5 border-t border-white/[0.06] pt-6">
                {a.points.map((p) => (
                  <li key={p} className="flex items-center gap-2.5 text-sm text-av-mist">
                    <Check className="h-4 w-4 flex-shrink-0 text-av-emerald" />
                    {p}
                  </li>
                ))}
              </ul>
            </GlassCard>
          </Reveal>
        ))}
      </div>
    </SectionShell>
  );
}
