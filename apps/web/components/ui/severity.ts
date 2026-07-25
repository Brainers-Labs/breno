// Single severity/outcome color convention for the whole dashboard — see
// DESIGN.md's Colors section ("Status / Severity"). Reused by audit outcome
// badges, Trust Layer alert chips, and connector health, so severity always
// means the same color everywhere instead of each page inventing its own.

export type Severity = "critical" | "high" | "medium" | "low" | "success";

interface SeverityStyle {
  label: string;
  /** Badge/chip background+text classes (dark mode). */
  chip: string;
  /** Solid hex for chart fills (recharts, progress bars) where a Tailwind class can't apply. */
  hex: string;
}

export const SEVERITY_STYLES: Record<Severity, SeverityStyle> = {
  critical: { label: "Critical", chip: "bg-red-500/15 text-red-400", hex: "#EF4444" },
  high: { label: "High", chip: "bg-av-amber/15 text-av-amber", hex: "#FBBF24" },
  medium: { label: "Medium", chip: "bg-av-amber/[0.08] text-av-amber/80", hex: "#FBBF24" },
  low: { label: "Low", chip: "bg-av-cyan/15 text-av-cyan", hex: "#22D3EE" },
  success: { label: "Resolved", chip: "bg-av-emerald/15 text-av-emerald", hex: "#34D399" },
};

/** Normalizes free-text severity/outcome values (e.g. from the backend) to a known Severity. */
export function normalizeSeverity(raw: string): Severity {
  const v = raw.toLowerCase();
  if (v === "critical" || v === "fatal") return "critical";
  if (v === "high" || v === "error" || v === "failure" || v === "failed") return "high";
  if (v === "medium" || v === "warn" || v === "warning") return "medium";
  if (v === "success" || v === "resolved" || v === "healthy") return "success";
  return "low";
}
