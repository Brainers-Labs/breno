"use client";

import React, { useEffect, useState } from "react";
import { createPortal } from "react-dom";
import HeroGraph from "./HeroGraph";

export default function HeroGraphPortal() {
  const [mounted, setMounted] = useState(false);
  const [targetEl, setTargetEl] = useState<HTMLElement | null>(null);

  useEffect(() => {
    setMounted(true);
    const el = document.getElementById("hero-graph-mount");
    if (el) {
      setTargetEl(el);
    }
  }, []);

  if (!mounted || !targetEl) return null;

  return createPortal(<HeroGraph />, targetEl);
}
