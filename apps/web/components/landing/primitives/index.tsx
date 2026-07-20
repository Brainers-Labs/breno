"use client";

import React from "react";
import { motion } from "framer-motion";
import Link from "next/link";
import { reveal, stagger, inView, ease } from "@/lib/landing/motion";

// ── Reveal ────────────────────────────────────────────────────────────────
// Scroll-triggered entrance. Wrap anything; it rises + sharpens once in view.
export function Reveal({
  children,
  className,
  delay = 0,
  as = "div",
}: {
  children: React.ReactNode;
  className?: string;
  delay?: number;
  as?: "div" | "span" | "li";
}) {
  const Comp = motion[as];
  return (
    <Comp
      className={className}
      variants={reveal}
      initial="hidden"
      whileInView="show"
      viewport={inView}
      transition={{ delay }}
    >
      {children}
    </Comp>
  );
}

// Stagger group: reveals children in a calm cascade.
export function RevealGroup({
  children,
  className,
  delayChildren = 0,
  staggerChildren = 0.08,
}: {
  children: React.ReactNode;
  className?: string;
  delayChildren?: number;
  staggerChildren?: number;
}) {
  return (
    <motion.div
      className={className}
      variants={stagger(delayChildren, staggerChildren)}
      initial="hidden"
      whileInView="show"
      viewport={inView}
    >
      {children}
    </motion.div>
  );
}

// ── SectionShell ────────────────────────────────────────────────────────────
// Consistent vertical rhythm + max width. Whitespace does the heavy lifting.
export function SectionShell({
  children,
  className = "",
  id,
}: {
  children: React.ReactNode;
  className?: string;
  id?: string;
}) {
  return (
    <section id={id} className={`relative mx-auto w-full max-w-6xl px-6 py-24 sm:py-32 lg:px-8 ${className}`}>
      {children}
    </section>
  );
}

// ── Eyebrow ───────────────────────────────────────────────────────────────
// Small uppercase label with a gradient dot — sets up each section quietly.
export function Eyebrow({ children }: { children: React.ReactNode }) {
  return (
    <span className="inline-flex items-center gap-2 text-xs font-medium uppercase tracking-[0.2em] text-av-mist">
      <span className="h-1.5 w-1.5 rounded-full bg-av-gradient" />
      {children}
    </span>
  );
}

// ── GradientText ────────────────────────────────────────────────────────────
export function GradientText({ children, className = "" }: { children: React.ReactNode; className?: string }) {
  return (
    <span className={`bg-av-gradient bg-clip-text text-transparent ${className}`}>{children}</span>
  );
}

// ── GlassCard ───────────────────────────────────────────────────────────────
// Restrained frosted panel: faint border, subtle surface, soft inner light.
export function GlassCard({
  children,
  className = "",
  hover = true,
}: {
  children: React.ReactNode;
  className?: string;
  hover?: boolean;
}) {
  return (
    <div
      className={`relative rounded-2xl border border-white/[0.06] bg-white/[0.02] backdrop-blur-sm ${
        hover ? "transition-colors duration-500 hover:border-white/[0.12] hover:bg-white/[0.04]" : ""
      } ${className}`}
    >
      {children}
    </div>
  );
}

// ── AmbientGlow ─────────────────────────────────────────────────────────────
// A single soft radial of brand hues. Purely decorative; pointer-events off.
export function AmbientGlow({ className = "" }: { className?: string }) {
  return (
    <div
      aria-hidden
      className={`pointer-events-none absolute -z-10 bg-av-glow blur-2xl ${className}`}
    />
  );
}

// ── GradientButton / GhostButton ─────────────────────────────────────────────
export function GradientButton({
  children,
  href,
  className = "",
  onClick,
}: {
  children: React.ReactNode;
  href?: string;
  className?: string;
  onClick?: () => void;
}) {
  const inner = (
    <motion.span
      whileHover={{ y: -1 }}
      whileTap={{ y: 0, scale: 0.99 }}
      transition={{ duration: 0.2, ease }}
      className={`group inline-flex items-center justify-center gap-2 rounded-full bg-av-gradient px-6 py-3 text-sm font-semibold text-white shadow-[0_8px_30px_-8px_rgba(99,102,241,0.6)] ${className}`}
    >
      {children}
    </motion.span>
  );
  return href ? <Link href={href}>{inner}</Link> : <button onClick={onClick}>{inner}</button>;
}

export function GhostButton({
  children,
  href,
  className = "",
}: {
  children: React.ReactNode;
  href?: string;
  className?: string;
}) {
  const inner = (
    <span
      className={`inline-flex items-center justify-center gap-2 rounded-full border border-white/10 px-6 py-3 text-sm font-semibold text-av-fog transition-colors duration-300 hover:border-white/20 hover:bg-white/[0.03] ${className}`}
    >
      {children}
    </span>
  );
  return href ? <Link href={href}>{inner}</Link> : <button>{inner}</button>;
}
