export const n = (v: unknown): string => (typeof v === "number" ? v.toLocaleString("en-US") : v == null ? "0" : String(v));

export function ago(v: unknown): string {
  if (!v) return "never";
  const t = new Date(String(v)).getTime();
  if (Number.isNaN(t)) return "—";
  const s = Math.max(0, (Date.now() - t) / 1000);
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  if (s < 86400 * 60) return `${Math.floor(s / 86400)}d ago`;
  return new Date(t).toLocaleDateString("en-GB", { year: "numeric", month: "short", day: "numeric" });
}

export function when(v: unknown): string {
  if (!v) return "—";
  const d = new Date(String(v));
  return Number.isNaN(d.getTime()) ? "—" : d.toLocaleString("en-GB", { dateStyle: "medium", timeStyle: "short" });
}

/** Money in a currency's minor unit (kobo, cents). */
export function money(minor: unknown, currency: unknown): string {
  const v = Number(minor ?? 0) / 100;
  const c = String(currency ?? "").toUpperCase();
  const sym = c === "NGN" ? "₦" : c === "USD" ? "US$" : c ? `${c} ` : "";
  return `${sym}${v.toLocaleString("en-US", { minimumFractionDigits: 0, maximumFractionDigits: 2 })}`;
}

export const pct = (v: number): string => `${(v * 100).toFixed(v > 0 && v < 0.01 ? 2 : 1)}%`;
export const ms = (v: number): string => (v >= 1000 ? `${(v / 1000).toFixed(1)}s` : `${Math.round(v)}ms`);
