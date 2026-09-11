"use client";

import React from "react";

const map: Record<string, string> = {
  public: "bg-emerald-50 text-emerald-700 border-emerald-200 dark:bg-emerald-950 dark:text-emerald-300",
  internal: "bg-slate-50 text-slate-700 border-slate-200 dark:bg-slate-900 dark:text-slate-300",
  confidential: "bg-amber-50 text-amber-700 border-amber-200 dark:bg-amber-950 dark:text-amber-300",
  restricted: "bg-rose-50 text-rose-700 border-rose-200 dark:bg-rose-950 dark:text-rose-300",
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
