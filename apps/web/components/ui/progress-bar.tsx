import React from "react";

interface ProgressBarProps {
  label: string;
  value: number;
  max: number;
  /** Solid hex fill color. Defaults to the brand primary (Electric Indigo). */
  color?: string;
  /** Formatted value shown on the right (defaults to value.toLocaleString()). */
  displayValue?: string;
  className?: string;
}

// Single shared horizontal bar used wherever a page shows "this much of that
// total" — replaces the hand-rolled `h-2 rounded-full` divs that used to be
// duplicated independently across usage/connectors/documents pages.
export const ProgressBar: React.FC<ProgressBarProps> = ({
  label,
  value,
  max,
  color = "#6366F1",
  displayValue,
  className = "",
}) => {
  const pct = max > 0 ? Math.max(2, Math.min(100, (value / max) * 100)) : 2;
  return (
    <div className={`space-y-1.5 ${className}`}>
      <div className="flex items-center justify-between text-[11px]">
        <span className="font-semibold text-slate-500 dark:text-av-mist">{label}</span>
        <span className="font-mono text-slate-500 dark:text-av-faint">
          {displayValue ?? value.toLocaleString()}
        </span>
      </div>
      <div className="h-2 rounded-full bg-slate-100 dark:bg-white/[0.06] overflow-hidden">
        <div
          className="h-full rounded-full transition-all duration-500"
          style={{ width: `${pct}%`, backgroundColor: color }}
        />
      </div>
    </div>
  );
};
