"use client";

import { useEffect, type ReactNode } from "react";

/** Lenis smooth scrolling for the whole page. Desktop only: touch devices
 * already get smooth, native, OS-optimized scrolling, and a JS-driven
 * requestAnimationFrame loop intercepting every scroll gesture is a well-known
 * source of jank/hangs on phones — pure cost with no benefit there. */
export function SmoothScroll({ children }: { children: ReactNode }) {
  useEffect(() => {
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    if (window.matchMedia("(pointer: coarse)").matches) return;

    let raf = 0;
    let lenis: import("lenis").default | undefined;
    let cancelled = false;

    // A static top-level `import Lenis from "lenis"` still ships the whole
    // library to mobile even when the block above skips instantiating it —
    // the same class of bug already fixed for the 3D scenes. A dynamic
    // import means the ~18KB min.js is never even requested on mobile.
    import("lenis").then(({ default: Lenis }) => {
      if (cancelled) return;
      lenis = new Lenis({
        duration: 1.15,
        easing: (t) => Math.min(1, 1.001 - Math.pow(2, -10 * t)),
        smoothWheel: true,
      });
      const loop = (time: number) => {
        lenis!.raf(time);
        raf = requestAnimationFrame(loop);
      };
      raf = requestAnimationFrame(loop);
    });

    return () => {
      cancelled = true;
      cancelAnimationFrame(raf);
      lenis?.destroy();
    };
  }, []);

  return <>{children}</>;
}
