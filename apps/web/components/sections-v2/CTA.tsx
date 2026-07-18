"use client";

import { motion } from "framer-motion";
import { ArrowUpRight } from "lucide-react";
import { MagneticButton } from "../ui/MagneticButton";

export function CTA() {
  return (
    <section className="relative overflow-hidden bg-[#11131A] py-24 sm:py-32">
      <div className="absolute inset-0 bg-[radial-gradient(circle_at_bottom,rgba(138,92,246,0.06),transparent_50%)]" />
      
      <div className="relative z-10 mx-auto max-w-5xl px-6 text-center">
        <motion.h2
          initial={{ opacity: 0, y: 16 }}
          whileInView={{ opacity: 1, y: 0 }}
          viewport={{ once: true }}
          transition={{ duration: 0.8 }}
          className="font-display text-4xl font-semibold leading-[1.1] tracking-tight text-white sm:text-5xl md:text-6xl"
        >
          Amplify your organization&apos;s collective intelligence.
        </motion.h2>
        
        <motion.p
          initial={{ opacity: 0, y: 16 }}
          whileInView={{ opacity: 1, y: 0 }}
          viewport={{ once: true }}
          transition={{ duration: 0.8, delay: 0.15 }}
          className="mt-6 mx-auto max-w-xl text-base leading-relaxed text-[#F5F6FA]/50"
        >
          Securely connect your workspace silos today. No data migration needed. Get answers, resolve dependencies, and act with confidence.
        </motion.p>

        <motion.div
          initial={{ opacity: 0, y: 12 }}
          whileInView={{ opacity: 1, y: 0 }}
          viewport={{ once: true }}
          transition={{ duration: 0.8, delay: 0.3 }}
          className="mt-10 flex flex-wrap justify-center gap-4"
        >
          <MagneticButton>
            <a
              href="/login"
              className="group relative inline-flex h-12 items-center justify-center overflow-hidden rounded-xl bg-gradient-to-r from-[#8A5CF6] to-[#3D9BFF] px-6 text-sm font-semibold text-white shadow-lg transition-transform duration-200 hover:scale-[1.02] active:scale-[0.98]"
            >
              <span className="relative z-10 flex items-center gap-2">
                Get Started <ArrowUpRight className="h-4 w-4 transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5" />
              </span>
            </a>
          </MagneticButton>

          <a
            href="#demo"
            className="inline-flex h-12 items-center justify-center rounded-xl border border-white/10 bg-white/[0.02] px-6 text-sm font-semibold text-white transition-colors duration-200 hover:bg-white/[0.06] hover:border-white/20 active:bg-white/[0.08]"
          >
            Schedule Demo
          </a>
        </motion.div>
      </div>
    </section>
  );
}
