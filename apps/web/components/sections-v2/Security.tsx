"use client";

import { motion } from "framer-motion";
import { Shield, Key, Eye, ClipboardList } from "lucide-react";

const PILLARS = [
  {
    icon: Shield,
    title: "Database Row-Level Security",
    desc: "Every query is scoped through Postgres RLS policies, ensuring tenant data remains separated at the database layer.",
  },
  {
    icon: Key,
    title: "Access Permission Mirroring",
    desc: "Synchronizes file access boundaries in near-real-time (within 60s) to match source application constraints.",
  },
  {
    icon: Eye,
    title: "Data Encryption Standard",
    desc: "Protects sensitive raw events using AES-256 encryption at rest and TLS 1.3 / mTLS encryption in transit.",
  },
  {
    icon: ClipboardList,
    title: "Forensic Audit Logging",
    desc: "Maintains tamper-evident records of all read/write activities and LLM calls in audit tables.",
  },
];

export function Security() {
  return (
    <section className="relative overflow-hidden bg-[#0A0A0F] py-24 sm:py-32">
      <div className="absolute left-1/3 top-1/4 h-96 w-96 rounded-full bg-violet/3 blur-[120px] pointer-events-none" />

      <div className="relative z-10 mx-auto max-w-7xl px-6 md:px-10">
        <div className="mb-16">
          <span className="text-[10px] font-bold uppercase tracking-[0.25em] text-[#3D9BFF]">
            Security & Trust
          </span>
          <h2 className="mt-4 font-display text-3xl font-semibold leading-tight text-white sm:text-4xl">
            Enterprise Ready Security
          </h2>
          <p className="mt-4 max-w-xl text-sm leading-relaxed text-[#F5F6FA]/50">
            Arvix is built on zero-trust principles. We ensure your corporate memory is accessible only to verified employees.
          </p>
        </div>

        {/* Pillars Grid */}
        <div className="grid grid-cols-1 md:grid-cols-2 gap-6 lg:gap-8">
          {PILLARS.map((p, idx) => {
            const Icon = p.icon;
            return (
              <motion.div
                key={p.title}
                initial={{ opacity: 0, y: 12 }}
                whileInView={{ opacity: 1, y: 0 }}
                viewport={{ once: true }}
                transition={{ duration: 0.5, delay: idx * 0.1 }}
                className="group relative rounded-[20px] border border-white/5 bg-[#11131A]/30 p-6 md:p-8 backdrop-blur-md transition-all duration-300 hover:border-white/10"
              >
                <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-white/[0.03] border border-white/5 text-[#3D9BFF] transition-all duration-300 group-hover:bg-[#3D9BFF]/10 group-hover:text-white">
                  <Icon className="h-4.5 w-4.5" />
                </div>
                
                <h3 className="mt-5 text-sm font-semibold text-white">
                  {p.title}
                </h3>
                
                <p className="mt-2 text-xs leading-relaxed text-[#F5F6FA]/50">
                  {p.desc}
                </p>
              </motion.div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
