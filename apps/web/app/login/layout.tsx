import React from "react";
import { IntroGate } from "@/components/pwa/intro-gate";

// Login gets its own top-level route (not (auth)/layout.tsx's plain centered
// box) so it can run a full-bleed split background — the same visual
// language as the marketing site's Hero, not a new one — with the form
// living in a glass card pinned toward the right. Every other auth page
// (register, reset-password, callbacks) still uses the shared (auth) layout
// untouched.
export default function LoginLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="min-h-screen w-screen overflow-x-hidden bg-[#000110]">
      {children}
    </div>
  );
}

