"use client";

import React, { useState } from "react";
import Image from "next/image";
import { motion, AnimatePresence } from "framer-motion";
import { User, Building2, LayoutGrid, ClipboardList, Plug, Activity, Users, Network } from "lucide-react";

type Screen = { key: string; label: string; icon: typeof User; img: string; caption: string };

const PERSONAL: Screen[] = [
  { key: "cards", label: "Cards", icon: LayoutGrid, img: "/shots/personal-cards.png", caption: "Everything you save — articles, papers, videos, podcasts — connected and instantly recallable." },
  { key: "meetings", label: "Meetings", icon: ClipboardList, img: "/shots/personal-meetings.png", caption: "Turn any transcript or recording into a summary, decisions, and action items with owners." },
  { key: "ai", label: "AI Access", icon: Plug, img: "/shots/personal-aiaccess.png", caption: "Bring your knowledge into Claude, Cursor, or any AI client over MCP — scoped and revocable." },
];

const ORG: Screen[] = [
  { key: "dashboard", label: "Dashboard", icon: Activity, img: "/shots/org-dashboard.png", caption: "The organization's intelligence dashboard — activity, decisions, and knowledge at a glance." },
  { key: "members", label: "Members", icon: Users, img: "/shots/org-members.png", caption: "Invite your team by email or link, approve requests, and manage roles and access." },
  { key: "graph", label: "Knowledge map", icon: Network, img: "/shots/org-graph.png", caption: "Explore the connected knowledge graph — entities, relationships, and verifiable sources." },
];

export function PlatformDemo() {
  const [edition, setEdition] = useState<"personal" | "org">("personal");
  const screens = edition === "personal" ? PERSONAL : ORG;
  const [active, setActive] = useState(0);
  const screen = screens[active];

  const switchEdition = (e: "personal" | "org") => {
    setEdition(e);
    setActive(0);
  };

  return (
    <section id="demo" className="relative overflow-hidden py-28 sm:py-36">
      <div className="pointer-events-none absolute left-1/2 top-24 h-[420px] w-[820px] -translate-x-1/2 rounded-full bg-[radial-gradient(closest-side,rgba(138,92,246,0.16),rgba(99,102,241,0.08),transparent)] blur-3xl" />
      <div className="mx-auto max-w-6xl px-6 lg:px-10">
        <div className="mx-auto max-w-2xl text-center">
          <span className="inline-flex items-center gap-2 text-xs font-medium uppercase tracking-[0.2em] text-white/60">
            <span className="h-1.5 w-1.5 rounded-full bg-electric" /> See it in action
          </span>
          <h2 className="mt-5 font-display text-[clamp(2rem,4.5vw,3.25rem)] font-semibold leading-[1.05] tracking-[-0.02em] text-white">
            One platform.{" "}
            <span className="bg-gradient-to-r from-violet via-electric to-neon bg-clip-text text-transparent">Two ways to think.</span>
          </h2>
          <p className="mx-auto mt-5 max-w-xl text-base leading-relaxed text-white/60">
            The same intelligence engine, whether it's one mind or an entire organization. This is the real product — not a mockup.
          </p>
        </div>

        {/* Edition tabs */}
        <div className="mx-auto mt-10 flex w-fit items-center gap-1 rounded-full border border-white/10 bg-white/[0.03] p-1 backdrop-blur-sm">
          {([["personal", "For individuals", User], ["org", "For organizations", Building2]] as const).map(([key, label, Icon]) => (
            <button
              key={key}
              onClick={() => switchEdition(key)}
              className={`relative flex items-center gap-2 rounded-full px-5 py-2.5 text-sm font-semibold transition-colors ${
                edition === key ? "text-white" : "text-white/55 hover:text-white/80"
              }`}
            >
              {edition === key && (
                <motion.span layoutId="demo-edition-pill" className="absolute inset-0 -z-10 rounded-full bg-gradient-to-r from-violet/80 to-electric/80" transition={{ type: "spring", stiffness: 320, damping: 30 }} />
              )}
              <Icon size={15} />
              {label}
            </button>
          ))}
        </div>

        {/* Screen selectors */}
        <div className="mt-8 flex flex-wrap items-center justify-center gap-2">
          {screens.map((s, i) => (
            <button
              key={s.key}
              onClick={() => setActive(i)}
              className={`flex items-center gap-2 rounded-full border px-4 py-2 text-xs font-medium transition-all ${
                active === i
                  ? "border-electric/40 bg-electric/10 text-white"
                  : "border-white/10 text-white/55 hover:border-white/20 hover:text-white/80"
              }`}
            >
              <s.icon size={14} />
              {s.label}
            </button>
          ))}
        </div>

        {/* Browser frame with the real screenshot */}
        <div className="relative mx-auto mt-10 max-w-5xl">
          <div className="absolute -inset-x-10 -top-8 bottom-0 -z-10 bg-[radial-gradient(closest-side,rgba(99,102,241,0.18),transparent)] blur-2xl" />
          <div className="overflow-hidden rounded-2xl border border-white/10 bg-holo/80 shadow-[0_40px_120px_-40px_rgba(99,102,241,0.5)] backdrop-blur-sm">
            {/* window chrome */}
            <div className="flex items-center gap-2 border-b border-white/[0.06] px-4 py-3">
              <span className="h-3 w-3 rounded-full bg-white/15" />
              <span className="h-3 w-3 rounded-full bg-white/15" />
              <span className="h-3 w-3 rounded-full bg-white/15" />
              <span className="ml-3 flex-1 truncate rounded-md bg-white/[0.04] px-3 py-1 text-[11px] text-white/40">
                app.arvix.ai{edition === "personal" ? "/cards" : "/dashboard"}
              </span>
            </div>
            <AnimatePresence mode="wait">
              <motion.div
                key={edition + screen.key}
                initial={{ opacity: 0 }}
                animate={{ opacity: 1 }}
                exit={{ opacity: 0 }}
                transition={{ duration: 0.35 }}
                className="relative aspect-[1440/900] w-full bg-[#0A0A0F]"
              >
                <Image src={screen.img} alt={`Arvix ${screen.label}`} fill sizes="(max-width: 1024px) 100vw, 1024px" className="object-cover object-top" priority={active === 0} />
              </motion.div>
            </AnimatePresence>
          </div>
          <p className="mx-auto mt-6 max-w-xl text-center text-sm leading-relaxed text-white/60">{screen.caption}</p>
        </div>
      </div>
    </section>
  );
}
