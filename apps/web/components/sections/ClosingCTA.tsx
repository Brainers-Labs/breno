"use client";

import { motion } from "framer-motion";
import { ArrowRight } from "lucide-react";
import { Reveal } from "../ui/Reveal";

// The card's own fill IS the "Get Started" button's electric-gradient
// (violet -> electric -> neon) — per direct design feedback, replacing the
// prior vortex/dot-grid/scan-line composition with a single flat gradient,
// matching the reference's plain-gradient CTA card exactly.
export function ClosingCTA() {
  return (
    <section id="cta" className="relative overflow-hidden py-32 sm:py-44">
      <div className="absolute inset-0 bg-space" />

      <div className="mx-auto max-w-7xl px-6 lg:px-10">
        <motion.div
          initial={{ opacity: 0, y: 50 }}
          whileInView={{ opacity: 1, y: 0 }}
          viewport={{ once: true, amount: 0.4 }}
          transition={{ duration: 0.8 }}
          className="electric-gradient relative overflow-hidden rounded-[32px] border border-white/10 min-h-[440px] flex items-center justify-center px-8 py-20 shadow-[0_40px_120px_-40px_rgba(99,102,241,0.55)]"
        >
          {/* Arvix watermark — giant faint wordmark bleeding behind the copy,
              same idea as the reference's own faint brand-name watermark
              sitting inside its gradient card. */}
          <span className="pointer-events-none absolute inset-0 z-[5] hidden items-center justify-center select-none overflow-hidden lg:flex">
            <span className="text-[16rem] font-display font-black leading-none tracking-tighter text-white opacity-[0.1]">
              ARVIX
            </span>
          </span>

          {/* content — pure white / white-70, no muted grays */}
          <div className="relative z-10 mx-auto max-w-4xl text-center">
            <Reveal>
              <span className="inline-flex rounded-full border border-white/20 bg-white/[0.08] px-4 py-2 text-[11px] uppercase tracking-[0.25em] text-white/80">
                Ready to see Arvix in action?
              </span>
            </Reveal>

            <Reveal delay={0.1}>
              <h2 className="mt-8 text-balance text-5xl font-semibold leading-[1.05] tracking-tight text-white sm:text-6xl">
                Give your knowledge
                <br />
                a mind of its own.
              </h2>
            </Reveal>

            <Reveal delay={0.2}>
              <p className="mx-auto mt-8 max-w-3xl text-lg leading-relaxed text-white/80">
                Start free as an individual, scale to your whole
                organization. See Arvix working on your own
                knowledge — and discover what you've been missing.
              </p>
            </Reveal>

            <Reveal delay={0.3}>
              <div className="mt-12 flex flex-col items-center justify-center gap-4 sm:flex-row">
                <a
                  href="/login"
                  className="group inline-flex items-center gap-3 rounded-2xl bg-white px-8 py-4 text-sm font-semibold text-[#3730A3] shadow-[0_8px_30px_rgba(0,0,0,0.25)] transition-all duration-300 hover:scale-[1.03]"
                >
                  Get Started
                  <ArrowRight size={16} className="transition-transform duration-300 group-hover:translate-x-1" />
                </a>
              </div>
            </Reveal>
          </div>
        </motion.div>
      </div>
    </section>
  );
}