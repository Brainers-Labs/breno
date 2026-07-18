"use client";

import { motion } from "framer-motion";
import { AlertCircle, FileText, MessageSquare, AlertTriangle, Users, GitCommit } from "lucide-react";

const FRAGMENTS = [
  { icon: MessageSquare, label: "Slack thread", source: "Engineering channels", time: "2h ago", delay: 0.1, x: -80, y: -60 },
  { icon: FileText, label: "Notion wiki", source: "Stale architecture specs", time: "3 months ago", delay: 0.2, x: 90, y: -70 },
  { icon: GitCommit, label: "GitHub commit", source: "Auth protocol hotfix", time: "1 day ago", delay: 0.3, x: -110, y: 50 },
  { icon: AlertCircle, label: "Decision logs", source: "Unwritten meeting tribal context", time: "Lost on turnover", delay: 0.4, x: 100, y: 70 },
];

export function Problem() {
  return (
    <section className="relative overflow-hidden bg-[#11131A] py-24 sm:py-32">
      <div className="absolute inset-0 bg-[radial-gradient(circle_at_bottom_left,rgba(239,68,68,0.03),transparent_50%)]" />

      <div className="relative z-10 mx-auto max-w-7xl px-6 md:px-10">
        <div className="flex flex-col items-center text-center">
          <motion.span
            initial={{ opacity: 0, y: 10 }}
            whileInView={{ opacity: 1, y: 0 }}
            viewport={{ once: true }}
            className="inline-flex items-center gap-1.5 rounded-full border border-red-500/10 bg-red-500/5 px-3 py-1 text-[10px] font-bold uppercase tracking-widest text-red-400"
          >
            <AlertTriangle className="h-3.5 w-3.5" /> The Core Failure
          </motion.span>
          
          <h2 className="mt-6 max-w-3xl font-display text-3xl font-semibold leading-[1.15] tracking-tight text-[#FFFFFF] sm:text-4xl md:text-5xl">
            Your organization&apos;s memory is scattered across isolated islands.
          </h2>
          
          <p className="mt-6 max-w-xl text-base leading-relaxed text-[#F5F6FA]/50">
            Every SaaS tool holds a fragment of the truth. When apps do not talk to each other, engineers lose hours searching folders, and context disappears when teammates leave.
          </p>
        </div>

        {/* Visual Fragmentation Map */}
        <div className="relative mt-16 flex h-[350px] items-center justify-center overflow-hidden rounded-[24px] border border-white/5 bg-[#0A0A0F]/50 md:h-[450px]">
          <div className="absolute h-40 w-40 rounded-full bg-red-500/5 blur-[80px]" />
          
          {/* Central user searching (Confused search node) */}
          <motion.div
            animate={{ scale: [1, 1.05, 1], opacity: [0.6, 0.9, 0.6] }}
            transition={{ duration: 4, repeat: Infinity, ease: "easeInOut" }}
            className="relative z-10 flex flex-col items-center gap-2 rounded-2xl border border-red-500/20 bg-red-500/5 px-6 py-4 shadow-lg backdrop-blur-md"
          >
            <Users className="h-6 w-6 text-red-400" />
            <span className="font-mono text-xs text-red-300">Searching for &quot;Why was auth updated?&quot;</span>
          </motion.div>

          {/* Floating isolated fragments */}
          {FRAGMENTS.map((frag, idx) => {
            const Icon = frag.icon;
            return (
              <motion.div
                key={frag.label}
                initial={{ opacity: 0, scale: 0.8 }}
                whileInView={{
                  opacity: [0.4, 0.65, 0.4],
                  x: [frag.x, frag.x + (idx % 2 === 0 ? 5 : -5), frag.x],
                  y: [frag.y, frag.y + (idx % 2 === 0 ? -6 : 6), frag.y],
                  scale: 1,
                }}
                viewport={{ once: true }}
                transition={{
                  opacity: { duration: 4, repeat: Infinity, ease: "easeInOut", delay: frag.delay },
                  x: { duration: 6, repeat: Infinity, ease: "easeInOut", delay: frag.delay },
                  y: { duration: 6, repeat: Infinity, ease: "easeInOut", delay: frag.delay },
                  default: { duration: 0.8, delay: frag.delay }
                }}
                className="absolute flex flex-col items-start gap-1 rounded-xl border border-white/5 bg-[#1B1E29]/60 p-3 shadow-md backdrop-blur-sm"
              >
                <div className="flex items-center gap-2">
                  <Icon className="h-4 w-4 text-white/40" />
                  <span className="text-[11px] font-semibold text-white/70">{frag.label}</span>
                </div>
                <p className="text-[10px] text-white/40">{frag.source} · {frag.time}</p>
              </motion.div>
            );
          })}

          {/* Dotted lines indicating disconnection (broken search vectors) */}
          <svg className="pointer-events-none absolute inset-0 h-full w-full opacity-25" fill="none">
            {FRAGMENTS.map((frag, idx) => (
              <line
                key={`line-${idx}`}
                x1="240"
                y1="225"
                x2={240 + frag.x}
                y2={225 + frag.y}
                stroke="#EF4444"
                strokeWidth="1"
                strokeDasharray="4 8"
              />
            ))}
          </svg>
        </div>
      </div>
    </section>
  );
}
