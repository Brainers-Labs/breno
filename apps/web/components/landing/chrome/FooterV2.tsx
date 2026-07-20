import React from "react";
import Link from "next/link";
import { Logo } from "./Logo";

const COLS: { title: string; links: { label: string; href: string }[] }[] = [
  {
    title: "Product",
    links: [
      { label: "Platform", href: "#pipeline" },
      { label: "Capabilities", href: "#capabilities" },
      { label: "Security", href: "#security" },
      { label: "Pricing", href: "/pricing" },
    ],
  },
  {
    title: "Company",
    links: [
      { label: "About", href: "#" },
      { label: "Careers", href: "#" },
      { label: "Blog", href: "#" },
      { label: "Contact", href: "#" },
    ],
  },
  {
    title: "Resources",
    links: [
      { label: "Docs", href: "/docs" },
      { label: "Integrations", href: "/integrations" },
      { label: "Changelog", href: "#" },
      { label: "Status", href: "#" },
    ],
  },
  {
    title: "Legal",
    links: [
      { label: "Privacy", href: "/privacy" },
      { label: "Terms", href: "/terms" },
      { label: "Security", href: "/security" },
    ],
  },
];

export function FooterV2() {
  return (
    <footer className="border-t border-white/[0.06] bg-av-canvas">
      <div className="mx-auto max-w-6xl px-6 py-16 lg:px-8">
        <div className="grid gap-12 md:grid-cols-[1.4fr_repeat(4,1fr)]">
          <div>
            <Logo size={28} />
            <p className="mt-4 max-w-xs text-sm leading-relaxed text-av-mist">
              The operating system for human intelligence. Capture, connect, and
              activate everything you know.
            </p>
          </div>
          {COLS.map((col) => (
            <div key={col.title}>
              <div className="text-xs font-semibold uppercase tracking-[0.16em] text-av-faint">{col.title}</div>
              <ul className="mt-4 space-y-3">
                {col.links.map((l) => (
                  <li key={l.label}>
                    <Link href={l.href} className="text-sm text-av-mist transition-colors hover:text-av-fog">
                      {l.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
        <div className="mt-14 flex flex-col items-center justify-between gap-4 border-t border-white/[0.06] pt-8 sm:flex-row">
          <p className="text-xs text-av-faint">© {new Date().getFullYear()} Arvix. All rights reserved.</p>
          <p className="text-xs text-av-faint">Made for people who think for a living.</p>
        </div>
      </div>
    </footer>
  );
}
