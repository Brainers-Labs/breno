"use client";

import dynamic from "next/dynamic";
import React from "react";

// Dynamically import GraphScene to avoid Next.js SSR WebGL evaluation
const GraphScene = dynamic(() => import("./GraphScene"), {
  ssr: false,
  loading: () => (
    <div className="absolute inset-0 flex items-center justify-center pointer-events-none">
      <div className="h-[75%] w-[75%] rounded-full bg-[radial-gradient(circle,rgba(234,88,12,0.25),rgba(138,92,246,0.2)_50%,transparent_70%)] blur-3xl animate-pulse" />
    </div>
  ),
});

export default function HeroGraph() {
  return (
    <div className="relative w-full h-full flex items-center justify-center">
      <GraphScene />
    </div>
  );
}
