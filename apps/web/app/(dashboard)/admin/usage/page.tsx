'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { BarChart3 } from 'lucide-react';

interface Rollup {
  metric: string;
  total: number;
}

const METRIC_LABELS: Record<string, string> = {
  rag_query: 'RAG queries',
  llm_tokens: 'LLM tokens',
  document_ingest: 'Documents ingested',
  agent_run: 'Agent runs',
  workflow_run: 'Workflow runs',
  connector_sync: 'Connector syncs',
};

const RANGES = [7, 30, 90];

export default function AdminUsagePage() {
  const [rollups, setRollups] = useState<Rollup[]>([]);
  const [days, setDays] = useState(30);
  const [since, setSince] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback((window: number) => {
    setLoading(true);
    setError(null);
    fetch(`/api/usage?days=${window}`)
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setError(d.error?.message || 'Failed to load usage.');
          return;
        }
        setRollups(Array.isArray(d.data?.usage) ? d.data.usage : []);
        setSince(d.data?.since ?? null);
      })
      .catch(() => setError('Failed to reach the usage service.'))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => { load(days); }, [days, load]);

  const max = Math.max(1, ...rollups.map(r => r.total));

  return (
    <DashboardLayout title="Usage & Billing">
      <div className="space-y-8 max-w-5xl mx-auto font-sans text-slate-700 dark:text-slate-300">

        <div className="flex items-end justify-between gap-4 flex-wrap">
          <div className="flex flex-col gap-2">
            <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight">Organization Usage</h2>
            <p className="text-sm text-slate-500 max-w-xl">
              Metered consumption for this organization{since ? ` since ${new Date(since).toLocaleDateString()}` : ''}.
            </p>
          </div>
          <div className="flex items-center gap-1.5">
            {RANGES.map(r => (
              <button
                key={r}
                onClick={() => setDays(r)}
                className={`px-3 py-1.5 rounded-lg text-[11px] font-bold transition border ${
                  days === r
                    ? 'bg-indigo-600 border-indigo-500 text-white'
                    : 'border-slate-300 dark:border-slate-700 text-slate-500 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'
                }`}
              >
                {r}d
              </button>
            ))}
          </div>
        </div>

        {error && (
          <div className="p-4 border border-rose-500/30 bg-rose-500/10 rounded-xl text-sm text-rose-300">{error}</div>
        )}

        {/* Metric tiles */}
        <div className="grid grid-cols-2 md:grid-cols-3 gap-4">
          {Object.entries(METRIC_LABELS).map(([metric, label]) => {
            const total = rollups.find(r => r.metric === metric)?.total ?? 0;
            return (
              <div key={metric} className="p-5 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl backdrop-blur-sm">
                <span className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">{label}</span>
                <div className="text-3xl font-extrabold text-slate-800 dark:text-slate-200 mt-2">
                  {loading ? <span className="inline-block h-8 w-16 rounded bg-slate-100 dark:bg-slate-800 animate-pulse" /> : total.toLocaleString()}
                </div>
              </div>
            );
          })}
        </div>

        {/* Horizontal bar comparison */}
        <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
            <BarChart3 size={16} className="text-indigo-400" /> Relative consumption
          </h3>
          {loading && <div className="h-24 rounded-xl bg-slate-200 dark:bg-slate-800/60 animate-pulse" />}
          {!loading && rollups.length === 0 && (
            <p className="py-8 text-center text-sm text-slate-600 dark:text-slate-400">No usage recorded in this window.</p>
          )}
          <div className="space-y-3">
            {rollups.map(r => (
              <div key={r.metric} className="space-y-1">
                <div className="flex justify-between text-[11px]">
                  <span className="font-semibold text-slate-500 dark:text-slate-400">{METRIC_LABELS[r.metric] || r.metric}</span>
                  <span className="font-mono text-slate-500">{r.total.toLocaleString()}</span>
                </div>
                <div className="h-2 rounded-full bg-white dark:bg-slate-950 overflow-hidden">
                  <div
                    className="h-full rounded-full bg-indigo-500/80 transition-all duration-500"
                    style={{ width: `${Math.max(2, (r.total / max) * 100)}%` }}
                  />
                </div>
              </div>
            ))}
          </div>
        </div>

      </div>
    </DashboardLayout>
  );
}
