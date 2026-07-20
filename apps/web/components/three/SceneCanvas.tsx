"use client";

import { Canvas } from "@react-three/fiber";
import { useInView, useReducedMotion } from "framer-motion";
import { useEffect, useRef, useState, type ReactNode } from "react";

type SceneCanvasProps = {
  children: ReactNode;
  className?: string;
  camera?: { position: [number, number, number]; fov?: number };
  eventSource?: "self";
  /**
   * What to render instead of WebGL on phones / reduced-motion. Defaults to a
   * soft Arvix gradient glow so a scene always has a tasteful stand-in.
   */
  fallback?: ReactNode;
};

// useIsMobile — true on small screens OR coarse-pointer devices. Evaluated on
// mount (client only) so we can skip mounting WebGL entirely on phones.
function useIsMobile() {
  const [mobile, setMobile] = useState(false);
  useEffect(() => {
    const check = () =>
      setMobile(window.innerWidth < 768 || window.matchMedia("(pointer: coarse)").matches);
    check();
    window.addEventListener("resize", check);
    return () => window.removeEventListener("resize", check);
  }, []);
  return mobile;
}

const defaultFallback = (
  <div className="absolute inset-0">
    <div className="absolute left-1/2 top-1/2 h-[70%] w-[70%] -translate-x-1/2 -translate-y-1/2 rounded-full bg-[radial-gradient(closest-side,rgba(138,92,246,0.28),rgba(61,155,255,0.12),transparent)] blur-2xl" />
  </div>
);

/**
 * Shared Canvas wrapper. On desktop it caps DPR and completely stops the render
 * loop while off screen, the tab is hidden, or reduced motion is requested. On
 * phones / coarse-pointer devices (or reduced motion) it does NOT mount WebGL at
 * all — it renders a lightweight gradient fallback — so mobile pays no GPU,
 * battery, or main-thread cost for the 3D flourish.
 */
export function SceneCanvas({
  children,
  className = "",
  camera = { position: [0, 0, 10], fov: 42 },
  fallback,
}: SceneCanvasProps) {
  const ref = useRef<HTMLDivElement>(null);
  const inView = useInView(ref, { margin: "20% 0px 20% 0px" });
  const reducedMotion = useReducedMotion();
  const isMobile = useIsMobile();
  const [tabVisible, setTabVisible] = useState(true);

  useEffect(() => {
    const onVisibility = () => setTabVisible(document.visibilityState === "visible");
    document.addEventListener("visibilitychange", onVisibility);
    return () => document.removeEventListener("visibilitychange", onVisibility);
  }, []);

  // Skip WebGL entirely on phones and for reduced-motion users.
  if (isMobile || reducedMotion) {
    return (
      <div ref={ref} className={`relative ${className}`} aria-hidden>
        {fallback ?? defaultFallback}
      </div>
    );
  }

  const active = inView && tabVisible;

  return (
    <div ref={ref} className={className} aria-hidden>
      <Canvas
        camera={camera}
        dpr={[1, 1.75]}
        frameloop={active ? "always" : "demand"}
        gl={{ antialias: true, alpha: true, powerPreference: "high-performance" }}
        style={{ background: "transparent" }}
      >
        {children}
      </Canvas>
    </div>
  );
}
