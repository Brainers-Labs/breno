"use client";

import Lenis from "lenis";
import { useEffect, type ReactNode } from "react";

/** Lenis smooth scrolling for the whole page. Desktop only: touch devices
 * already get smooth, native, OS-optimized scrolling, and a JS-driven
 * requestAnimationFrame loop intercepting every scroll gesture is a well-known
 * source of jank/hangs on phones — pure cost with no benefit there. */
export function SmoothScroll({ children }: { children: ReactNode }) {
  useEffect(() => {
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    if (window.matchMedia("(pointer: coarse)").matches) return;

    const lenis = new Lenis({
      duration: 1.15,
      easing: (t) => Math.min(1, 1.001 - Math.pow(2, -10 * t)),
      smoothWheel: true,
    });

    let raf = 0;
    const loop = (time: number) => {
      lenis.raf(time);
      raf = requestAnimationFrame(loop);
    };
    raf = requestAnimationFrame(loop);

    return () => {
      cancelAnimationFrame(raf);
      lenis.destroy();
    };
  }, []);

  return <>{children}</>;
}
