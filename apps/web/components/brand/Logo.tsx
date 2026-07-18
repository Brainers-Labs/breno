import React from "react";

// Canonical Arvix logo — the gradient "A" logomark (recreated from the brand
// board as SVG) plus the "Arvix" wordmark. Shared across the site so the brand
// mark lives in one place. Inherits the 135° #8A5CF6 → #6366F1 → #3D9BFF gradient.
export function LogoMark({ size = 32, className = "" }: { size?: number; className?: string }) {
  const gid = React.useId();
  return (
    <svg width={size} height={size} viewBox="0 0 100 100" fill="none" className={className} role="img" aria-label="Arvix">
      <defs>
        <linearGradient id={gid} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0%" stopColor="#8A5CF6" />
          <stop offset="50%" stopColor="#6366F1" />
          <stop offset="100%" stopColor="#3D9BFF" />
        </linearGradient>
      </defs>
      <path d="M16 84 L50 16 L84 84" stroke={`url(#${gid})`} strokeWidth="13" strokeLinecap="round" strokeLinejoin="round" />
      <path d="M33 61 L67 61" stroke={`url(#${gid})`} strokeWidth="13" strokeLinecap="round" />
      <path d="M50 16 L62 40" stroke={`url(#${gid})`} strokeWidth="13" strokeLinecap="round" opacity="0.55" />
    </svg>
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
