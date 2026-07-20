"use client";

import React from "react";
import { Download, Database, Network, Sparkles, Bot, Zap } from "lucide-react";
import { SectionShell, Eyebrow, GradientText, Reveal } from "../primitives";

const LAYERS = [
  { icon: Download, name: "Capture", desc: "Connectors, uploads, capture pipeline" },
  { icon: Database, name: "Storage", desc: "Encrypted, multi-tenant, versioned" },
  { icon: Network, name: "Knowledge Graph", desc: "Entities, relationships, citations" },
  { icon: Sparkles, name: "Reasoning", desc: "Grounded answers, confidence, evidence" },
  { icon: Bot, name: "Agents", desc: "Orchestrated, tool-using, governed" },
  { icon: Zap, name: "Actions", desc: "Workflows, minutes, decisions, MCP" },
];

export function Architecture() {
  return (
    <SectionShell id="architecture">
      <div className="mx-auto mb-16 max-w-2xl text-center">
        <Reveal>
          <Eyebrow>Platform architecture</Eyebrow>
        </Reveal>
        <Reveal delay={0.05}>
          <h2 className="mt-5 font-satoshi text-[clamp(2rem,4.5vw,3.25rem)] font-bold leading-[1.05] tracking-[-0.02em] text-av-fog">
            Engineered like <GradientText>infrastructure.</GradientText>
          </h2>
        </Reveal>
        <Reveal delay={0.1}>
          <p className="mx-auto mt-6 max-w-xl text-lg leading-relaxed text-av-mist">
            A modular stack from raw capture to real action — every layer secure,
            observable, and built to scale from one person to an enterprise.
          </p>
        </Reveal>
      </div>

      <div className="relative mx-auto max-w-4xl">
        {/* vertical spine */}
        <div className="absolute left-1/2 top-0 hidden h-full w-px -translate-x-1/2 bg-gradient-to-b from-av-grad-1/40 via-av-grad-2/30 to-av-grad-3/40 md:block" />
        <div className="space-y-4">
          {LAYERS.map((l, i) => (
            <Reveal key={l.name} delay={i * 0.06}>
              <div
                className={`flex items-center gap-5 rounded-2xl border border-white/[0.06] bg-av-surface/40 p-5 backdrop-blur-sm md:w-[calc(50%-1.5rem)] ${
                  i % 2 === 0 ? "md:mr-auto" : "md:ml-auto"
                }`}
              >
                <div className="flex h-12 w-12 flex-shrink-0 items-center justify-center rounded-xl bg-av-gradient/[0.12] ring-1 ring-inset ring-av-grad-2/20">
                  <l.icon className="h-5 w-5 text-av-violet" />
                </div>
                <div>
                  <div className="font-satoshi text-base font-bold text-av-fog">{l.name}</div>
                  <div className="text-sm text-av-mist">{l.desc}</div>
                </div>
                <span className="ml-auto font-satoshi text-sm font-bold text-av-faint">0{i + 1}</span>
              </div>
            </Reveal>
          ))}
        </div>
      </div>
    </SectionShell>
  );
}
