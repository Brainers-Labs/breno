"use client";

import { Canvas } from "@react-three/fiber";
import React, { Component, useEffect, useRef, useState, type ReactNode } from "react";

type SceneCanvasProps = {
  children: ReactNode;
  className?: string;
  camera?: { position: [number, number, number]; fov?: number };
  fallback?: ReactNode;
};

interface ErrorBoundaryProps {
  fallback: ReactNode;
  children: ReactNode;
}

interface ErrorBoundaryState {
  hasError: boolean;
}

class CanvasErrorBoundary extends Component<ErrorBoundaryProps, ErrorBoundaryState> {
  constructor(props: ErrorBoundaryProps) {
    super(props);
    this.state = { hasError: false };
  }

  static getDerivedStateFromError() {
    return { hasError: true };
  }

  componentDidCatch(error: any) {
    console.warn("WebGL Canvas failed to initialize, displaying fallback:", error?.message);
  }

  render() {
    if (this.state.hasError) {
      return this.props.fallback;
    }
    return this.props.children;
  }
}

function isWebGLAvailable() {
  if (typeof window === "undefined") return false;
  try {
    const canvas = document.createElement("canvas");
    return !!(
      window.WebGLRenderingContext &&
      (canvas.getContext("webgl2") || canvas.getContext("webgl") || (canvas as any).getContext("experimental-webgl"))
    );
  } catch (e) {
    return false;
  }
}

function useReducedMotion() {
  const [reduced, setReduced] = useState(false);
  useEffect(() => {
    const q = window.matchMedia("(prefers-reduced-motion: reduce)");
    setReduced(q.matches);
    const handler = (e: MediaQueryListEvent) => setReduced(e.matches);
    q.addEventListener("change", handler);
    return () => q.removeEventListener("change", handler);
  }, []);
  return reduced;
}

const defaultFallback = (
  <div className="absolute inset-0 flex items-center justify-center pointer-events-none">
    <div className="h-[80%] w-[80%] rounded-full bg-[radial-gradient(circle,rgba(234,88,12,0.25),rgba(138,92,246,0.2)_45%,transparent_70%)] blur-3xl animate-pulse" />
  </div>
);

export function SceneCanvas({
  children,
  className = "",
  camera = { position: [0, 0, 7.2], fov: 42 },
  fallback,
}: SceneCanvasProps) {
  const containerRef = useRef<HTMLDivElement>(null);
  const [inView, setInView] = useState(true);
  const [tabVisible, setTabVisible] = useState(true);
  const [supported, setSupported] = useState(true);
  const reducedMotion = useReducedMotion();

  useEffect(() => {
    setSupported(isWebGLAvailable());
  }, []);

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const observer = new IntersectionObserver(
      ([entry]) => {
        setInView(entry.isIntersecting);
      },
      { rootMargin: "100px" }
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    const onVisibility = () => setTabVisible(document.visibilityState === "visible");
    document.addEventListener("visibilitychange", onVisibility);
    return () => document.removeEventListener("visibilitychange", onVisibility);
  }, []);

  if (!supported || reducedMotion) {
    return (
      <div ref={containerRef} className={`relative ${className}`} aria-hidden>
        {fallback ?? defaultFallback}
      </div>
    );
  }

  const active = inView && tabVisible;

  return (
    <div ref={containerRef} className={`relative ${className}`}>
      <CanvasErrorBoundary fallback={fallback ?? defaultFallback}>
        <Canvas
          camera={camera}
          dpr={[1, 1.75]}
          frameloop={active ? "always" : "demand"}
          gl={{ antialias: true, alpha: true, powerPreference: "high-performance" }}
          style={{ background: "transparent", width: "100%", height: "100%" }}
        >
          {children}
        </Canvas>
      </CanvasErrorBoundary>
    </div>
  );
}
