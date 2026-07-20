"use client";

import { motion } from "framer-motion";
import { Plug, Database, Network, Key, Bot, ShieldCheck } from "lucide-react";

const LAYERS = [
  { icon: Plug, title: "1. Capture Layer", desc: "Normalized events from Slack, GitHub, & Notion" },
  { icon: Database, title: "2. Storage Tier", desc: "PostgreSQL audit logs & Qdrant vector storage" },
  { icon: Network, title: "3. Knowledge Graph", desc: "FalkorDB / Neo4j entity & edge models" },
  { icon: Key, title: "4. Reasoning Engine", desc: "Context orchestrator & GraphRAG retrieval" },
  { icon: Bot, title: "5. Agent Runtime", desc: "Named workflow roles with outcome scoring" },
  { icon: ShieldCheck, title: "6. Action Executor", desc: "Safe human-in-the-loop triggers" },
];

export function Architecture() {
  return (
    <section className="relative overflow-hidden bg-[#11131A] py-24 sm:py-32">
      <div className="absolute inset-0 bg-[radial-gradient(circle_at_bottom_left,rgba(99,102,241,0.02),transparent_50%)]" />

      <div className="relative z-10 mx-auto max-w-7xl px-6 md:px-10">
        <div className="mb-16 text-center">
          <span className="text-[10px] font-bold uppercase tracking-[0.25em] text-[#3D9BFF]">
            Technical Blueprint
          </span>
          <h2 className="mt-4 font-display text-3xl font-semibold leading-tight text-white sm:text-4xl">
            Platform Architecture
          </h2>
          <p className="mt-4 max-w-xl mx-auto text-sm leading-relaxed text-[#F5F6FA]/50">
            A high-fidelity flow mapping ingestion and extraction paths, from raw input signals to secure, authorized system actions.
          </p>
        </div>

        {/* Technical Flow diagram */}
        <div className="relative mt-16 grid grid-cols-1 md:grid-cols-2 lg:grid-cols-3 gap-6 lg:gap-8">
          {LAYERS.map((layer, idx) => {
            const Icon = layer.icon;
            return (
              <motion.div
                key={layer.title}
                initial={{ opacity: 0, y: 16 }}
                whileInView={{ opacity: 1, y: 0 }}
                viewport={{ once: true }}
                transition={{ duration: 0.6, delay: idx * 0.1 }}
                className="relative rounded-2xl border border-white/5 bg-[#0A0A0F]/50 p-6 md:p-8 backdrop-blur-xl transition-all duration-300 hover:border-[#8A5CF6]/30"
              >
                {/* Visual tracer line between steps */}
                {idx < LAYERS.length - 1 && (
                  <div className="absolute right-0 top-1/2 hidden h-0.5 w-6 translate-x-3 bg-gradient-to-r from-[#8A5CF6]/40 to-transparent lg:block" />
                )}

                <div className="flex items-center gap-4">
                  <div className="flex h-11 w-11 items-center justify-center rounded-xl bg-white/[0.03] border border-white/5 text-[#3D9BFF]">
                    <Icon className="h-5 w-5" />
                  </div>
                  <div>
                    <h3 className="text-sm font-semibold text-white">
                      {layer.title}
                    </h3>
                    <p className="mt-1 text-xs leading-relaxed text-[#F5F6FA]/50">
                      {layer.desc}
                    </p>
                  </div>
                </div>
              </motion.div>
            );
          })}
        </div>

        {/* Animated flow connectors representation */}
        <div className="mt-12 rounded-[24px] border border-white/5 bg-[#0A0A0F]/30 p-6 flex items-center justify-center relative">
          <div className="absolute h-20 w-40 rounded-full bg-violet/5 blur-[50px]" />
          <div className="flex flex-col md:flex-row items-center gap-6 md:gap-12 text-[10px] text-white/40 font-mono relative z-10 text-center">
            <span className="flex items-center gap-1.5"><span className="h-2 w-2 rounded-full bg-[#8A5CF6] animate-pulse" /> Raw Event Bus Ingest</span>
            <span className="hidden md:inline">→</span>
            <span className="flex items-center gap-1.5"><span className="h-2 w-2 rounded-full bg-[#6366F1] animate-pulse" /> 14-Stage AI Workers</span>
            <span className="hidden md:inline">→</span>
            <span className="flex items-center gap-1.5"><span className="h-2 w-2 rounded-full bg-[#3D9BFF] animate-pulse" /> RLS Verified Context</span>
          </div>
        </div>
      </div>
    </section>
  );
}
