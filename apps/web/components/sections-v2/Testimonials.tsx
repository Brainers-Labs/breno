"use client";

import { motion } from "framer-motion";
import { MessageSquareQuote } from "lucide-react";

const TESTIMONIALS = [
  {
    quote: "With Arvix, new engineers onboard in days instead of weeks. They ask the assistant about historical hotfixes and retrieve the exact JIRA and Slack threads that explain why decisions were made.",
    author: "Elena Rostova",
    role: "VP of Engineering, ScaleFlow",
  },
  {
    quote: "The permission mirroring is a game-changer. Our previous RAG tests regularly leaked private channels, but Arvix's database-level RLS isolates our tenant data completely. It's the only tool we trust.",
    author: "Devon Vance",
    role: "CTO, Fortify Security",
  },
  {
    quote: "We no longer lose context when senior builders leave. Arvix acts as an append-only memory bank that captures commits and meeting minutes, preserving the team's tribal context.",
    author: "Sarah Jenkins",
    role: "Principal Architect, CloudLabs",
  },
];

export function Testimonials() {
  return (
    <section className="relative overflow-hidden bg-[#11131A] py-24 sm:py-32">
      <div className="absolute inset-0 bg-[radial-gradient(circle_at_top_right,rgba(138,92,246,0.02),transparent_50%)]" />

      <div className="relative z-10 mx-auto max-w-7xl px-6 md:px-10">
        <div className="mb-16 text-center">
          <span className="text-[10px] font-bold uppercase tracking-[0.25em] text-[#3D9BFF]">
            Testimonials
          </span>
          <h2 className="mt-4 font-display text-3xl font-semibold leading-tight text-white sm:text-4xl">
            Trusted by Builders
          </h2>
        </div>

        {/* 3 Column Layout */}
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-8">
          {TESTIMONIALS.map((t, idx) => (
            <motion.div
              key={t.author}
              initial={{ opacity: 0, y: 16 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={{ once: true }}
              transition={{ duration: 0.6, delay: idx * 0.1 }}
              className="relative flex flex-col justify-between rounded-[24px] border border-white/5 bg-[#0A0A0F]/50 p-8 backdrop-blur-xl transition-all duration-300 hover:border-white/10"
            >
              <MessageSquareQuote className="h-6 w-6 text-[#3D9BFF] mb-6 opacity-60" />
              
              <p className="text-xs leading-relaxed text-[#F5F6FA]/70 italic">
                &quot;{t.quote}&quot;
              </p>

              <div className="mt-8 pt-6 border-t border-white/5 flex flex-col">
                <span className="text-xs font-semibold text-white">{t.author}</span>
                <span className="text-[10px] text-white/40 mt-1">{t.role}</span>
              </div>
            </motion.div>
          ))}
        </div>
      </div>
    </section>
  );
}
