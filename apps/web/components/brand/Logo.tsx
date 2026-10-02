import React from "react";

// Canonical Breno logo — the official Emerald & Mint logomark (transparent PNG in
// /public) plus the "Breno" wordmark. Shared across the site so the mark lives
// in one place: navbar, footer, and the dashboard sidebar all render this.
const MARK_RATIO = 158 / 191; // intrinsic width / height of breno-logo.png

export function LogoMark({ size = 32, className = "" }: { size?: number; className?: string }) {
  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src="/breno-logo.png"
      alt="Breno"
      width={Math.round(size * MARK_RATIO)}
      height={size}
      style={{ height: size, width: "auto" }}
      className={className}
      draggable={false}
    />
  );
}

export function Logo({
  size = 30,
  className = "",
  showWordmark = true,
  wordmarkClassName = "",
}: {
  size?: number;
  className?: string;
  showWordmark?: boolean;
  wordmarkClassName?: string;
}) {
  return (
    <span className={`inline-flex items-center gap-2.5 ${className}`}>
      <LogoMark size={size} />
      {showWordmark && (
        <span className={`font-display font-bold leading-none tracking-tight text-brand-white ${wordmarkClassName || "text-[1.35rem]"}`}>
          Breno
        </span>
      )}
    </span>
  );
}
