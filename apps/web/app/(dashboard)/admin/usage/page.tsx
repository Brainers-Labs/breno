'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { KpiTile } from '@/components/dashboard/kpi-tile';
import { ProgressBar } from '@/components/ui/progress-bar';
import { Card } from '@/components/ui/card';
import {
  BarChart3, Users, Building2, Loader2, Search, Cpu, FileText, Bot, Workflow, Plug,
} from 'lucide-react';

interface Rollup {
  metric: string;
  total: number;
}

interface PerUserRollup {
  user_id: string;
  metric: string;
  total: number;
}

const METRICS: Array<{ key: string; label: string; icon: typeof Search; tone: 'primary' | 'accent' | 'info' | 'success' }> = [
  { key: 'rag_query', label: 'RAG queries', icon: Search, tone: 'primary' },
  { key: 'llm_tokens', label: 'LLM tokens', icon: Cpu, tone: 'accent' },
  { key: 'document_ingest', label: 'Documents ingested', icon: FileText, tone: 'info' },
  { key: 'agent_run', label: 'Agent runs', icon: Bot, tone: 'success' },
  { key: 'workflow_run', label: 'Workflow runs', icon: Workflow, tone: 'accent' },
  { key: 'connector_sync', label: 'Connector syncs', icon: Plug, tone: 'info' },
];
const METRIC_LABELS: Record<string, string> = Object.fromEntries(METRICS.map(m => [m.key, m.label]));

const RANGES = [7, 30, 90];
type View = 'org' | 'users';

export default function AdminUsagePage() {
  const [rollups, setRollups] = useState<Rollup[]>([]);
  const [userRollups, setUserRollups] = useState<PerUserRollup[]>([]);
  const [days, setDays] = useState(30);
  const [since, setSince] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [userLoading, setUserLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [view, setView] = useState<View>('org');

  const loadOrgUsage = useCallback((window: number) => {
    setLoading(true);
    setError(null);
    fetch(`/api/usage?days=${window}`)
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setError(d.error?.message || 'Failed to load usage.');
          return;
        }
        const usage = d.data?.usage ?? d.usage ?? [];
        const s = d.data?.since ?? d.since ?? null;
        setRollups(Array.isArray(usage) ? usage : []);
        setSince(s);
      })
      .catch(() => setError('Failed to reach the usage service.'))
      .finally(() => setLoading(false));
  }, []);

  const loadUserUsage = useCallback((window: number) => {
    setUserLoading(true);
    fetch(`/api/usage/users?days=${window}`)
      .then(r => r.json())
      .then(d => {
        const usage = d.data?.usage ?? d.usage ?? [];
        const s = d.data?.since ?? d.since ?? null;
        setUserRollups(Array.isArray(usage) ? usage : []);
        if (s) setSince(s);
      })
      .catch(() => {}) // silent — non-critical
      .finally(() => setUserLoading(false));
  }, []);

  useEffect(() => { loadOrgUsage(days); loadUserUsage(days); }, [days, loadOrgUsage, loadUserUsage]);

  const max = Math.max(1, ...rollups.map(r => r.total));

  // Group per-user data by user_id
  const userMap = new Map<string, Map<string, number>>();
  for (const ur of userRollups) {
    if (!userMap.has(ur.user_id)) userMap.set(ur.user_id, new Map());
    userMap.get(ur.user_id)!.set(ur.metric, ur.total);
  }
  const userIds = Array.from(userMap.keys()).sort();

  return (
    <DashboardLayout title="Usage & Billing">
      <div className="space-y-8 max-w-6xl mx-auto font-sans text-slate-700 dark:text-av-mist">

        {/* Header */}
        <div className="flex items-end justify-between gap-4 flex-wrap">
          <div className="flex flex-col gap-2">
            <h2 className="font-display text-2xl font-bold text-slate-800 dark:text-white tracking-tight">Organization Usage</h2>
            <p className="text-sm text-slate-500 dark:text-av-faint max-w-xl">
              Metered consumption for this organization{since ? ` since ${new Date(since).toLocaleDateString()}` : ''}.
            </p>
          </div>
          <div className="flex items-center gap-3">
            {/* View toggle */}
            <div className="flex items-center gap-1 p-0.5 rounded-lg bg-slate-100 dark:bg-white/[0.04] dark:border dark:border-white/[0.08]">
              <button
                onClick={() => setView('org')}
                className={`flex items-center gap-1.5 px-3 py-1.5 rounded-md text-[11px] font-bold transition ${
                  view === 'org'
                    ? 'bg-white dark:bg-brand-emerald/20 shadow-sm dark:shadow-none text-slate-800 dark:text-white'
                    : 'text-slate-500 dark:text-av-faint hover:text-slate-700 dark:hover:text-av-mist'
                }`}
              >
                <Building2 size={13} />
                Org Total
              </button>
              <button
                onClick={() => setView('users')}
                className={`flex items-center gap-1.5 px-3 py-1.5 rounded-md text-[11px] font-bold transition ${
                  view === 'users'
                    ? 'bg-white dark:bg-brand-emerald/20 shadow-sm dark:shadow-none text-slate-800 dark:text-white'
                    : 'text-slate-500 dark:text-av-faint hover:text-slate-700 dark:hover:text-av-mist'
                }`}
              >
                <Users size={13} />
                Per Member
              </button>
            </div>
            {/* Time range */}
            {RANGES.map(r => (
              <button
                key={r}
                onClick={() => setDays(r)}
                className={`px-3 py-1.5 rounded-lg text-[11px] font-bold transition border ${
                  days === r
                    ? 'bg-brand-emerald border-brand-emerald text-white dark:shadow-[0_0_16px_rgba(23,107,91,0.4)]'
                    : 'border-slate-300 dark:border-white/[0.08] text-slate-500 dark:text-av-faint hover:text-slate-900 dark:hover:text-white'
                }`}
              >
                {r}d
              </button>
            ))}
          </div>
        </div>

        {error && (
          <div className="p-4 border border-red-500/30 bg-red-500/10 rounded-xl text-sm text-red-400">{error}</div>
        )}

        {/* ─── Org Total View ─── */}
        {view === 'org' && (
          <>
            {/* Metric tiles */}
            <div className="grid grid-cols-2 md:grid-cols-3 gap-4">
              {METRICS.map(({ key, label, icon, tone }) => {
                const total = rollups.find(r => r.metric === key)?.total ?? 0;
                return (
                  <KpiTile
                    key={key}
                    label={label}
                    value={total.toLocaleString()}
                    detail={`Last ${days} days`}
                    icon={icon}
                    tone={tone}
                    loading={loading}
                  />
                );
              })}
            </div>

            {/* Relative consumption */}
            <Card className="p-6 space-y-4">
              <h3 className="font-display font-bold text-slate-800 dark:text-white text-sm flex items-center gap-2">
                <BarChart3 size={16} className="text-brand-emerald dark:text-brand-mint" /> Relative consumption
              </h3>
              {loading && <div className="h-24 rounded-xl bg-slate-200 dark:bg-white/[0.04] animate-pulse" />}
              {!loading && rollups.length === 0 && (
                <p className="py-8 text-center text-sm text-slate-600 dark:text-av-faint">No usage recorded in this window.</p>
              )}
              <div className="space-y-3">
                {rollups.map(r => (
                  <ProgressBar
                    key={r.metric}
                    label={METRIC_LABELS[r.metric] || r.metric}
                    value={r.total}
                    max={max}
                    color="#6366F1"
                  />
                ))}
              </div>
            </Card>
          </>
        )}

        {/* ─── Per Member View ─── */}
        {view === 'users' && (
          <>
            {/* Loading state */}
            {userLoading && (
              <div className="flex items-center justify-center py-12 text-slate-400 dark:text-av-faint">
                <Loader2 size={20} className="animate-spin mr-2" />
                Loading per-member usage...
              </div>
            )}

            {/* Empty state */}
            {!userLoading && userIds.length === 0 && (
              <div className="py-12 text-center text-sm text-slate-500 dark:text-av-faint">
                <Users size={32} className="mx-auto mb-3 text-slate-300 dark:text-white/20" />
                <p>No per-member usage data available yet.</p>
                <p className="text-xs text-slate-400 dark:text-av-faint/70 mt-1">Per-member tracking is enabled for new usage events.</p>
              </div>
            )}

            {/* Per-user table */}
            {!userLoading && userIds.length > 0 && (
              <Card className="p-0 overflow-hidden">
                <div className="overflow-x-auto">
                  <table className="w-full text-left text-xs">
                    <thead>
                      <tr className="border-b border-slate-200 dark:border-white/[0.08] text-[11px] uppercase font-bold tracking-wider text-slate-500 dark:text-av-faint bg-slate-50 dark:bg-white/[0.02]">
                        <th className="px-5 py-3">User ID</th>
                        {METRICS.map(({ key, label }) => (
                          <th key={key} className="px-4 py-3 text-right">{label}</th>
                        ))}
                        <th className="px-4 py-3 text-right">Total</th>
                      </tr>
                    </thead>
                    <tbody>
                      {userIds.map(uid => {
                        const metrics = userMap.get(uid)!;
                        let userTotal = 0;
                        return (
                          <tr key={uid} className="border-b border-slate-200 dark:border-white/[0.06] last:border-0 hover:bg-slate-50 dark:hover:bg-white/[0.03] transition-colors">
                            <td className="px-5 py-3 font-mono text-slate-700 dark:text-av-mist font-semibold text-[11px]">
                              {uid === 'unknown' ? '— (legacy)' : uid.slice(0, 12) + '...'}
                            </td>
                            {METRICS.map(({ key }) => {
                              const val = metrics.get(key) ?? 0;
                              userTotal += val;
                              return (
                                <td key={key} className="px-4 py-3 text-right font-mono text-slate-600 dark:text-av-mist/80">
                                  {val.toLocaleString()}
                                </td>
                              );
                            })}
                            <td className="px-4 py-3 text-right font-bold font-mono text-brand-emerald dark:text-brand-mint">
                              {userTotal.toLocaleString()}
                            </td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              </Card>
            )}
          </>
        )}
      </div>
    </DashboardLayout>
  );
}
