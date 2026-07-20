"use client";

import React from "react";
import { Lock, ShieldCheck, KeyRound, ScrollText, Building2, Server } from "lucide-react";
import { SectionShell, Eyebrow, GradientText, Reveal, RevealGroup, GlassCard } from "../primitives";

const ITEMS = [
  { icon: Lock, title: "Encryption", copy: "Encrypted in transit and at rest; secrets hashed, never exposed." },
  { icon: Building2, title: "Tenant isolation", copy: "Row-level security walls every organization's data by default." },
  { icon: KeyRound, title: "Access control", copy: "Granular RBAC and scoped, revocable access tokens." },
  { icon: ScrollText, title: "Audit trails", copy: "Every sensitive action logged with actor, time, and outcome." },
  { icon: ShieldCheck, title: "Governance", copy: "Policy enforcement and trust scoring built into the core." },
  { icon: Server, title: "Deploy your way", copy: "Cloud or on-premises, with bring-your-own-model support." },
];

export function SecuritySection() {
  return (
    <SectionShell id="security">
      <div className="grid gap-14 lg:grid-cols-[0.9fr_1.1fr] lg:items-center">
        <div>
          <Reveal>
            <Eyebrow>Security & trust</Eyebrow>
          </Reveal>
          <Reveal delay={0.05}>
            <h2 className="mt-5 font-satoshi text-[clamp(2rem,4.5vw,3rem)] font-bold leading-[1.05] tracking-[-0.02em] text-av-fog">
              Enterprise-ready <GradientText>from the core.</GradientText>
            </h2>
          </Reveal>
          <Reveal delay={0.1}>
            <p className="mt-6 max-w-md text-lg leading-relaxed text-av-mist">
              Intelligence you can trust means security you can prove. Arvix is
              built multi-tenant, encrypted, and auditable — not bolted on later.
            </p>
          </Reveal>
        </div>

        <RevealGroup className="grid gap-4 sm:grid-cols-2" staggerChildren={0.05}>
          {ITEMS.map((it) => (
            <Reveal key={it.title}>
              <GlassCard className="h-full p-6">
                <it.icon className="h-5 w-5 text-av-cyan" />
                <h3 className="mt-4 font-satoshi text-[15px] font-bold text-av-fog">{it.title}</h3>
                <p className="mt-1.5 text-sm leading-relaxed text-av-mist">{it.copy}</p>
              </GlassCard>
            </Reveal>
          ))}
        </RevealGroup>
      </div>
    </SectionShell>
  );
}
