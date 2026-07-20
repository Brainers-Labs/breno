"use client";

import React from "react";
import {
  Network, Search, Brain, FileText, Mic, Sparkles, Plug, Workflow,
  GitBranch, ShieldCheck, Building2, Users, BarChart3,
} from "lucide-react";
import { SectionShell, Eyebrow, GradientText, Reveal, RevealGroup, GlassCard } from "../primitives";

const CAPS = [
  { icon: Network, title: "Knowledge Graph", copy: "Every entity, decision, and relationship — connected." },
  { icon: Search, title: "Enterprise Search", copy: "Answers, not links — grounded in your sources." },
  { icon: Brain, title: "AI Memory", copy: "Six memory layers that remember, reason, and learn." },
  { icon: FileText, title: "Document Intelligence", copy: "Understand any document's meaning, not just its words." },
  { icon: Mic, title: "Meeting Intelligence", copy: "Transcript to summary, decisions, and owned action items." },
  { icon: Sparkles, title: "Semantic Search", copy: "Find by meaning across every language and format." },
  { icon: Plug, title: "Connectors", copy: "Slack, Drive, Notion, GitHub, email — and more." },
  { icon: Workflow, title: "Automation", copy: "Agents and workflows that act on your knowledge." },
  { icon: GitBranch, title: "Reasoning", copy: "Explainable answers with confidence and evidence." },
  { icon: ShieldCheck, title: "Enterprise Security", copy: "Encryption, audit trails, and access control." },
  { icon: Building2, title: "Multi-tenancy", copy: "Isolated tenants with row-level security by default." },
  { icon: Users, title: "RBAC", copy: "Roles and permissions that scale with your org." },
  { icon: BarChart3, title: "Analytics", copy: "See what your organization knows — and uses." },
];

export function Capabilities() {
  return (
    <SectionShell id="capabilities">
      <div className="mx-auto mb-16 max-w-2xl text-center">
        <Reveal>
          <Eyebrow>Capabilities</Eyebrow>
        </Reveal>
        <Reveal delay={0.05}>
          <h2 className="mt-5 font-satoshi text-[clamp(2rem,4.5vw,3.25rem)] font-bold leading-[1.05] tracking-[-0.02em] text-av-fog">
            An entire intelligence <GradientText>platform.</GradientText>
          </h2>
        </Reveal>
      </div>

      <RevealGroup className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3" staggerChildren={0.04}>
        {CAPS.map((c) => (
          <Reveal key={c.title}>
            <GlassCard className="group h-full p-6">
              <div className="mb-4 flex h-10 w-10 items-center justify-center rounded-xl border border-white/[0.08] bg-white/[0.02] transition-colors duration-300 group-hover:border-av-grad-2/30">
                <c.icon className="h-4.5 w-4.5 text-av-mist transition-colors duration-300 group-hover:text-av-fog" />
              </div>
              <h3 className="font-satoshi text-[15px] font-bold text-av-fog">{c.title}</h3>
              <p className="mt-1.5 text-sm leading-relaxed text-av-mist">{c.copy}</p>
            </GlassCard>
          </Reveal>
        ))}
      </RevealGroup>
    </SectionShell>
  );
}
