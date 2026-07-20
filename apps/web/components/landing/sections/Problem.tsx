"use client";

import React from "react";
import { motion } from "framer-motion";
import { MessageSquare, FileText, Mail, GitBranch, Cloud, Users, Calendar, StickyNote } from "lucide-react";
import { SectionShell, Eyebrow, Reveal } from "../primitives";
import { ease } from "@/lib/landing/motion";

const SILOS = [
  { icon: MessageSquare, label: "Slack", x: "6%", y: "8%", d: 0 },
  { icon: FileText, label: "Docs", x: "70%", y: "0%", d: 0.1 },
  { icon: Mail, label: "Email", x: "38%", y: "24%", d: 0.2 },
  { icon: GitBranch, label: "GitHub", x: "84%", y: "34%", d: 0.15 },
  { icon: Cloud, label: "Drive", x: "0%", y: "48%", d: 0.25 },
  { icon: Calendar, label: "Meetings", x: "52%", y: "58%", d: 0.3 },
  { icon: StickyNote, label: "Notion", x: "24%", y: "70%", d: 0.35 },
  { icon: Users, label: "People", x: "78%", y: "72%", d: 0.2 },
];

export function Problem() {
  return (
    <SectionShell id="problem">
      <div className="mx-auto max-w-2xl text-center">
        <Reveal>
          <Eyebrow>The problem</Eyebrow>
        </Reveal>
        <Reveal delay={0.05}>
          <h2 className="mt-5 font-satoshi text-[clamp(2rem,4.5vw,3.25rem)] font-bold leading-[1.05] tracking-[-0.02em] text-av-fog">
            Your knowledge is everywhere.
            <br />
            <span className="text-av-faint">And nowhere.</span>
          </h2>
        </Reveal>
        <Reveal delay={0.1}>
          <p className="mx-auto mt-6 max-w-xl text-lg leading-relaxed text-av-mist">
            It's scattered across a dozen tools, buried in threads, trapped in
            people's heads. Answers exist — but finding, trusting, and connecting
            them is where the day goes.
          </p>
        </Reveal>
      </div>

      {/* Fragmentation field: disconnected, dim, drifting silos. */}
      <div className="relative mx-auto mt-16 h-[380px] max-w-4xl">
        {SILOS.map(({ icon: Icon, label, x, y, d }) => (
          <motion.div
            key={label}
            initial={{ opacity: 0, scale: 0.9 }}
            whileInView={{ opacity: 1, scale: 1 }}
            viewport={{ once: true }}
            transition={{ duration: 0.6, ease, delay: d }}
            style={{ left: x, top: y }}
            className="absolute"
          >
            <motion.div
              animate={{ y: [0, -8, 0] }}
              transition={{ duration: 5 + d * 4, repeat: Infinity, ease: "easeInOut" }}
              className="flex items-center gap-2.5 rounded-xl border border-white/[0.06] bg-av-surface/60 px-4 py-3 backdrop-blur-sm"
            >
              <Icon className="h-4 w-4 text-av-mist/60" />
              <span className="text-sm font-medium text-av-mist/70">{label}</span>
            </motion.div>
          </motion.div>
        ))}
        {/* Faint severed connections that never quite link up. */}
        <svg aria-hidden className="absolute inset-0 h-full w-full opacity-[0.12]">
          <line x1="12%" y1="16%" x2="42%" y2="30%" stroke="#6B7180" strokeWidth="1" strokeDasharray="3 6" />
          <line x1="74%" y1="10%" x2="86%" y2="40%" stroke="#6B7180" strokeWidth="1" strokeDasharray="3 6" />
          <line x1="28%" y1="74%" x2="56%" y2="62%" stroke="#6B7180" strokeWidth="1" strokeDasharray="3 6" />
        </svg>
      </div>
    </SectionShell>
  );
}
