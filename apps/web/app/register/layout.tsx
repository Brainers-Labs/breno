import React from "react";
import { IntroGate } from "@/components/pwa/intro-gate";

// Same top-level route pattern as /login: register gets the full-bleed dark
// split background instead of (auth)/layout.tsx's plain centered box, so the
// two pages that actually acquire a user (sign in / sign up) share one
// visual language. Every other auth page (reset-password, callbacks) still
// uses the shared (auth) layout untouched.
export default function RegisterLayout({ children }: { children: React.ReactNode }) {
  return (
    <IntroGate>
      <div className="dark relative h-[100dvh] w-screen overflow-hidden bg-space select-none">
        <div className="absolute inset-0 bg-space" />
        <div className="absolute left-1/2 top-[-12%] h-[72vh] w-[115vw] -translate-x-1/2 rounded-full bg-[radial-gradient(closest-side,rgba(138,92,246,0.30),rgba(99,102,241,0.14),transparent)] blur-3xl" />
        <div className="absolute right-[-8%] top-[18%] h-[56vh] w-[56vw] rounded-full bg-[radial-gradient(closest-side,rgba(61,155,255,0.20),transparent)] blur-3xl" />
        <div className="absolute left-[-10%] bottom-[-15%] h-[50vh] w-[50vw] rounded-full bg-[radial-gradient(closest-side,rgba(138,92,246,0.16),transparent)] blur-3xl" />
        <div className="absolute inset-0 opacity-[0.35] [mask-image:radial-gradient(80%_60%_at_50%_28%,#000,transparent)] bg-[linear-gradient(to_right,rgba(255,255,255,0.04)_1px,transparent_1px),linear-gradient(to_bottom,rgba(255,255,255,0.04)_1px,transparent_1px)] bg-[size:56px_56px]" />
        <div className="absolute inset-0 bg-gradient-to-b from-transparent via-transparent to-space/60" />

        <div className="relative z-10 flex h-full w-full items-center justify-center overflow-y-auto px-6 py-10 lg:px-10">
          {children}
        </div>
      </div>
    </IntroGate>
  );
}
