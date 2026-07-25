"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { GitMerge, Share2, Scale, PauseCircle, CheckCircle2 } from "lucide-react";

interface Queues {
  merge_candidates: number;
  relationship_proposals: number;
  open_conflicts: number;
  suspended_workflows: number;
}

const QUEUE_META = [
  { key: "open_conflicts", label: "Contested facts", icon: Scale, href: "/trust" },
  { key: "suspended_workflows", label: "Workflow approvals", icon: PauseCircle, href: "/workflows" },
  { key: "merge_candidates", label: "Entity merges", icon: GitMerge, href: "/graph" },
  { key: "relationship_proposals", label: "Relationship proposals", icon: Share2, href: "/graph" },
] as const;

/**
 * The dashboard's decision surface (P7.2): every human-review queue the
 * platform accumulates — contested facts, suspended workflow approvals,
 * entity merges, discovered relationships — in one glance.
 */
export function DecisionQueue() {
  const [queues, setQueues] = useState<Queues | null>(null);
  const [total, setTotal] = useState(0);
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    let alive = true;
    fetch("/api/decisions")
      .then((r) => r.json())
      .then((d) => {
        if (alive && d?.success && d.data) {
          setQueues(d.data.queues);
          setTotal(d.data.total ?? 0);
          setLoaded(true);
        }
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, []);

  return (
    <div className="rounded-lg border border-slate-200/70 dark:border-white/[0.08] bg-surface dark:bg-av-surface/90 dark:backdrop-blur-xl dark:shadow-[0_1px_2px_rgba(0,0,0,0.24),0_1px_3px_rgba(0,0,0,0.32)] p-5">
      <div className="flex items-center justify-between mb-1">
        <h3 className="font-display font-semibold text-slate-900 dark:text-white">Needs your decision</h3>
        {!loaded ? (
          <span className="text-xs text-slate-400 dark:text-av-faint">…</span>
        ) : total > 0 ? (
          <span className="text-xs font-bold rounded-full bg-amber-500/15 text-amber-600 dark:bg-av-amber/15 dark:text-av-amber px-2 py-0.5">
            {total} pending
          </span>
        ) : (
          <span className="inline-flex items-center gap-1 text-xs text-emerald-600 dark:text-av-emerald">
            <CheckCircle2 size={13} /> all clear
          </span>
        )}
      </div>
      <p className="text-xs text-slate-500 dark:text-av-faint mb-4">
        Human judgment the brain is waiting on — nothing here decides itself.
      </p>
      <ul className="space-y-2">
        {QUEUE_META.map(({ key, label, icon: Icon, href }) => {
          const n = queues?.[key] ?? 0;
          return (
            <li key={key}>
              <Link
                href={href}
                className="flex items-center justify-between rounded-lg px-3 py-2 hover:bg-slate-100 dark:hover:bg-white/[0.05] transition-colors"
              >
                <span className="flex items-center gap-2 text-sm text-slate-700 dark:text-av-mist">
                  <Icon size={15} className="text-slate-400 dark:text-av-faint" />
                  {label}
                </span>
                <span
                  className={
                    !loaded
                      ? "text-sm text-slate-400 dark:text-av-faint"
                      : n > 0
                      ? "text-sm font-bold text-amber-600 dark:text-av-amber"
                      : "text-sm text-slate-400 dark:text-av-faint"
                  }
                >
                  {loaded ? n : "—"}
                </span>
              </Link>
            </li>
          );
        })}
      </ul>
    </div>
  );
}
