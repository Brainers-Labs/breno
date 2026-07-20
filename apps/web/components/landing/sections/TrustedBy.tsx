"use client";

import React from "react";
import { Reveal } from "../primitives";

// Placeholder enterprise wordmarks — swapped for real logos later. Kept as text
// so they read as "enterprise-ready" without pretending to be real customers.
const LOGOS = ["NORTHWIND", "Aperture", "MERIDIAN", "Lumen", "VANTA CORP", "Helix", "OBSIDIAN", "Quanta"];

export function TrustedBy() {
  return (
    <section className="relative border-y border-white/[0.04] py-14">
      <div className="mx-auto max-w-6xl px-6 lg:px-8">
        <Reveal className="mb-8 text-center text-xs font-medium uppercase tracking-[0.25em] text-av-faint">
          Trusted by teams building the future of work
        </Reveal>
        <div className="relative overflow-hidden [mask-image:linear-gradient(to_right,transparent,#000_12%,#000_88%,transparent)]">
          <div className="flex w-max animate-marquee items-center gap-16">
            {[...LOGOS, ...LOGOS].map((name, i) => (
              <span
                key={i}
                className="whitespace-nowrap font-satoshi text-xl font-bold tracking-tight text-av-mist/50 transition-colors duration-300 hover:text-av-fog"
              >
                {name}
              </span>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
