"use client";

import React from "react";
import { motion } from "framer-motion";
import { MessageSquare, FileText, Mail, GitBranch, Cloud, Calendar } from "lucide-react";
import { SectionShell, Eyebrow, GradientText, Reveal } from "../primitives";
import { LogoMark } from "../chrome/Logo";
import { ease } from "@/lib/landing/motion";

// Sources arranged on a circle, all flowing into the Arvix core at center.
const NODES = [
  { icon: MessageSquare, angle: -90 },
  { icon: FileText, angle: -30 },
  { icon: Mail, angle: 30 },
  { icon: GitBranch, angle: 90 },
  { icon: Cloud, angle: 150 },
  { icon: Calendar, angle: 210 },
];
const R = 150;

export function Solution() {
  return (
    <SectionShell id="solution">
      <div className="grid items-center gap-16 lg:grid-cols-2">
        <div>
          <Reveal>
            <Eyebrow>The solution</Eyebrow>
          </Reveal>
          <Reveal delay={0.05}>
            <h2 className="mt-5 font-satoshi text-[clamp(2rem,4.5vw,3.25rem)] font-bold leading-[1.05] tracking-[-0.02em] text-av-fog">
              Arvix makes it <GradientText>one connected mind.</GradientText>
            </h2>
          </Reveal>
          <Reveal delay={0.1}>
            <p className="mt-6 max-w-md text-lg leading-relaxed text-av-mist">
              Every source flows into a single living graph. Arvix understands what
              it means, links it to everything related, and keeps it current — so
              anything you've ever captured is one question away.
            </p>
          </Reveal>
          <Reveal delay={0.15}>
            <ul className="mt-8 space-y-3">
              {[
                "Everything becomes searchable — in plain language",
                "Everything becomes connected — across every tool",
                "Everything becomes actionable — grounded in sources",
              ].map((t) => (
                <li key={t} className="flex items-center gap-3 text-[15px] text-av-mist">
                  <span className="h-1.5 w-1.5 flex-shrink-0 rounded-full bg-av-gradient" />
                  {t}
                </li>
              ))}
            </ul>
          </Reveal>
        </div>

        {/* Convergence diagram */}
        <Reveal delay={0.1} className="relative mx-auto h-[420px] w-full max-w-[420px]">
          <div className="absolute left-1/2 top-1/2 h-64 w-64 -translate-x-1/2 -translate-y-1/2 rounded-full bg-av-glow blur-2xl" />
          <svg viewBox="0 0 420 420" className="absolute inset-0 h-full w-full">
            <defs>
              <linearGradient id="solEdge" x1="0" y1="0" x2="1" y2="1">
                <stop offset="0%" stopColor="#8A5CF6" />
                <stop offset="100%" stopColor="#3D9BFF" />
              </linearGradient>
            </defs>
            {NODES.map(({ angle }, i) => {
              const rad = (angle * Math.PI) / 180;
              const x = 210 + R * Math.cos(rad);
              const y = 210 + R * Math.sin(rad);
              return (
                <motion.line
                  key={i}
                  x1={x}
                  y1={y}
                  x2="210"
                  y2="210"
                  stroke="url(#solEdge)"
                  strokeWidth="1.5"
                  initial={{ pathLength: 0, opacity: 0 }}
                  whileInView={{ pathLength: 1, opacity: 0.5 }}
                  viewport={{ once: true }}
                  transition={{ duration: 0.9, ease, delay: 0.2 + i * 0.08 }}
                />
              );
            })}
          </svg>

          {NODES.map(({ icon: Icon, angle }, i) => {
            const rad = (angle * Math.PI) / 180;
            const x = 50 + 50 * Math.cos(rad);
            const y = 50 + 50 * Math.sin(rad);
            return (
              <motion.div
                key={i}
                initial={{ opacity: 0, scale: 0.8 }}
                whileInView={{ opacity: 1, scale: 1 }}
                viewport={{ once: true }}
                transition={{ duration: 0.5, ease, delay: 0.3 + i * 0.08 }}
                style={{ left: `${x}%`, top: `${y}%` }}
                className="absolute -translate-x-1/2 -translate-y-1/2"
              >
                <div className="flex h-11 w-11 items-center justify-center rounded-xl border border-white/[0.08] bg-av-surface/80 backdrop-blur-sm">
                  <Icon className="h-4.5 w-4.5 text-av-mist" />
                </div>
              </motion.div>
            );
          })}

          {/* Arvix core */}
          <motion.div
            initial={{ opacity: 0, scale: 0.6 }}
            whileInView={{ opacity: 1, scale: 1 }}
            viewport={{ once: true }}
            transition={{ duration: 0.6, ease, delay: 0.15 }}
            className="absolute left-1/2 top-1/2 -translate-x-1/2 -translate-y-1/2"
          >
            <div className="flex h-20 w-20 items-center justify-center rounded-2xl border border-white/10 bg-av-surface shadow-[0_0_60px_-10px_rgba(99,102,241,0.6)]">
              <LogoMark size={40} />
            </div>
          </motion.div>
        </Reveal>
      </div>
    </SectionShell>
  );
}
