"use client";

import { motion } from "framer-motion";
import { User, Users, Landmark, ArrowRight } from "lucide-react";

const SCOPES = [
  {
    icon: User,
    num: "01",
    label: "Individuals",
    title: "Your Second Brain",
    desc: "Index personal files, sync conversations, and search your own history. Retrieve decisions you made months ago instantly.",
    bullets: ["Personal knowledge base", "Private index isolation", "Context-aware summarization"],
  },
  {
    icon: Users,
    num: "02",
    label: "Teams",
    title: "Collective Memory",
    desc: "Share knowledge spaces, collaborate on incident timelines, and build an on-demand wiki that updates automatically.",
    bullets: ["Knowledge space sharing", "Conflict tracking & merges", "Seamless onboarding"],
  },
  {
    icon: Landmark,
    num: "03",
    label: "Organizations",
    title: "Intelligence Infrastructure",
    desc: "Deploy on-premise or cloud, connect cross-departmental SaaS apps, and mirror source permissions in real-time under strict RLS.",
    bullets: ["OIDC & SCIM provisioning", "Row-Level Security (RLS)", "Audit trail & billing metering"],
  },
];

export function Audience() {
  return (
    <section className="relative overflow-hidden bg-[#0A0A0F] py-24 sm:py-32">
      <div className="absolute right-0 top-1/3 h-96 w-96 rounded-full bg-[#8A5CF6]/3 blur-[120px] pointer-events-none" />

      <div className="relative z-10 mx-auto max-w-7xl px-6 md:px-10">
        <div className="mb-16 text-center">
          <span className="text-[10px] font-bold uppercase tracking-[0.25em] text-[#3D9BFF]">
            Platform Scopes
          </span>
          <h2 className="mt-4 font-display text-3xl font-semibold leading-tight text-white sm:text-4xl">
            Scaled for every layer
          </h2>
        </div>

        {/* 3 Column Layout */}
        <div className="grid grid-cols-1 lg:grid-cols-3 gap-8">
          {SCOPES.map((scope, idx) => {
            const Icon = scope.icon;
            return (
              <motion.div
                key={scope.label}
                initial={{ opacity: 0, y: 20 }}
                whileInView={{ opacity: 1, y: 0 }}
                viewport={{ once: true }}
                transition={{ duration: 0.6, delay: idx * 0.1 }}
                className="relative flex flex-col justify-between rounded-[24px] border border-white/5 bg-[#11131A]/30 p-8 backdrop-blur-xl transition-all duration-300 hover:border-white/10"
              >
                <div>
                  <div className="flex items-center justify-between border-b border-white/5 pb-6">
                    <div className="flex h-10 w-10 items-center justify-center rounded-xl bg-white/[0.03] border border-white/5 text-[#3D9BFF]">
                      <Icon className="h-5 w-5" />
                    </div>
                    <span className="font-mono text-xs text-white/20">{scope.num}</span>
                  </div>

                  <h3 className="mt-6 text-xl font-semibold text-white">
                    {scope.title}
                  </h3>
                  <span className="text-[10px] font-bold uppercase tracking-wider text-[#8A5CF6] block mt-1">
                    {scope.label}
                  </span>

                  <p className="mt-4 text-xs leading-relaxed text-[#F5F6FA]/50">
                    {scope.desc}
                  </p>

                  <ul className="mt-6 space-y-2.5">
                    {scope.bullets.map((b) => (
                      <li key={b} className="flex items-center gap-2.5 text-xs text-white/70">
                        <span className="h-1.5 w-1.5 rounded-full bg-[#3D9BFF]" />
                        <span>{b}</span>
                      </li>
                    ))}
                  </ul>
                </div>

                <div className="mt-8 pt-6 border-t border-white/5">
                  <a href="/login" className="inline-flex items-center gap-2 text-xs font-semibold text-[#3D9BFF] hover:text-white transition-colors duration-200">
                    Learn more <ArrowRight className="h-3.5 w-3.5" />
                  </a>
                </div>
              </motion.div>
            );
          })}
        </div>
      </div>
    </section>
  );
}
