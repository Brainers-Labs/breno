"use client";

import { motion, useScroll, useTransform, useMotionValue, useSpring } from "framer-motion";
import { ArrowUpRight, Brain, Cpu, Database, Network } from "lucide-react";
import { useState, useRef, useEffect } from "react";
import { MagneticButton } from "../ui/MagneticButton";

const EASE = [0.22, 1, 0.36, 1] as const;

function InteractiveParticleCore() {
  const [mousePos, setMousePos] = useState({ x: 0, y: 0 });
  const containerRef = useRef<HTMLDivElement>(null);

  const handleMouseMove = (e: React.MouseEvent) => {
    if (!containerRef.current) return;
    const rect = containerRef.current.getBoundingClientRect();
    setMousePos({
      x: e.clientX - rect.left - rect.width / 2,
      y: e.clientY - rect.top - rect.height / 2,
    });
  };

  const handleMouseLeave = () => {
    setMousePos({ x: 0, y: 0 });
  };

  const springX = useSpring(useMotionValue(0), { stiffness: 60, damping: 20 });
  const springY = useSpring(useMotionValue(0), { stiffness: 60, damping: 20 });

  useEffect(() => {
    springX.set(mousePos.x * 0.15);
    springY.set(mousePos.y * 0.15);
  }, [mousePos, springX, springY]);

  // Connective network particles
  const nodes = [
    { x: -120, y: -80, icon: Brain, label: "Memory" },
    { x: 120, y: -60, icon: Database, label: "Vector Index" },
    { x: -140, y: 80, icon: Cpu, label: "Reasoning" },
    { x: 140, y: 90, icon: Network, label: "Graph" },
  ];

  return (
    <div
      ref={containerRef}
      onMouseMove={handleMouseMove}
      onMouseLeave={handleMouseLeave}
      className="relative flex h-[350px] w-full max-w-[480px] items-center justify-center rounded-[32px] border border-white/5 bg-[#11131A]/30 backdrop-blur-xl md:h-[450px]"
    >
      {/* Background ambient lighting */}
      <div className="absolute h-64 w-64 rounded-full bg-violet/10 blur-[90px]" />
      
      {/* Central core node */}
      <motion.div
        style={{ x: springX, y: springY }}
        className="relative z-10 flex h-24 w-24 items-center justify-center rounded-full border border-[#8A5CF6]/30 bg-gradient-to-br from-[#8A5CF6] to-[#3D9BFF] p-[2px] shadow-[0_0_50px_rgba(138,92,246,0.3)]"
      >
        <div className="flex h-full w-full items-center justify-center rounded-full bg-[#0A0A0F]">
          <motion.div
            animate={{ scale: [1, 1.08, 1] }}
            transition={{ duration: 4, repeat: Infinity, ease: "easeInOut" }}
          >
            <Brain className="h-8 w-8 text-[#F5F6FA]" />
          </motion.div>
        </div>
      </motion.div>

      {/* Orbiting nodes */}
      {nodes.map((node, idx) => {
        const Icon = node.icon;
        return (
          <motion.div
            key={node.label}
            style={{
              x: springX.get() * 0.5 + node.x,
              y: springY.get() * 0.5 + node.y,
            }}
            className="absolute z-10 flex flex-col items-center gap-1.5"
            initial={{ opacity: 0, scale: 0.8 }}
            animate={{ opacity: 1, scale: 1 }}
            transition={{ delay: 0.2 * idx, duration: 0.8, ease: EASE }}
          >
            <div className="group flex h-12 w-12 items-center justify-center rounded-2xl border border-white/10 bg-[#1B1E29]/80 shadow-md backdrop-blur-md transition-all duration-300 hover:border-[#6366F1]/50 hover:shadow-[0_0_20px_rgba(99,102,241,0.25)]">
              <Icon className="h-5 w-5 text-white/70 transition-colors group-hover:text-[#3D9BFF]" />
            </div>
            <span className="text-[10px] font-medium tracking-wider uppercase text-white/40">{node.label}</span>
          </motion.div>
        );
      })}

      {/* Connectivity SVGs */}
      <svg className="pointer-events-none absolute inset-0 h-full w-full" fill="none">
        {nodes.map((node, idx) => (
          <motion.path
            key={`path-${idx}`}
            d={`M 240 225 Q ${240 + node.x / 2} ${225 + node.y / 2} ${240 + node.x} ${225 + node.y}`}
            stroke="url(#core-gradient)"
            strokeWidth="1.5"
            strokeDasharray="4 4"
            animate={{ strokeDashoffset: [0, -20] }}
            transition={{ duration: 5, repeat: Infinity, ease: "linear" }}
          />
        ))}
        <defs>
          <linearGradient id="core-gradient" x1="0%" y1="0%" x2="100%" y2="100%">
            <stop offset="0%" stopColor="#8A5CF6" stopOpacity="0.4" />
            <stop offset="100%" stopColor="#3D9BFF" stopOpacity="0.1" />
          </linearGradient>
        </defs>
      </svg>
    </div>
  );
}

export function Hero() {
  const containerRef = useRef<HTMLDivElement>(null);
  const { scrollY } = useScroll();

  const textY = useTransform(scrollY, [0, 800], [0, 60]);
  const coreY = useTransform(scrollY, [0, 800], [0, 110]);

  const lineVariants = {
    hidden: { y: "100%" },
    visible: { y: 0 },
  };

  return (
    <section
      ref={containerRef}
      className="relative overflow-hidden bg-[#0A0A0F] pt-32 pb-20 md:pt-40 md:pb-28"
    >
      {/* Background visual components */}
      <div className="absolute inset-0 z-0">
        <div className="absolute inset-0 bg-[radial-gradient(ellipse_60%_50%_at_50%_-10%,rgba(138,92,246,0.14),transparent)]" />
        {/* Subtle grid pattern */}
        <div className="absolute inset-0 opacity-[0.02]" 
          style={{
            backgroundImage: "linear-gradient(to right, white 1px, transparent 1px), linear-gradient(to bottom, white 1px, transparent 1px)",
            backgroundSize: "48px 48px"
          }}
        />
      </div>

      <div className="relative z-10 mx-auto max-w-7xl px-6 md:px-10">
        <div className="flex flex-col items-center gap-12 lg:flex-row lg:justify-between lg:gap-8">
          {/* Narrative Column */}
          <motion.div style={{ y: textY }} className="max-w-2xl flex-1 text-center lg:text-left">
            <motion.div
              initial={{ opacity: 0, y: 12, filter: "blur(4px)" }}
              animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
              transition={{ duration: 0.8, delay: 0.2, ease: EASE }}
              className="inline-flex items-center gap-2 rounded-full border border-white/5 bg-white/[0.03] px-3.5 py-1.5 backdrop-blur-md"
            >
              <span className="h-1.5 w-1.5 rounded-full bg-[#8A5CF6]" />
              <span className="text-[10px] font-bold uppercase tracking-[0.2em] text-[#F5F6FA]/80">
                The Operating System for Human Intelligence
              </span>
            </motion.div>

            <h1 className="mt-8 font-display text-4xl font-semibold leading-[1.1] tracking-[-0.03em] text-[#FFFFFF] sm:text-5xl md:text-6xl">
              <span className="relative block overflow-hidden py-1">
                <motion.span
                  className="block"
                  initial="hidden"
                  animate="visible"
                  variants={lineVariants}
                  transition={{ duration: 0.9, delay: 0.35, ease: EASE }}
                >
                  Your Second Brain.
                </motion.span>
              </span>
              <span className="relative block overflow-hidden py-1">
                <motion.span
                  className="block bg-gradient-to-r from-[#8A5CF6] via-[#6366F1] to-[#3D9BFF] bg-clip-text text-transparent"
                  initial="hidden"
                  animate="visible"
                  variants={lineVariants}
                  transition={{ duration: 0.9, delay: 0.5, ease: EASE }}
                >
                  Finally Connected.
                </motion.span>
              </span>
            </h1>

            <motion.p
              initial={{ opacity: 0, y: 16, filter: "blur(4px)" }}
              animate={{ opacity: 1, y: 0, filter: "blur(0px)" }}
              transition={{ duration: 0.9, delay: 0.65, ease: EASE }}
              className="mt-6 text-base leading-relaxed text-[#F5F6FA]/60 sm:text-lg lg:max-w-lg"
            >
              Arvix aggregates your files, chats, meetings, and repositories into a private, temporal knowledge graph. It understands decision roots, matches canonical entities, and amplifies collective memory.
            </motion.p>

            {/* CTAs */}
            <motion.div
              initial={{ opacity: 0, y: 16 }}
              animate={{ opacity: 1, y: 0 }}
              transition={{ duration: 0.8, delay: 0.8, ease: EASE }}
              className="mt-10 flex flex-wrap items-center justify-center gap-4 lg:justify-start"
            >
              <MagneticButton>
                <a
                  href="/login"
                  className="group relative inline-flex h-12 items-center justify-center overflow-hidden rounded-xl bg-gradient-to-r from-[#8A5CF6] to-[#3D9BFF] px-6 text-sm font-semibold text-white shadow-lg transition-transform duration-200 hover:scale-[1.02] active:scale-[0.98]"
                >
                  <span className="relative z-10 flex items-center gap-2">
                    Get Started <ArrowUpRight className="h-4 w-4 transition-transform group-hover:translate-x-0.5 group-hover:-translate-y-0.5" />
                  </span>
                </a>
              </MagneticButton>

              <a
                href="#demo"
                className="inline-flex h-12 items-center justify-center rounded-xl border border-white/10 bg-white/[0.02] px-6 text-sm font-semibold text-white transition-colors duration-200 hover:bg-white/[0.06] hover:border-white/20 active:bg-white/[0.08]"
              >
                Watch Demo
              </a>
            </motion.div>
          </motion.div>

          {/* Interactive Core Visualization */}
          <motion.div style={{ y: coreY }} className="relative flex flex-1 w-full justify-center lg:justify-end">
            <InteractiveParticleCore />
          </motion.div>
        </div>
      </div>
    </section>
  );
}
