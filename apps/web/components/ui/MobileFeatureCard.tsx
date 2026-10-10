"use client";

import { motion } from "framer-motion";
import type { ComponentType, ReactNode } from "react";

// Mobile-only replacement for the desktop 3D scenes (KnowledgeSphere,
// LivingKnowledgeNetwork, IntelligenceCore's desktop graph) — phones never
// download or render three.js at all (see Hero/Problem/IntelligenceCore's
// `resolved && !isMobile` gating), so this is what they see instead: a real
// glassmorphism content card rather than a decorative blob, with a
// press/tap effect standing in for desktop's hover (touch has no hover).
export function MobileFeatureCard({
  icon: Icon,
  eyebrow,
  headline,
  body,
  gradient,
  className = "",
}: {
  icon: ComponentType<{ size?: number; className?: string }>;
  eyebrow: string;
  headline: ReactNode;
  body: string;
  // Tailwind gradient stop classes, e.g. "from-brand-mint/30 via-action-primary/20 to-transparent"
  gradient: string;
  className?: string;
}) {
  return (
    <motion.div
      whileTap={{ scale: 0.97 }}
      transition={{ duration: 0.15 }}
      className={`group relative overflow-hidden rounded-3xl border border-brand-white/10 bg-brand-white/[0.04] p-6 backdrop-blur-xl active:border-brand-white/20 ${className}`}
    >
      <div className={`pointer-events-none absolute inset-0 bg-gradient-to-br opacity-60 transition-opacity duration-300 group-active:opacity-90 ${gradient}`} />
      <div className="relative z-10">
        <span className="flex h-10 w-10 items-center justify-center rounded-xl border border-brand-white/10 bg-brand-white/[0.06] text-brand-white">
          <Icon size={18} />
        </span>
        <span className="mt-4 block text-[10px] font-bold uppercase tracking-[0.2em] text-brand-white/50">
          {eyebrow}
        </span>
        <div className="mt-1.5 font-display text-2xl font-bold tracking-tight text-brand-white">
          {headline}
        </div>
        <p className="mt-2 text-sm leading-relaxed text-brand-white/60">{body}</p>
      </div>
    </motion.div>
  );
}
export default MobileFeatureCard;
