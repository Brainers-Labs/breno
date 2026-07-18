"use client";

import { motion, AnimatePresence } from "framer-motion";
import { useState } from "react";
import { LayoutDashboard, Network, MessageSquare, Bot, Settings, FileText, Database, ShieldCheck, HelpCircle } from "lucide-react";

type Tab = "dashboard" | "graph" | "ask" | "agents" | "settings";

const TABS: { id: Tab; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
  { id: "dashboard", label: "Dashboard", icon: LayoutDashboard },
  { id: "graph", label: "Knowledge Graph", icon: Network },
  { id: "ask", label: "Ask Assistant", icon: MessageSquare },
  { id: "agents", label: "Agent Runtime", icon: Bot },
  { id: "settings", label: "Governance & Settings", icon: Settings },
];

export function Showcase() {
  const [activeTab, setActiveTab] = useState<Tab>("dashboard");

  return (
    <section id="demo" className="relative bg-[#0A0A0F] py-24 sm:py-32">
      <div className="absolute left-1/4 top-1/3 h-96 w-96 rounded-full bg-violet/5 blur-[120px] pointer-events-none" />

      <div className="relative z-10 mx-auto max-w-7xl px-6 md:px-10">
        <div className="flex flex-col items-center text-center mb-12">
          <span className="text-[10px] font-bold uppercase tracking-[0.25em] text-[#3D9BFF]">
            Product Tour
          </span>
          <h2 className="mt-4 font-display text-3xl font-semibold leading-tight text-white sm:text-4xl md:text-5xl">
            Inside Arvix
          </h2>
          <p className="mt-4 max-w-xl text-sm leading-relaxed text-[#F5F6FA]/50">
            Explore the core workspaces engineered to map, verify, and leverage organizational memory.
          </p>
        </div>

        {/* Browser Chrome Container */}
        <div className="overflow-hidden rounded-[24px] border border-white/5 bg-[#11131A]/30 backdrop-blur-xl shadow-2xl">
          {/* Header Bar */}
          <div className="flex items-center justify-between border-b border-white/5 bg-[#0A0A0F]/60 px-6 py-4">
            <div className="flex items-center gap-3">
              <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-gradient-to-br from-[#8A5CF6] to-[#3D9BFF]">
                <Bot className="h-4 w-4 text-white" />
              </div>
              <span className="text-xs font-semibold text-white">arvix.local</span>
            </div>
            
            <div className="flex gap-2">
              <span className="h-3 w-3 rounded-full bg-white/5" />
              <span className="h-3 w-3 rounded-full bg-white/5" />
              <span className="h-3 w-3 rounded-full bg-white/5" />
            </div>
          </div>

          <div className="flex flex-col lg:flex-row h-auto lg:h-[620px]">
            {/* Sidebar Tabs */}
            <div className="w-full lg:w-[240px] border-b lg:border-b-0 lg:border-r border-white/5 bg-[#0A0A0F]/20 p-4 flex flex-row lg:flex-col gap-1.5 overflow-x-auto lg:overflow-x-visible">
              {TABS.map((tab) => {
                const Icon = tab.icon;
                const isActive = activeTab === tab.id;
                return (
                  <button
                    key={tab.id}
                    onClick={() => setActiveTab(tab.id)}
                    className={`flex items-center gap-3 rounded-xl px-4 py-3 text-xs font-semibold tracking-wide transition-all duration-200 shrink-0 select-none ${
                      isActive 
                        ? "bg-[#8A5CF6]/10 text-[#3D9BFF] border border-[#8A5CF6]/20" 
                        : "text-white/40 hover:text-white/60 hover:bg-white/[0.02]"
                    }`}
                  >
                    <Icon className="h-4 w-4" />
                    <span>{tab.label}</span>
                  </button>
                );
              })}
            </div>

            {/* Display screen */}
            <div className="flex-1 bg-[#0A0A0F]/40 p-6 overflow-y-auto">
              <AnimatePresence mode="wait">
                <motion.div
                  key={activeTab}
                  initial={{ opacity: 0, y: 10 }}
                  animate={{ opacity: 1, y: 0 }}
                  exit={{ opacity: 0, y: -10 }}
                  transition={{ duration: 0.3 }}
                  className="h-full"
                >
                  {activeTab === "dashboard" && <MockDashboard />}
                  {activeTab === "graph" && <MockGraph />}
                  {activeTab === "ask" && <MockAsk />}
                  {activeTab === "agents" && <MockAgents />}
                  {activeTab === "settings" && <MockSettings />}
                </motion.div>
              </AnimatePresence>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}

// ─── Browser Screen Components ─────────────────────────────────────

function MockDashboard() {
  const stats = [
    { title: "Knowledge Score", value: "96.4%", desc: "High validation corroboration" },
    { title: "Canonical Entities", value: "1,424", desc: "644 surface forms collapsed" },
    { title: "Evidence Sources", value: "842 docs", desc: "Slack, Notion, drive sync active" },
    { title: "Pending Conflicts", value: "3", desc: "Awaiting human-merge review" },
  ];

  return (
    <div className="space-y-6">
      <div className="rounded-2xl bg-gradient-to-r from-[#8A5CF6]/20 to-[#3D9BFF]/10 p-6 border border-[#8A5CF6]/10">
        <h3 className="text-lg font-semibold text-white">Good afternoon, team</h3>
        <p className="mt-1 text-xs text-white/50">Your organization&apos;s memory metrics at a glance.</p>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        {stats.map((s) => (
          <div key={s.title} className="rounded-xl border border-white/5 bg-[#11131A]/40 p-4">
            <span className="text-[10px] uppercase font-bold tracking-wider text-white/30">{s.title}</span>
            <h4 className="mt-2 text-2xl font-bold text-white">{s.value}</h4>
            <p className="mt-1 text-[10px] text-white/40">{s.desc}</p>
          </div>
        ))}
      </div>

      <div className="rounded-xl border border-white/5 bg-[#11131A]/20 p-4">
        <span className="text-xs font-semibold text-white block mb-3">Active Ingestion Pipelines</span>
        <div className="space-y-2">
          {["github-commits-main", "notion-product-specs", "slack-architects-channel"].map((ch) => (
            <div key={ch} className="flex items-center justify-between text-[11px] border-b border-white/5 pb-2 last:border-0 last:pb-0">
              <span className="font-mono text-white/60">{ch}</span>
              <span className="text-emerald-400 font-semibold uppercase text-[9px]">Ingesting delta checks</span>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function MockGraph() {
  const nodes = [
    { name: "Alice Chen", type: "Person", color: "border-[#3D9BFF]" },
    { name: "Authentication v2", type: "Project", color: "border-[#8A5CF6]" },
    { name: "Migration 023", type: "Decision", color: "border-emerald-500" },
    { name: "Security Audit Risk", type: "Risk", color: "border-red-500" },
  ];

  return (
    <div className="h-full flex flex-col justify-between">
      <div>
        <h3 className="text-sm font-semibold text-white">Intelligence Explorer</h3>
        <p className="text-xs text-white/40">Visualizing directional links between corporate entities.</p>
      </div>

      <div className="my-6 flex-1 rounded-xl border border-white/5 bg-[#0A0A0F]/60 flex items-center justify-center p-8 relative h-[300px]">
        {/* Node connections conceptual map */}
        <div className="absolute h-40 w-40 rounded-full bg-violet/5 blur-[50px]" />
        
        <div className="grid grid-cols-2 gap-8 relative z-10">
          {nodes.map((node) => (
            <div key={node.name} className={`rounded-xl border ${node.color} bg-[#11131A]/60 px-4 py-3 shadow-md flex flex-col items-center gap-1`}>
              <span className="text-[11px] font-semibold text-white">{node.name}</span>
              <span className="text-[9px] uppercase tracking-wider text-white/40">{node.type}</span>
            </div>
          ))}
        </div>
      </div>

      <div className="flex gap-4 text-[10px] text-white/40 justify-center">
        <span>● People (Blue)</span>
        <span>● Projects (Purple)</span>
        <span>● Decisions (Green)</span>
        <span>● Risks (Red)</span>
      </div>
    </div>
  );
}

function MockAsk() {
  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-white/5 bg-[#11131A]/40 p-4">
        <span className="text-[10px] font-mono text-white/30 uppercase">Query prompt</span>
        <p className="mt-1 text-sm text-white font-medium">Why was Row-Level Security added to the database?</p>
      </div>

      <div className="rounded-xl border border-[#8A5CF6]/20 bg-[#8A5CF6]/5 p-5 relative">
        <span className="absolute right-4 top-4 rounded-full bg-[#3D9BFF]/10 border border-[#3D9BFF]/20 px-2 py-0.5 text-[9px] font-mono text-[#3D9BFF]">
          Grounding score: 1.0
        </span>
        <span className="text-[10px] font-mono text-[#3D9BFF] uppercase block mb-2">Arvix Assistant</span>
        <p className="text-xs leading-relaxed text-white/80">
          Row-Level Security (RLS) was enabled in migration 023 as a defense-in-depth measure for tenant isolation. Policies restrict row visibilities using the app.current_org parameter configuration.
        </p>

        {/* Citations */}
        <div className="mt-4 pt-3 border-t border-white/5 flex flex-wrap gap-2 items-center">
          <span className="text-[10px] text-white/40 font-mono">Source Provenance:</span>
          {["023_row_level_security.sql", "sprint-24-architecture-notes"].map((doc) => (
            <span key={doc} className="inline-flex items-center gap-1 rounded border border-white/10 bg-white/[0.03] px-2 py-0.5 text-[9px] text-white/60 font-mono">
              <FileText className="h-3 w-3" /> {doc}
            </span>
          ))}
        </div>
      </div>
    </div>
  );
}

function MockAgents() {
  const agents = [
    { name: "DigestResearcher", status: "Active", task: "Compiling weekly delta logs", color: "text-emerald-400" },
    { name: "ComplianceAgent", status: "Idle", task: "GDPR foreclosure check complete", color: "text-white/40" },
    { name: "AuditLogger", status: "Active", task: "Syncing transaction hashes to outbox", color: "text-emerald-400" },
  ];

  return (
    <div className="space-y-4">
      <h3 className="text-sm font-semibold text-white">Active Background Agents</h3>
      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        {agents.map((a) => (
          <div key={a.name} className="rounded-xl border border-white/5 bg-[#11131A]/40 p-4">
            <Bot className="h-5 w-5 text-[#8A5CF6] mb-3" />
            <span className="text-xs font-semibold text-white block">{a.name}</span>
            <p className="mt-1 text-[10px] text-white/50">{a.task}</p>
            <div className="mt-3 flex items-center justify-between">
              <span className={`text-[9px] uppercase font-bold tracking-wider ${a.color}`}>{a.status}</span>
              <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

function MockSettings() {
  return (
    <div className="space-y-6">
      <div>
        <h3 className="text-sm font-semibold text-white">Governance Policies</h3>
        <p className="text-xs text-white/40">Access rights, OIDC identity, and token mappings.</p>
      </div>

      <div className="space-y-3">
        <div className="rounded-xl border border-white/5 bg-[#11131A]/40 p-4 flex items-center justify-between">
          <div className="flex items-center gap-3">
            <ShieldCheck className="h-5 w-5 text-emerald-400" />
            <div>
              <span className="text-xs font-semibold text-white block">Postgres RLS Policy Enforcement</span>
              <p className="text-[10px] text-white/40">Enforce tenant bounds on raw SQL calls</p>
            </div>
          </div>
          <span className="rounded-full bg-emerald-500/10 border border-emerald-500/20 px-2.5 py-0.5 text-[9px] font-semibold text-emerald-400 uppercase">ACTIVE</span>
        </div>

        <div className="rounded-xl border border-white/5 bg-[#11131A]/40 p-4 flex items-center justify-between">
          <div className="flex items-center gap-3">
            <Database className="h-5 w-5 text-[#3D9BFF]" />
            <div>
              <span className="text-xs font-semibold text-white block">Neo4j Graph Integration</span>
              <p className="text-[10px] text-white/40">Sync entity merges to graph index</p>
            </div>
          </div>
          <span className="rounded-full bg-emerald-500/10 border border-emerald-500/20 px-2.5 py-0.5 text-[9px] font-semibold text-emerald-400 uppercase">CONNECTED</span>
        </div>
      </div>
    </div>
  );
}
