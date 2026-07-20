import React from "react";

// Canonical Arvix logo — the official gradient "A" logomark (transparent PNG in
// /public) plus the "Arvix" wordmark. Shared across the site so the mark lives
// in one place: navbar, footer, and the dashboard sidebar all render this.
const MARK_RATIO = 177 / 153; // intrinsic width / height of arvix-logo.png

export function LogoMark({ size = 32, className = "" }: { size?: number; className?: string }) {
  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src="/arvix-logo.png"
      alt="Arvix"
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
        <span className={`font-display font-bold leading-none tracking-tight text-white ${wordmarkClassName || "text-[1.35rem]"}`}>
          Arvix
        </span>
      )}
    </span>
  );
}
