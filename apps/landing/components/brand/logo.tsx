/**
 * Breno brand mark and wordmark.
 *
 * The mark is the final logo icon (`/brand/web-logo-icon.png`): black on a
 * transparent ground. On dark surfaces it is inverted to white by
 * `.brand-logo-img` in globals.css, so there is one asset and no per-theme
 * copy. Pass `onDark` where the mark sits on a surface that is dark in both
 * themes.
 */

export function LogoMark({
  size = 26,
  className = "",
  onDark = false,
}: {
  size?: number;
  className?: string;
  onDark?: boolean;
}) {
  return (
    // eslint-disable-next-line @next/next/no-img-element
    <img
      src="/brand/web-logo-icon.png"
      alt=""
      aria-hidden="true"
      width={size}
      height={size}
      draggable={false}
      className={`brand-logo-img${onDark ? " brand-logo-img--on-dark" : ""} ${className}`.trim()}
    />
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
