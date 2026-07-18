"use client";

import { motion, AnimatePresence } from "framer-motion";
import { useState, useEffect } from "react";
import { Download, Brain, GitBranch, Key, Check } from "lucide-react";

const STAGES = [
  {
    id: "capture",
    num: "01",
    label: "Capture",
    title: "Multi-Source Normalization",
    desc: "Ingests chats, commits, documents, and transcripts via continuous webhook pollers, converting them into standard schema events.",
    icon: Download,
  },
  {
    id: "understand",
    num: "02",
    label: "Understand",
    title: "LLM Structured Extraction",
    desc: "Stateless extraction workers parse documents, resolving people, decisions, and risks with associated raw evidence spans.",
    icon: Brain,
  },
  {
    id: "connect",
    num: "03",
    label: "Connect",
    title: "Entity & Relationship Mapping",
    desc: "Merges duplicate entity profiles, resolves structural dependencies, and writes nodes and edges to the Neo4j Graph.",
    icon: GitBranch,
  },
  {
    id: "reason",
    num: "04",
    label: "Reason",
    title: "GraphRAG Grounding",
    desc: "Executes multi-hop semantic queries, assembling context files under strict token budgets to prevent hallucinations.",
    icon: Key,
  },
  {
    id: "act",
    num: "05",
    label: "Act",
    title: "Human-Authorized Actions",
    desc: "AI agents propose plans (like weekly digests) which are held at the human approval gate before running on external systems.",
    icon: Check,
  },
];

export function Pipeline() {
  const [activeStage, setActiveStage] = useState(0);

  // Auto scroll stages
  useEffect(() => {
    const timer = setInterval(() => {
      setActiveStage((prev) => (prev + 1) % STAGES.length);
    }, 4500);
    return () => clearInterval(timer);
  }, []);

  const current = STAGES[activeStage];
  const Icon = current.icon;

  return (
    <section className="relative overflow-hidden bg-[#11131A] py-24 sm:py-32">
      <div className="absolute inset-0 bg-[radial-gradient(circle_at_top_right,rgba(99,102,241,0.02),transparent_50%)]" />

      <div className="relative z-10 mx-auto max-w-7xl px-6 md:px-10">
        <div className="mb-16">
          <span className="text-[10px] font-bold uppercase tracking-[0.25em] text-[#8A5CF6]">
            System Architecture
          </span>
          <h2 className="mt-4 font-display text-3xl font-semibold leading-tight text-white sm:text-4xl md:text-5xl">
            The Intelligence Pipeline
          </h2>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-12 gap-12 lg:gap-16 items-center">
          {/* Left: Interactive list */}
          <div className="lg:col-span-5 flex flex-col gap-2">
            {STAGES.map((stage, i) => {
              const StageIcon = stage.icon;
              const isActive = activeStage === i;
              return (
                <button
                  key={stage.id}
                  onClick={() => setActiveStage(i)}
                  className={`group flex items-start gap-4 rounded-2xl p-4 text-left transition-all duration-300 ${
                    isActive 
                      ? "border border-white/10 bg-[#1B1E29]/60 shadow-[0_0_30px_rgba(138,92,246,0.05)]" 
                      : "border border-transparent hover:bg-white/[0.02]"
                  }`}
                >
                  <span className={`text-xs font-mono font-bold tracking-widest transition-colors ${
                    isActive ? "text-[#3D9BFF]" : "text-white/20 group-hover:text-white/40"
                  }`}>
                    {stage.num}
                  </span>
                  
                  <div className="flex-1">
                    <span className={`text-xs font-bold uppercase tracking-wider transition-colors ${
                      isActive ? "text-[#F5F6FA]" : "text-white/40 group-hover:text-white/60"
                    }`}>
                      {stage.label}
                    </span>
                    {isActive && (
                      <motion.div
                        initial={{ opacity: 0, height: 0 }}
                        animate={{ opacity: 1, height: "auto" }}
                        transition={{ duration: 0.3 }}
                        className="mt-2"
                      >
                        <h4 className="text-sm font-semibold text-[#3D9BFF]">{stage.title}</h4>
                        <p className="mt-1.5 text-xs leading-relaxed text-[#F5F6FA]/55">{stage.desc}</p>
                      </motion.div>
                    )}
                  </div>
                  
                  <div className={`flex h-8 w-8 items-center justify-center rounded-lg border transition-colors ${
                    isActive 
                      ? "border-[#8A5CF6]/30 bg-[#8A5CF6]/10 text-[#8A5CF6]" 
                      : "border-white/5 bg-transparent text-white/20 group-hover:text-white/40"
                  }`}>
                    <StageIcon className="h-4 w-4" />
                  </div>
                </button>
              );
            })}
          </div>

          {/* Right: Dynamic Visualizer */}
          <div className="lg:col-span-7 flex justify-center">
            <div className="relative h-[360px] w-full max-w-[560px] overflow-hidden rounded-[24px] border border-white/5 bg-[#0A0A0F]/80 p-6 md:p-8 shadow-2xl backdrop-blur-xl">
              {/* Inner ambient glows */}
              <div className="absolute top-0 right-0 h-48 w-48 rounded-full bg-violet/5 blur-[80px]" />
              
              <AnimatePresence mode="wait">
                <motion.div
                  key={current.id}
                  initial={{ opacity: 0, scale: 0.96 }}
                  animate={{ opacity: 1, scale: 1 }}
                  exit={{ opacity: 0, scale: 1.04 }}
                  transition={{ duration: 0.4 }}
                  className="h-full flex flex-col justify-between"
                >
                  <div className="flex items-center justify-between border-b border-white/5 pb-4">
                    <div className="flex items-center gap-3">
                      <div className="flex h-9 w-9 items-center justify-center rounded-lg border border-white/10 bg-white/[0.04]">
                        <Icon className="h-4.5 w-4.5 text-[#3D9BFF]" />
                      </div>
                      <div>
                        <h4 className="text-sm font-semibold text-white">{current.title}</h4>
                        <p className="text-[10px] text-white/40 font-mono">Stage {current.num} / Engine Exec</p>
                      </div>
                    </div>
                    <span className="rounded-full bg-emerald-500/10 border border-emerald-500/20 px-2 py-0.5 text-[10px] font-medium text-emerald-400">
                      Live
                    </span>
                  </div>

                  {/* Specific Interactive Animations matching the stages */}
                  <div className="flex-1 flex items-center justify-center py-6">
                    {current.id === "capture" && <CaptureAnim />}
                    {current.id === "understand" && <UnderstandAnim />}
                    {current.id === "connect" && <ConnectAnim />}
                    {current.id === "reason" && <ReasonAnim />}
                    {current.id === "act" && <ActAnim />}
                  </div>

                  <div className="border-t border-white/5 pt-3 flex items-center justify-between text-[10px] text-white/30 font-mono">
                    <span>Audit Status: SEC-COMPLIANT</span>
                    <span>Tokens: STABLE</span>
                  </div>
                </motion.div>
              </AnimatePresence>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}

// ─── Component Animations ──────────────────────────────────────────

function CaptureAnim() {
  const sources = ["Slack", "GitHub", "Notion", "Drive"];
  return (
    <div className="flex flex-col items-center gap-4 w-full">
      <div className="flex gap-4">
        {sources.map((s, idx) => (
          <motion.div
            key={s}
            animate={{ y: [0, -6, 0] }}
            transition={{ duration: 2, repeat: Infinity, delay: idx * 0.2 }}
            className="rounded-lg border border-white/5 bg-[#1B1E29]/60 px-3 py-1.5 text-[10px] text-white/60 font-semibold"
          >
            {s}
          </motion.div>
        ))}
      </div>
      <div className="h-8 border-l border-dashed border-[#3D9BFF]/50" />
      <motion.div
        animate={{ scale: [1, 1.05, 1], boxShadow: ["0 0 10px rgba(138,92,246,0.1)", "0 0 25px rgba(138,92,246,0.3)", "0 0 10px rgba(138,92,246,0.1)"] }}
        transition={{ duration: 3, repeat: Infinity }}
        className="rounded-xl border border-[#8A5CF6]/30 bg-[#8A5CF6]/10 px-5 py-2 text-xs text-white font-mono"
      >
        CanonicalEvent.json
      </motion.div>
    </div>
  );
}

function UnderstandAnim() {
  return (
    <div className="flex flex-col gap-2 w-full max-w-[320px] font-mono text-[10px] text-white/60">
      <div className="rounded-lg border border-white/5 bg-[#11131A]/60 p-3">
        <span className="text-[#3D9BFF]">text_chunk:</span>
        <p className="mt-1 text-white/80 leading-normal">
          &quot;We decided to upgrade the database schema on July 18, 2026. <span className="rounded bg-[#8A5CF6]/20 border border-[#8A5CF6]/40 px-1 text-white">Alice</span> is leading this hotfix.&quot;
        </p>
      </div>
      <div className="flex justify-between items-center px-2">
        <span>↓ Extraction Parser</span>
        <span className="text-[#3D9BFF] animate-pulse">Running</span>
      </div>
      <div className="rounded-lg border border-[#8A5CF6]/20 bg-[#8A5CF6]/5 p-3 flex flex-wrap gap-2">
        <span className="rounded-md border border-[#8A5CF6]/20 bg-[#8A5CF6]/10 px-2 py-0.5 text-white text-[9px]">PERSON: Alice</span>
        <span className="rounded-md border border-emerald-500/20 bg-emerald-500/10 px-2 py-0.5 text-white text-[9px]">DECISION: Upgrade Schema</span>
      </div>
    </div>
  );
}

function ConnectAnim() {
  return (
    <div className="relative flex items-center justify-center h-full w-full">
      <motion.div
        animate={{ rotate: 360 }}
        transition={{ duration: 15, repeat: Infinity, ease: "linear" }}
        className="absolute h-36 w-36 rounded-full border border-white/5 border-dashed"
      />
      {/* Node 1 */}
      <div className="absolute left-[40%] top-[30%] flex h-8 w-8 items-center justify-center rounded-full border border-[#8A5CF6]/30 bg-[#8A5CF6]/10 text-white font-mono text-[9px]">
        A1
      </div>
      {/* Node 2 */}
      <div className="absolute right-[35%] bottom-[35%] flex h-8 w-8 items-center justify-center rounded-full border border-[#3D9BFF]/30 bg-[#3D9BFF]/10 text-white font-mono text-[9px]">
        A2
      </div>
      {/* Dynamic connecting edge */}
      <motion.div
        initial={{ scaleX: 0 }}
        animate={{ scaleX: 1 }}
        transition={{ duration: 1.5, repeat: Infinity }}
        style={{ transformOrigin: "left center" }}
        className="absolute left-[45%] top-[45%] w-[42px] h-0.5 bg-gradient-to-r from-[#8A5CF6] to-[#3D9BFF]"
      />
      <span className="absolute bottom-2 text-[10px] text-white/40">Canonical merge decision decided</span>
    </div>
  );
}

function ReasonAnim() {
  return (
    <div className="flex flex-col gap-3 w-full max-w-[280px]">
      <div className="rounded-lg border border-white/5 bg-[#1B1E29]/80 p-2.5 flex items-center justify-between text-xs text-white">
        <span>Query: Why upgrade auth?</span>
        <span className="text-[10px] font-mono text-[#3D9BFF] animate-pulse">GraphRAG</span>
      </div>
      <div className="h-6 border-l border-dashed border-white/10 ml-6" />
      <div className="rounded-lg border border-white/10 bg-[#0A0A0F] p-3 text-[10px] text-white/50 leading-relaxed font-mono">
        <span className="text-[#8A5CF6]">Citing Source (Sprint #24):</span>
        <p className="mt-1 text-white/70">&quot;To mitigate token leakage, security required migration 023 implementation.&quot;</p>
      </div>
    </div>
  );
}

function ActAnim() {
  return (
    <div className="rounded-xl border border-white/10 bg-[#1B1E29]/60 p-4 shadow-lg w-full max-w-[300px]">
      <div className="flex items-center justify-between border-b border-white/5 pb-2 text-[11px] font-semibold text-white">
        <span>AgentAction: Propose Digest</span>
        <span className="text-amber-400 font-mono">PENDING_APPROVAL</span>
      </div>
      <p className="mt-2 text-[10px] text-[#F5F6FA]/50 leading-relaxed">
        Digest summarizes Sprint 24 changes. Target: weekly-channel.
      </p>
      <div className="mt-4 flex gap-2">
        <button className="flex-1 rounded-lg border border-white/10 bg-white/[0.02] py-1.5 text-[10px] font-semibold text-white/60 hover:bg-white/[0.04]">
          Reject
        </button>
        <button className="flex-1 rounded-lg bg-gradient-to-r from-[#8A5CF6] to-[#3D9BFF] py-1.5 text-[10px] font-semibold text-white">
          Approve
        </button>
      </div>
    </div>
  );
}
