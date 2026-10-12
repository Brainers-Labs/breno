/**
 * Breno brand mark and wordmark.
 *
 * The mark is two offset rounded squares — the same shape carried into a new
 * place, which is the product's whole claim. It is drawn in `currentColor` so
 * it needs no per-theme asset, and it stays legible at favicon size where a
 * letterform would clog.
 *
 * Note: the only logo assets in the repository are the sirmX wordmark
 * (logos/web-header-*.png). Those are a different brand, so the landing does
 * not reuse them — see the handover notes.
 */

export function LogoMark({
  size = 26,
  className = "",
}: {
  size?: number;
  className?: string;
}) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      aria-hidden="true"
      className={className}
    >
      <rect
        x="2.4"
        y="2.4"
        width="12.2"
        height="12.2"
        rx="3.4"
        stroke="currentColor"
        strokeWidth="1.7"
      />
      <rect
        x="9.4"
        y="9.4"
        width="12.2"
        height="12.2"
        rx="3.4"
        fill="currentColor"
      />
    </svg>
  );
}

export function Wordmark({
  className = "",
  size = 26,
}: {
  className?: string;
  size?: number;
}) {
  return (
    <span className={`inline-flex items-center gap-2.5 ${className}`}>
      <LogoMark size={size} />
      <span className="font-display text-[1.35rem] font-semibold leading-none tracking-[-0.02em] text-ink">
        Breno
      </span>
    </span>
  );
}
