"use client";

import { motion } from "framer-motion";
import { Check, X } from "lucide-react";

const COMPARISONS = [
  {
    dimension: "Organizational Scope",
    legacy: "Siloed files, chats, JIRA, and emails that don't talk to each other.",
    arvix: "A single canonical knowledge graph representing your entire team's operational reality.",
  },
  {
    dimension: "Search Methodology",
    legacy: "Standard vector keyword matching returning hundreds of disconnected text passages.",
    arvix: "GraphRAG traversing multi-hop relationships to answer complex reasoning queries.",
  },
  {
    dimension: "Memory Consolidation",
    legacy: "Transitory chat history lists that forget context as soon as the session restarts.",
    arvix: "Multi-tier memory (working + long-term) with exponential decay based on usage.",
  },
  {
    dimension: "Factual Grounding",
    legacy: "Fictional hallucinations presenting unverified claims with zero evidence paths.",
    arvix: "Audited grounding score citations backed by raw SQL evidence trails.",
  },
  {
    dimension: "Tenant Isolation",
    legacy: "Standard application-level query filters susceptible to leakage bugs.",
    arvix: "Postgres Row-Level Security (RLS) policies enforcing separation at the db layer.",
  },
  {
    dimension: "Access Control Synchronicity",
    legacy: "Stale static lists mapping permissions manually, updating in days.",
    arvix: "Near-real-time permission mirroring updating file ACL bounds within 60 seconds.",
  },
];

export function WhyArvix() {
  return (
    <section className="relative overflow-hidden bg-[#0A0A0F] py-24 sm:py-32">
      <div className="absolute right-1/4 top-1/4 h-80 w-80 rounded-full bg-violet/3 blur-[120px] pointer-events-none" />

      <div className="relative z-10 mx-auto max-w-7xl px-6 md:px-10">
        <div className="mb-16 text-center">
          <span className="text-[10px] font-bold uppercase tracking-[0.25em] text-[#3D9BFF]">
            Platform Comparison
          </span>
          <h2 className="mt-4 font-display text-3xl font-semibold leading-tight text-white sm:text-4xl">
            Why Arvix
          </h2>
          <p className="mt-4 max-w-xl mx-auto text-sm leading-relaxed text-[#F5F6FA]/50">
            A structural comparison of traditional, fragmented data models against a unified, secure knowledge operating system.
          </p>
        </div>

        {/* Comparison grid */}
        <div className="space-y-6">
          {COMPARISONS.map((comp, idx) => (
            <motion.div
              key={comp.dimension}
              initial={{ opacity: 0, y: 12 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={{ once: true }}
              transition={{ duration: 0.5, delay: idx * 0.05 }}
              className="grid grid-cols-1 lg:grid-cols-12 gap-4 lg:gap-8 rounded-[20px] border border-white/5 bg-[#11131A]/30 p-6 md:p-8 backdrop-blur-md"
            >
              {/* Dimension label */}
              <div className="lg:col-span-3 flex flex-col justify-center">
                <span className="text-xs font-mono font-bold tracking-widest text-[#8A5CF6] uppercase">
                  {comp.dimension}
                </span>
              </div>
              
              {/* Legacy state */}
              <div className="lg:col-span-4 flex items-start gap-3.5">
                <X className="h-5 w-5 text-red-500/75 shrink-0 mt-0.5" />
                <div className="flex flex-col">
                  <span className="text-[10px] font-bold uppercase tracking-wider text-white/30">Fragmented State</span>
                  <p className="mt-1 text-xs leading-relaxed text-[#F5F6FA]/50">{comp.legacy}</p>
                </div>
              </div>

              {/* Arvix state */}
              <div className="lg:col-span-5 flex items-start gap-3.5 border-t lg:border-t-0 lg:border-l border-white/5 pt-4 lg:pt-0 lg:pl-8">
                <Check className="h-5 w-5 text-emerald-400 shrink-0 mt-0.5" />
                <div className="flex flex-col">
                  <span className="text-[10px] font-bold uppercase tracking-wider text-[#3D9BFF]">Arvix Architecture</span>
                  <p className="mt-1 text-xs leading-relaxed text-white/80">{comp.arvix}</p>
                </div>
              </div>
            </motion.div>
          ))}
        </div>
      </div>
    </section>
  );
}
