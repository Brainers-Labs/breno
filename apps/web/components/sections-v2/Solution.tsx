"use client";

import { motion } from "framer-motion";
import { CheckCircle2, GitMerge, Search, Eye, Play } from "lucide-react";
import { SectionHeading } from "../ui/SectionHeading";

const FEATURES = [
  {
    icon: GitMerge,
    title: "Everything Connects",
    desc: "Draws directional links between files, chats, decisions, and people automatically, preserving organizational context.",
  },
  {
    icon: Search,
    title: "Everything Searchable",
    desc: "Combines keyword matching with semantic vector search (GraphRAG) to find clear answers, not just documents.",
  },
  {
    icon: Eye,
    title: "Everything Understandable",
    desc: "Explains *why* decisions were made, tracing reasoning logic back to verified evidence with absolute transparency.",
  },
  {
    icon: Play,
    title: "Everything Actionable",
    desc: "Enables autonomous workflows (weekly digests, security checks, alignment summaries) under direct human authorization.",
  },
];

export function Solution() {
  return (
    <section className="relative overflow-hidden bg-[#0A0A0F] py-24 sm:py-32">
      {/* Glow element */}
      <div className="absolute right-0 top-1/4 h-[350px] w-[350px] rounded-full bg-violet/5 blur-[120px] pointer-events-none" />

      <div className="relative z-10 mx-auto max-w-7xl px-6 md:px-10">
        <div className="flex flex-col items-center text-center mb-16">
          <motion.span
            initial={{ opacity: 0 }}
            whileInView={{ opacity: 1 }}
            viewport={{ once: true }}
            className="inline-flex items-center gap-1.5 rounded-full border border-violet/20 bg-violet/5 px-3 py-1 text-[10px] font-bold uppercase tracking-widest text-violet"
          >
            <CheckCircle2 className="h-3.5 w-3.5" /> Introducing Arvix
          </motion.span>
          
          <h2 className="mt-6 max-w-3xl font-display text-3xl font-semibold leading-[1.15] tracking-tight text-[#FFFFFF] sm:text-4xl md:text-5xl">
            A single, connected intelligence layer.
          </h2>
          
          <p className="mt-6 max-w-xl text-base leading-relaxed text-[#F5F6FA]/50">
            Arvix connects your existing application data into a single corporate memory. It resolves duplicate information and serves it to teams on a secure silver platter.
          </p>
        </div>

        {/* Feature Grid */}
        <div className="grid grid-cols-1 md:grid-cols-2 gap-6 lg:gap-8">
          {FEATURES.map((feat, i) => {
            const Icon = feat.icon;
            return (
              <motion.div
                key={feat.title}
                initial={{ opacity: 0, y: 20 }}
                whileInView={{ opacity: 1, y: 0 }}
                viewport={{ once: true }}
                transition={{ duration: 0.6, delay: i * 0.1 }}
                className="group relative rounded-[20px] border border-white/5 bg-[#11131A]/30 p-6 md:p-8 backdrop-blur-xl transition-all duration-300 hover:border-white/10 hover:bg-[#1B1E29]/20"
              >
                <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-gradient-to-br from-[#8A5CF6]/10 to-[#3D9BFF]/10 text-white transition-colors duration-300 group-hover:from-[#8A5CF6]/20 group-hover:to-[#3D9BFF]/20">
                  <Icon className="h-5 w-5 text-[#3D9BFF] transition-colors group-hover:text-white" />
                </div>
                
                <h3 className="mt-6 text-lg font-semibold text-[#FFFFFF]">
                  {feat.title}
                </h3>
                
                <p className="mt-3 text-sm leading-relaxed text-[#F5F6FA]/60">
                  {feat.desc}
                </p>
              </motion.div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
