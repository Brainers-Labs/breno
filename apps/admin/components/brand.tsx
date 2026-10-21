// The Breno mark and wordmark, as on the product: the black mark inverts to white in dark mode,
// the wordmark is Inter Tight bold with tight tracking.
export function Logo({ size = 28, wordmark = true, className = "" }: { size?: number; wordmark?: boolean; className?: string }) {
  return (
    <span className={`inline-flex items-center gap-2.5 ${className}`}>
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img src="/brand/web-logo-icon.png" alt="" width={size} height={size} style={{ width: size, height: size }} className="dark:invert" draggable={false} />
      {wordmark && <span className="font-display text-[1.35rem] font-bold leading-none tracking-[-0.045em]">Breno</span>}
    </span>
  );
}
