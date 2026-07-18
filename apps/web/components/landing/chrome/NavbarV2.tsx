"use client";

import React, { useEffect, useState } from "react";
import Link from "next/link";
import { motion } from "framer-motion";
import { Logo } from "./Logo";
import { GradientButton } from "../primitives";
import { ease } from "@/lib/landing/motion";

const LINKS = [
  { label: "Platform", href: "#pipeline" },
  { label: "Capabilities", href: "#capabilities" },
  { label: "Security", href: "#security" },
  { label: "Pricing", href: "/pricing" },
];

export function NavbarV2() {
  const [scrolled, setScrolled] = useState(false);

  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 12);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  return (
    <motion.header
      initial={{ y: -24, opacity: 0 }}
      animate={{ y: 0, opacity: 1 }}
      transition={{ duration: 0.6, ease }}
      className="fixed inset-x-0 top-0 z-50"
    >
      <div
        className={`mx-auto flex h-16 max-w-6xl items-center justify-between px-6 transition-all duration-500 lg:px-8 ${
          scrolled
            ? "mt-3 rounded-full border border-white/[0.06] bg-av-canvas/70 backdrop-blur-xl"
            : "mt-0 border border-transparent"
        }`}
      >
        <Link href="/preview" aria-label="Arvix home">
          <Logo size={28} />
        </Link>

        <nav className="hidden items-center gap-8 md:flex">
          {LINKS.map((l) => (
            <Link
              key={l.href}
              href={l.href}
              className="text-sm font-medium text-av-mist transition-colors duration-200 hover:text-av-fog"
            >
              {l.label}
            </Link>
          ))}
        </nav>

        <div className="flex items-center gap-3">
          <Link
            href="/login"
            className="hidden text-sm font-medium text-av-mist transition-colors hover:text-av-fog sm:block"
          >
            Sign in
          </Link>
          <GradientButton href="/register" className="!px-5 !py-2.5">
            Get started
          </GradientButton>
        </div>
      </div>
    </motion.header>
  );
}
