"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { History } from "lucide-react";

/**
 * Time travel over the knowledge graph (P7.3): every relationship carries a
 * validity interval (ADR-009), so the graph can answer "what did we know at
 * T?". The slider queries the real as-of API — no client-side simulation.
 */
export function TimeTravelBar() {
  // Slider domain: the last 14 days in 6-hour steps.
  const STEPS = 14 * 4;
  const [step, setStep] = useState(STEPS); // rightmost = now
  const [count, setCount] = useState<number | null>(null);
  const [nowCount, setNowCount] = useState<number | null>(null);
  const [asOf, setAsOf] = useState<Date>(new Date());
  const debounce = useRef<ReturnType<typeof setTimeout> | null>(null);

  const stepToDate = (s: number) => {
    const d = new Date();
    d.setTime(d.getTime() - (STEPS - s) * 6 * 3600 * 1000);
    return d;
  };

  const fetchCount = useCallback((d: Date, isNow: boolean) => {
    fetch(`/api/graph/as-of?t=${encodeURIComponent(d.toISOString())}`)
      .then((r) => r.json())
      .then((res) => {
        if (res?.success && res.data) {
          if (isNow) setNowCount(res.data.count ?? 0);
          setCount(res.data.count ?? 0);
        }
      })
      .catch(() => {});
  }, []);

  useEffect(() => {
    fetchCount(new Date(), true);
  }, [fetchCount]);

  const onSlide = (s: number) => {
    setStep(s);
    const d = stepToDate(s);
    setAsOf(d);
    if (debounce.current) clearTimeout(debounce.current);
    debounce.current = setTimeout(() => fetchCount(d, false), 250);
  };

  const pct = nowCount && count !== null && nowCount > 0 ? Math.round((count / nowCount) * 100) : null;
  const isNow = step === STEPS;

  return (
    <div className="flex flex-col sm:flex-row sm:items-center gap-3 px-4 py-3 bg-white/90 dark:bg-slate-900/60 border border-slate-200 dark:border-slate-800 rounded-xl backdrop-blur-sm">
      <span className="flex items-center gap-2 text-xs font-medium text-slate-500 whitespace-nowrap">
        <History size={14} className="text-indigo-500" />
        Time travel
      </span>
      <input
        type="range"
        min={0}
        max={STEPS}
        step={1}
        value={step}
        onChange={(e) => onSlide(parseInt(e.target.value, 10))}
        className="flex-1 accent-indigo-500 cursor-pointer"
        aria-label="Graph as-of time"
      />
      <div className="text-xs text-slate-600 dark:text-slate-300 whitespace-nowrap sm:w-72 sm:text-right">
        {isNow ? (
          <span>
            <b>Now</b>
            {nowCount !== null && <> · {nowCount} relationships known</>}
          </span>
        ) : (
          <span>
            As of <b>{asOf.toLocaleString(undefined, { month: "short", day: "numeric", hour: "2-digit", minute: "2-digit" })}</b>
            {count !== null && (
              <>
                {" "}· {count} relationships{pct !== null && <> ({pct}% of today)</>}
              </>
            )}
          </span>
        )}
      </div>
    </div>
  );
}
