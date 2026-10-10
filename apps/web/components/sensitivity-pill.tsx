"use client";

import React from "react";

// Sensitivity is a status-like classification, so per the no-color-for-status rule it
// gets one neutral treatment for every level — the printed label (public/internal/
// confidential/restricted) is what carries the meaning, not a red/amber/green scale.
const map: Record<string, string> = {
  public: "bg-surface-subtle text-secondary border-hairline",
  internal: "bg-surface-subtle text-secondary border-hairline",
  confidential: "bg-surface-subtle text-secondary border-hairline",
  restricted: "bg-surface-subtle text-secondary border-hairline",
};

export interface SensitivityPillProps {
  sensitivity?: string;
  className?: string;
}

export function SensitivityPill({
  sensitivity = "internal",
  className = "",
}: SensitivityPillProps) {
  const key = (sensitivity || "internal").toLowerCase();
  const style = map[key] || map.internal;
  return (
    <span
      className={`inline-flex items-center rounded-full border px-2 py-0.5 text-[10px] font-bold uppercase tracking-wide ${style} ${className}`}
    >
      {key}
    </span>
  );
}

export default SensitivityPill;
