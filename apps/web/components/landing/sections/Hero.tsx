"use client";

import React from "react";
import { motion } from "framer-motion";
import { ArrowRight, Sparkles } from "lucide-react";
import { GradientButton, GhostButton, GradientText, GlassCard } from "../primitives";
import { ease } from "@/lib/landing/motion";

export function Hero() {
  return (
    <section className="relative overflow-hidden pt-40 pb-24 sm:pt-48">
      {/* Ambient brand glow — the one gradient moment above the fold. */}
      <div aria-hidden className="pointer-events-none absolute inset-x-0 top-0 -z-10 h-[720px]">
        <div className="absolute left-1/2 top-[-120px] h-[640px] w-[900px] -translate-x-1/2 rounded-full bg-av-glow blur-2xl" />
        <div className="absolute inset-0 [mask-image:radial-gradient(60%_50%_at_50%_30%,#000,transparent)] bg-[linear-gradient(to_right,rgba(255,255,255,0.03)_1px,transparent_1px),linear-gradient(to_bottom,rgba(255,255,255,0.03)_1px,transparent_1px)] bg-[size:56px_56px]" />
      </div>

      <div className="mx-auto max-w-6xl px-6 lg:px-8">
        <div className="mx-auto max-w-3xl text-center">
          <motion.a
            href="#pipeline"
            initial={{ opacity: 0, y: 12 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.6, ease }}
            className="inline-flex items-center gap-2 rounded-full border border-white/10 bg-white/[0.03] px-4 py-1.5 text-xs font-medium text-av-mist backdrop-blur-sm transition-colors hover:border-white/20"
          >
            <Sparkles className="h-3.5 w-3.5 text-av-violet" />
            Introducing Arvix — the Intelligence OS
            <ArrowRight className="h-3.5 w-3.5" />
          </motion.a>

          <motion.h1
            initial={{ opacity: 0, y: 20, filter: "blur(8px)" }}
            animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
            transition={{ duration: 0.9, ease, delay: 0.08 }}
            className="mt-8 font-satoshi text-[clamp(2.75rem,7vw,5.5rem)] font-black leading-[0.98] tracking-[-0.03em] text-av-fog"
          >
            Your second brain.
            <br />
            <GradientText>Built for how you think.</GradientText>
          </motion.h1>

          <motion.p
            initial={{ opacity: 0, y: 16 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.8, ease, delay: 0.2 }}
            className="mx-auto mt-7 max-w-xl text-lg leading-relaxed text-av-mist"
          >
            Arvix is an Intelligence Operating System — it captures everything you
            read, hear, and decide, connects it into living knowledge, and reasons
            over it so people and organizations can think clearer and move faster.
          </motion.p>

          <motion.div
            initial={{ opacity: 0, y: 16 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.8, ease, delay: 0.3 }}
            className="mt-10 flex flex-col items-center justify-center gap-3 sm:flex-row"
          >
            <GradientButton href="/register">
              Get started <ArrowRight className="h-4 w-4" />
            </GradientButton>
            <GhostButton href="#pipeline">See how it works</GhostButton>
          </motion.div>
          <motion.p
            initial={{ opacity: 0 }}
            animate={{ opacity: 1 }}
            transition={{ duration: 1, ease, delay: 0.5 }}
            className="mt-5 text-xs text-av-faint"
          >
            For individuals · teams · organizations — no credit card required.
          </motion.p>
        </div>

        {/* Product visualization — a placeholder app frame. Swap for real mockup. */}
        <motion.div
          initial={{ opacity: 0, y: 40, filter: "blur(10px)" }}
          animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
          transition={{ duration: 1.1, ease, delay: 0.4 }}
          className="relative mx-auto mt-20 max-w-5xl"
        >
          <div className="absolute -inset-x-16 -top-10 bottom-0 -z-10 bg-av-glow blur-2xl" />
          <GlassCard hover={false} className="overflow-hidden p-2 shadow-[0_40px_120px_-40px_rgba(99,102,241,0.4)]">
            <div className="rounded-xl border border-white/[0.06] bg-av-surface/80">
              {/* window chrome */}
              <div className="flex items-center gap-2 border-b border-white/[0.06] px-4 py-3">
                <span className="h-2.5 w-2.5 rounded-full bg-white/15" />
                <span className="h-2.5 w-2.5 rounded-full bg-white/15" />
                <span className="h-2.5 w-2.5 rounded-full bg-white/15" />
                <span className="ml-3 h-5 w-64 rounded-md bg-white/[0.04]" />
              </div>
              {/* faux app: sidebar + graph + panels */}
              <div className="grid grid-cols-12 gap-3 p-3 sm:p-4">
                <div className="col-span-3 hidden space-y-2 sm:block">
                  {[...Array(6)].map((_, i) => (
                    <div
                      key={i}
                      className={`h-8 rounded-lg ${i === 1 ? "bg-av-gradient/20 border border-av-grad-2/30" : "bg-white/[0.03]"}`}
                    />
                  ))}
                </div>
                <div className="col-span-12 sm:col-span-6">
                  <div className="relative h-64 overflow-hidden rounded-xl border border-white/[0.06] bg-av-canvas/60">
                    <div className="absolute inset-0 bg-av-glow opacity-70" />
                    {/* knowledge-graph nodes */}
                    <svg viewBox="0 0 400 260" className="absolute inset-0 h-full w-full">
                      <defs>
                        <linearGradient id="heroEdge" x1="0" y1="0" x2="1" y2="1">
                          <stop offset="0%" stopColor="#8A5CF6" />
                          <stop offset="100%" stopColor="#3D9BFF" />
                        </linearGradient>
                      </defs>
                      {[
                        [200, 130, 110, 60],
                        [200, 130, 300, 80],
                        [200, 130, 120, 200],
                        [200, 130, 310, 190],
                        [110, 60, 300, 80],
                      ].map(([x1, y1, x2, y2], i) => (
                        <line key={i} x1={x1} y1={y1} x2={x2} y2={y2} stroke="url(#heroEdge)" strokeWidth="1" opacity="0.4" />
                      ))}
                      {[
                        [200, 130, 7],
                        [110, 60, 4],
                        [300, 80, 4],
                        [120, 200, 4],
                        [310, 190, 4],
                      ].map(([x, y, r], i) => (
                        <circle key={i} cx={x} cy={y} r={r} fill={i === 0 ? "url(#heroEdge)" : "#A78BFA"} opacity={i === 0 ? 1 : 0.8} />
                      ))}
                    </svg>
                  </div>
                </div>
                <div className="col-span-12 space-y-2 sm:col-span-3">
                  {[...Array(3)].map((_, i) => (
                    <div key={i} className="rounded-xl border border-white/[0.06] bg-white/[0.02] p-3">
                      <div className="h-2 w-16 rounded bg-white/10" />
                      <div className="mt-2 h-2 w-full rounded bg-white/[0.06]" />
                      <div className="mt-1.5 h-2 w-2/3 rounded bg-white/[0.06]" />
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </GlassCard>
        </motion.div>
      </div>
    </section>
  );
}
