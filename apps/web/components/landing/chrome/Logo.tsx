import React from "react";

// LogoMark — the Arvix "A" recreated from the brand board as a folded-ribbon
// glyph in the 135° purple→blue gradient. A clean SVG stand-in until official
// vector assets land; it reads as a logo at any size and inherits the brand
// gradient exactly (#8A5CF6 → #6366F1 → #3D9BFF).
export function LogoMark({ size = 32, className = "" }: { size?: number; className?: string }) {
  const gid = React.useId();
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 100 100"
      fill="none"
      className={className}
      role="img"
      aria-label="Arvix"
    >
      <defs>
        <linearGradient id={gid} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0%" stopColor="#8A5CF6" />
          <stop offset="50%" stopColor="#6366F1" />
          <stop offset="100%" stopColor="#3D9BFF" />
        </linearGradient>
      </defs>
      {/* Outer A: two legs to a rounded apex. */}
      <path
        d="M16 84 L50 16 L84 84"
        stroke={`url(#${gid})`}
        strokeWidth="13"
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      {/* Crossbar. */}
      <path d="M33 61 L67 61" stroke={`url(#${gid})`} strokeWidth="13" strokeLinecap="round" />
      {/* Folded-ribbon accent near the apex, echoing the board's interwoven mark. */}
      <path
        d="M50 16 L62 40"
        stroke={`url(#${gid})`}
        strokeWidth="13"
        strokeLinecap="round"
        opacity="0.55"
      />
    </svg>
  );
}

// Logo — mark + "Arvix" wordmark in Satoshi. `showWordmark={false}` for the icon.
export function Logo({
  size = 30,
  className = "",
  showWordmark = true,
}: {
  size?: number;
  className?: string;
  showWordmark?: boolean;
}) {
  return (
    <span className={`inline-flex items-center gap-2.5 ${className}`}>
      <LogoMark size={size} />
      {showWordmark && (
        <span className="font-satoshi text-[1.35rem] font-bold leading-none tracking-tight text-av-fog">
          Arvix
        </span>
      )}
    </span>
  );
}
