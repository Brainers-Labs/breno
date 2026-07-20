"use client";

import React from "react";
import { Search, Network, Clock, Bot } from "lucide-react";
import { SectionShell, Eyebrow, GradientText, Reveal, GlassCard } from "../primitives";

// A restrained bento of product surfaces. Each panel is a styled placeholder
// mockup (no screenshots yet) that reads as a real app surface.
export function ProductShowcase() {
  return (
    <SectionShell id="product">
      <div className="mx-auto mb-16 max-w-2xl text-center">
        <Reveal>
          <Eyebrow>The product</Eyebrow>
        </Reveal>
        <Reveal delay={0.05}>
          <h2 className="mt-5 font-satoshi text-[clamp(2rem,4.5vw,3.25rem)] font-bold leading-[1.05] tracking-[-0.02em] text-av-fog">
            One surface for <GradientText>everything you know.</GradientText>
          </h2>
        </Reveal>
      </div>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-6 md:grid-rows-2">
        {/* Search — wide */}
        <Reveal className="md:col-span-4">
          <GlassCard className="h-full overflow-hidden p-6">
            <div className="flex items-center gap-2 text-av-fog">
              <Search className="h-4 w-4 text-av-violet" />
              <span className="font-satoshi text-sm font-bold">Ask anything</span>
            </div>
            <div className="mt-4 flex items-center gap-2 rounded-xl border border-white/[0.08] bg-av-canvas/60 px-4 py-3">
              <Search className="h-4 w-4 text-av-faint" />
              <span className="text-sm text-av-mist">What did we decide about Q3 pricing?</span>
              <span className="ml-auto h-4 w-px animate-pulse bg-av-grad-2" />
            </div>
            <div className="mt-4 space-y-2">
              <div className="rounded-lg border border-av-grad-2/20 bg-av-gradient/[0.06] p-3">
                <div className="h-2 w-3/4 rounded bg-white/15" />
                <div className="mt-2 h-2 w-full rounded bg-white/[0.07]" />
                <div className="mt-1.5 flex gap-1.5">
                  <span className="rounded bg-av-grad-1/20 px-1.5 py-0.5 text-[9px] text-av-violet">pricing-v3.pdf</span>
                  <span className="rounded bg-av-grad-3/20 px-1.5 py-0.5 text-[9px] text-av-cyan">standup · Jun 12</span>
                </div>
              </div>
            </div>
          </GlassCard>
        </Reveal>

        {/* Graph — tall */}
        <Reveal delay={0.05} className="md:col-span-2 md:row-span-2">
          <GlassCard className="relative h-full overflow-hidden p-6">
            <div className="flex items-center gap-2 text-av-fog">
              <Network className="h-4 w-4 text-av-cyan" />
              <span className="font-satoshi text-sm font-bold">Knowledge graph</span>
            </div>
            <div className="absolute inset-x-0 bottom-0 top-16">
              <div className="absolute inset-0 bg-av-glow opacity-60" />
              <svg viewBox="0 0 240 320" className="h-full w-full">
                <defs>
                  <linearGradient id="showEdge" x1="0" y1="0" x2="1" y2="1">
                    <stop offset="0%" stopColor="#8A5CF6" />
                    <stop offset="100%" stopColor="#3D9BFF" />
                  </linearGradient>
                </defs>
                {[[120,150,60,80],[120,150,190,70],[120,150,70,240],[120,150,180,250],[60,80,190,70]].map(([a,b,c,d],i)=>(
                  <line key={i} x1={a} y1={b} x2={c} y2={d} stroke="url(#showEdge)" strokeWidth="1" opacity="0.4"/>
                ))}
                {[[120,150,8],[60,80,5],[190,70,5],[70,240,5],[180,250,5]].map(([x,y,r],i)=>(
                  <circle key={i} cx={x} cy={y} r={r} fill={i===0?"url(#showEdge)":"#A78BFA"} opacity={i===0?1:0.85}/>
                ))}
              </svg>
            </div>
          </GlassCard>
        </Reveal>

        {/* Timeline */}
        <Reveal delay={0.1} className="md:col-span-2">
          <GlassCard className="h-full p-6">
            <div className="flex items-center gap-2 text-av-fog">
              <Clock className="h-4 w-4 text-av-emerald" />
              <span className="font-satoshi text-sm font-bold">Timeline</span>
            </div>
            <div className="mt-4 space-y-3">
              {[1, 2, 3].map((i) => (
                <div key={i} className="flex items-center gap-3">
                  <span className="h-2 w-2 rounded-full bg-av-gradient" />
                  <div className="h-2 flex-1 rounded bg-white/[0.07]" />
                </div>
              ))}
            </div>
          </GlassCard>
        </Reveal>

        {/* Agents */}
        <Reveal delay={0.15} className="md:col-span-2">
          <GlassCard className="h-full p-6">
            <div className="flex items-center gap-2 text-av-fog">
              <Bot className="h-4 w-4 text-av-pink" />
              <span className="font-satoshi text-sm font-bold">Agents</span>
            </div>
            <div className="mt-4 space-y-2">
              <div className="flex items-center gap-2 rounded-lg border border-white/[0.06] bg-white/[0.02] px-3 py-2">
                <span className="h-1.5 w-1.5 rounded-full bg-av-emerald" />
                <div className="h-2 w-2/3 rounded bg-white/10" />
              </div>
              <div className="flex items-center gap-2 rounded-lg border border-white/[0.06] bg-white/[0.02] px-3 py-2">
                <span className="h-1.5 w-1.5 rounded-full bg-av-amber" />
                <div className="h-2 w-1/2 rounded bg-white/10" />
              </div>
            </div>
          </GlassCard>
        </Reveal>
      </div>
    </SectionShell>
  );
}
