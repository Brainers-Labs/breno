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

// Status/severity is conveyed by icon + label first (product decision). The chip
// adds a restrained semantic tint (tokens.css, every pair >= 4.5:1) that only
// reinforces the label; pair it with a lucide icon (AlertCircle/AlertTriangle/
// Info/CheckCircle2) at the call site. `hex` is a CSS variable for contexts with
// no className escape hatch (recharts fills, canvas progress bars).
export const SEVERITY_STYLES: Record<Severity, SeverityStyle> = {
  critical: { label: "Critical", chip: "bg-danger-soft text-danger border border-danger-border", hex: "var(--danger)" },
  high: { label: "High", chip: "bg-danger-soft text-danger border border-danger-border", hex: "var(--danger)" },
  medium: { label: "Medium", chip: "bg-warning-soft text-warning border border-warning-border", hex: "var(--warning)" },
  low: { label: "Low", chip: "bg-surface-subtle text-secondary border border-hairline", hex: "var(--text-muted)" },
  success: { label: "Resolved", chip: "bg-success-soft text-success border border-success-border", hex: "var(--success)" },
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
