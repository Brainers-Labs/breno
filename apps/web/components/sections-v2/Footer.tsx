"use client";

import Link from "next/link";
import { Bot } from "lucide-react";

const LINKS = {
  Product: [
    { label: "Features", href: "#demo" },
    { label: "Security", href: "/security" },
    { label: "Pricing", href: "/pricing" },
  ],
  Platform: [
    { label: "Developer API", href: "/docs" },
    { label: "Connectors catalog", href: "/integrations" },
    { label: "Status", href: "/health/live" },
  ],
  Resources: [
    { label: "Documentation", href: "/docs" },
    { label: "Privacy Policy", href: "/privacy" },
    { label: "Terms of Service", href: "/terms" },
  ],
};

export function Footer() {
  return (
    <footer className="relative overflow-hidden bg-[#0A0A0F] border-t border-white/5 py-16">
      <div className="relative z-10 mx-auto max-w-7xl px-6 md:px-10">
        <div className="grid grid-cols-2 md:grid-cols-6 gap-8">
          {/* Brand info */}
          <div className="col-span-2 flex flex-col gap-4">
            <div className="flex items-center gap-2">
              <div className="flex h-6 w-6 items-center justify-center rounded bg-gradient-to-br from-[#8A5CF6] to-[#3D9BFF]">
                <Bot className="h-3.5 w-3.5 text-white" />
              </div>
              <span className="font-display font-semibold text-white tracking-wide">Arvix</span>
            </div>
            <p className="text-xs text-white/40 leading-relaxed max-w-xs">
              The operating system for human and collective organizational intelligence.
            </p>
          </div>

          {/* Links columns */}
          {Object.entries(LINKS).map(([category, items]) => (
            <div key={category} className="flex flex-col gap-3">
              <span className="text-[10px] font-bold uppercase tracking-wider text-white/30">{category}</span>
              <ul className="space-y-2">
                {items.map((item) => (
                  <li key={item.label}>
                    <Link
                      href={item.href}
                      className="text-xs text-[#F5F6FA]/50 hover:text-[#3D9BFF] transition-colors duration-150"
                    >
                      {item.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>

        {/* Bottom Line */}
        <div className="mt-16 border-t border-white/5 pt-8 flex flex-col md:flex-row items-center justify-between gap-4 text-[10px] text-white/20 font-mono">
          <span>&copy; {new Date().getFullYear()} Arvix Labs. All rights reserved.</span>
          <div className="flex gap-4">
            <Link href="/privacy" className="hover:text-white transition-colors">Privacy</Link>
            <Link href="/terms" className="hover:text-white transition-colors">Terms</Link>
          </div>
        </div>
      </div>
    </footer>
  );
}
