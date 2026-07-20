"use client";

import { motion } from "framer-motion";
import { Network, Search, Brain, FileText, Volume2, Shield, Plug, Cpu, BarChart3, Lock, Layers } from "lucide-react";

const CAPABILITIES_LIST = [
  { icon: Network, title: "Temporal Knowledge Graph", desc: "Constructs a map of entities (people, projects, decisions) and tracking relationships over time." },
  { icon: Search, title: "Hybrid Enterprise Search", desc: "Combines classic full-text indexing with semantic vector calculations to provide highly relevant results." },
  { icon: Brain, title: "Multi-Tier AI Memory", desc: "Saves interaction histories across working, long-term, and organizational tiers, decaying stale data dynamically." },
  { icon: FileText, title: "Document Intelligence", desc: "Ingests raw text, PDF, and docx formats, extracting structural tables, metadata, and summaries." },
  { icon: Volume2, title: "Meeting Minutes Extraction", desc: "Transforms audio recordings or text transcripts into action items and decision logs." },
  { icon: Shield, title: "Row-Level Tenancy Security", desc: "Enforces absolute tenant boundaries at the database level using Postgres RLS configurations." },
  { icon: Plug, title: "Out-of-the-Box Connectors", desc: "Syncs directly with Slack webhooks, GitHub commits, Notion databases, and Google Drive files in clicks." },
  { icon: Cpu, title: "Verifiable Reasoning Critic", desc: "Grades draft responses using an independent critic loop to prevent hallucinations before answering." },
  { icon: BarChart3, title: "Analytics & Usage Metering", desc: "Tracks prompt tokens, cache hits, average response latency, and usage metrics per tenant." },
  { icon: Lock, title: "RBAC & Permission Mirroring", desc: "Matches source application access levels (like private Slack channels) in near-real-time (within 60s)." },
  { icon: Layers, title: "GDPR Forensics & SCIM", desc: "Automates user provisioning and provides quick GDPR erasure/export scripts for compliance." },
];

export function Capabilities() {
  return (
    <section className="relative overflow-hidden bg-[#11131A] py-24 sm:py-32">
      <div className="absolute left-0 bottom-0 h-96 w-96 rounded-full bg-violet/3 blur-[120px] pointer-events-none" />

      <div className="relative z-10 mx-auto max-w-7xl px-6 md:px-10">
        <div className="mb-16 max-w-2xl">
          <span className="text-[10px] font-bold uppercase tracking-[0.25em] text-[#3D9BFF]">
            Features Matrix
          </span>
          <h2 className="mt-4 font-display text-3xl font-semibold leading-tight text-white sm:text-4xl">
            Engineered for corporate memory
          </h2>
          <p className="mt-4 text-sm leading-relaxed text-[#F5F6FA]/50">
            A comprehensive stack of capabilities built to organize, ground, and scale enterprise organizational intelligence.
          </p>
        </div>

        {/* Dynamic Grid */}
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-6">
          {CAPABILITIES_LIST.map((c, i) => {
            const Icon = c.icon;
            return (
              <motion.div
                key={c.title}
                initial={{ opacity: 0, y: 12 }}
                whileInView={{ opacity: 1, y: 0 }}
                viewport={{ once: true }}
                transition={{ duration: 0.5, delay: i * 0.05 }}
                className="rounded-2xl border border-white/5 bg-[#0A0A0F]/50 p-6 backdrop-blur-xl transition-all duration-300 hover:border-[#3D9BFF]/25 hover:bg-[#1B1E29]/30"
              >
                <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-white/[0.03] border border-white/5 text-white transition-colors duration-300">
                  <Icon className="h-4.5 w-4.5 text-[#3D9BFF]" />
                </div>
                
                <h3 className="mt-5 text-sm font-semibold text-white">
                  {c.title}
                </h3>
                
                <p className="mt-2.5 text-xs leading-relaxed text-[#F5F6FA]/50">
                  {c.desc}
                </p>
              </motion.div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
