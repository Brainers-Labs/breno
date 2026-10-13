import React from "react";

// Canonical Breno logo — the official Emerald & Mint logomark (transparent PNG in
// /public) plus the "Breno" wordmark. Shared across the site so the mark lives
// in one place: navbar, footer, and the dashboard sidebar all render this.
const MARK_RATIO = 158 / 191; // intrinsic width / height of breno-logo.png

// The final logo icon (square, black on transparent). Inverted to white in dark
// theme. Used by the login and register pages; the rest of the app still
// renders the original mark until it is migrated.
const FINAL_MARK = "/brand/web-logo-icon.png";

export function LogoMark({
  size = 32,
  className = "",
  final = false,
}: {
  size?: number;
  className?: string;
  final?: boolean;
}) {
  if (final) {
    return (
      // eslint-disable-next-line @next/next/no-img-element
      <img
        src={FINAL_MARK}
        alt="Breno"
        width={size}
        height={size}
        style={{ height: size, width: size }}
        className={`dark:invert [[data-theme=dark]_&]:invert ${className}`.trim()}
        draggable={false}
      />
    );
  }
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
  final = false,
}: {
  size?: number;
  className?: string;
  showWordmark?: boolean;
  wordmarkClassName?: string;
  final?: boolean;
}) {
  return (
    <span className={`inline-flex items-center ${final ? "gap-1.5" : "gap-2.5"} ${className}`}>
      <LogoMark size={size} final={final} />
      {showWordmark && (
        <span className={`font-display font-bold leading-none tracking-[-0.045em] text-primary ${wordmarkClassName || "text-[1.35rem]"}`}>
          Breno
        </span>
      )}
    </span>
  );
}
