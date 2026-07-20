"use client";

import React, { useRef } from "react";
import { motion, useScroll, useTransform } from "framer-motion";
import { Download, Brain, Network, Sparkles, Zap } from "lucide-react";
import { Eyebrow, GradientText, Reveal } from "../primitives";
import { ease, inView } from "@/lib/landing/motion";

const STAGES = [
  { icon: Download, title: "Capture", copy: "Ingest everything — documents, meetings, chats, links, code — from every tool automatically." },
  { icon: Brain, title: "Understand", copy: "Extract meaning: entities, decisions, claims, and context, with verbatim citations." },
  { icon: Network, title: "Connect", copy: "Link it into a living knowledge graph where nothing lives in isolation." },
  { icon: Sparkles, title: "Reason", copy: "Answer questions and surface insight grounded in your own sources — never guesses." },
  { icon: Zap, title: "Act", copy: "Turn knowledge into action: minutes, agents, workflows, and decisions." },
];

export function IntelligencePipeline() {
  const ref = useRef<HTMLDivElement>(null);
  const { scrollYProgress } = useScroll({ target: ref, offset: ["start 70%", "end 60%"] });
  // The connecting line fills as the section scrolls through view.
  const fill = useTransform(scrollYProgress, [0, 1], ["0%", "100%"]);

  return (
    <section id="pipeline" className="relative mx-auto w-full max-w-6xl px-6 py-28 sm:py-36 lg:px-8">
      <div className="mx-auto max-w-2xl text-center">
        <Reveal>
          <Eyebrow>The intelligence pipeline</Eyebrow>
        </Reveal>
        <Reveal delay={0.05}>
          <h2 className="mt-5 font-satoshi text-[clamp(2rem,4.5vw,3.25rem)] font-bold leading-[1.05] tracking-[-0.02em] text-av-fog">
            From raw signal to <GradientText>real intelligence.</GradientText>
          </h2>
        </Reveal>
        <Reveal delay={0.1}>
          <p className="mx-auto mt-6 max-w-xl text-lg leading-relaxed text-av-mist">
            Five stages turn the noise of everyday work into knowledge you can
            trust and act on. This is the engine behind everything Arvix does.
          </p>
        </Reveal>
      </div>

      <div ref={ref} className="relative mt-20">
        {/* Base + gradient progress rail (desktop horizontal). */}
        <div className="absolute left-0 right-0 top-7 hidden h-px bg-white/[0.08] lg:block" />
        <motion.div
          style={{ width: fill }}
          className="absolute left-0 top-7 hidden h-px bg-av-gradient shadow-[0_0_12px_rgba(99,102,241,0.8)] lg:block"
        />

        <div className="grid gap-10 lg:grid-cols-5 lg:gap-6">
          {STAGES.map((s, i) => (
            <motion.div
              key={s.title}
              initial={{ opacity: 0, y: 24 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={inView}
              transition={{ duration: 0.6, ease, delay: i * 0.1 }}
              className="relative"
            >
              <div className="relative z-10 mb-6 flex h-14 w-14 items-center justify-center rounded-2xl border border-white/10 bg-av-surface">
                <s.icon className="h-5 w-5 text-av-fog" />
                <span className="absolute -right-1 -top-1 flex h-5 w-5 items-center justify-center rounded-full bg-av-gradient text-[10px] font-bold text-white">
                  {i + 1}
                </span>
              </div>
              <h3 className="font-satoshi text-lg font-bold text-av-fog">{s.title}</h3>
              <p className="mt-2 text-sm leading-relaxed text-av-mist">{s.copy}</p>
            </motion.div>
          ))}
        </div>
      </div>
    </section>
  );
}
