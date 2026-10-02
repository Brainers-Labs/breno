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

// Status/severity is conveyed by icon + label, not color (product decision) — the
// chip class is a single neutral treatment for all tiers; pair it with a lucide icon
// (AlertCircle/AlertTriangle/Info/CheckCircle2) at the call site to carry meaning.
// `hex` is kept only for contexts with no className escape hatch (recharts fills,
// canvas progress bars) and uses on-palette brand hexes graded by severity rather
// than a traffic-light red/amber/green scale.
export const SEVERITY_STYLES: Record<Severity, SeverityStyle> = {
  critical: { label: "Critical", chip: "bg-surface-subtle text-secondary", hex: "#EA580C" },
  high: { label: "High", chip: "bg-surface-subtle text-secondary", hex: "#F97316" },
  medium: { label: "Medium", chip: "bg-surface-subtle text-secondary", hex: "#F59E0B" },
  low: { label: "Low", chip: "bg-surface-subtle text-secondary", hex: "#A1A1AA" },
  success: { label: "Resolved", chip: "bg-surface-subtle text-secondary", hex: "#71717A" },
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
