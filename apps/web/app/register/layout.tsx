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
      <div className="min-h-screen w-screen overflow-x-hidden bg-[#000110]">
        {children}
      </div>
    </IntroGate>
  );
}
