"use client";

import { motion } from "framer-motion";

const LOGOS = [
  { name: "Stripe", class: "h-5" },
  { name: "Vercel", class: "h-4" },
  { name: "GitHub", class: "h-5" },
  { name: "Slack", class: "h-5" },
  { name: "Notion", class: "h-4.5" },
  { name: "Linear", class: "h-4" },
];

export function TrustedBy() {
  return (
    <section className="relative bg-[#0A0A0F] py-10 border-y border-white/5">
      <div className="mx-auto max-w-7xl px-6 md:px-10">
        <div className="flex flex-col items-center justify-between gap-6 md:flex-row">
          <span className="text-[10px] font-bold uppercase tracking-[0.25em] text-white/30 md:text-left text-center">
            Powering intelligence at modern product companies
          </span>
          
          <div className="flex flex-wrap items-center justify-center gap-8 md:gap-12 opacity-40 hover:opacity-60 transition-opacity duration-300">
            {LOGOS.map((logo) => (
              <div
                key={logo.name}
                className="text-[#F5F6FA] text-sm font-semibold tracking-wider font-display uppercase select-none"
              >
                {logo.name}
              </div>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
