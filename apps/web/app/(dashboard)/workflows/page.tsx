'use client';

import React, { useEffect, useState } from 'react';
import Link from 'next/link';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Workflow } from 'lucide-react';

interface WorkflowRun {
  id: string;
  workflow_version_id: string;
  status: string;
  created_at: string;
  updated_at: string;
}

const statusStyles: Record<string, string> = {
  completed: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-400',
  failed: 'border-rose-500/30 bg-rose-500/10 text-rose-400',
  cancelled: 'border-slate-300 dark:border-slate-500/30 bg-slate-100 dark:bg-slate-500/10 text-slate-500 dark:text-slate-400',
  running: 'border-indigo-500/30 bg-indigo-500/10 text-indigo-400',
  pending: 'border-amber-500/30 bg-amber-500/10 text-amber-400',
  waiting_approval: 'border-amber-500/30 bg-amber-500/10 text-amber-400',
};

export default function WorkflowsPage() {
  const [runs, setRuns] = useState<WorkflowRun[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    fetch('/api/agents/workflows/runs')
      .then(r => r.json())
      .then(d => {
        if (d.success === false) { setError('Failed to load workflow runs.'); return; }
        setRuns(Array.isArray(d.data) ? d.data : []);
      })
      .catch(() => setError('Failed to reach the workflow service.'))
      .finally(() => setLoading(false));
  }, []);

  return (
    <DashboardLayout title="Workflows">
      <div className="space-y-8 max-w-6xl mx-auto font-sans text-slate-700 dark:text-slate-300">

        <div className="flex flex-col gap-2">
          <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight">Workflow Runs</h2>
          <p className="text-sm text-slate-500 max-w-xl">
            Multi-step agent workflows executed for this organization, with human-approval gates.
          </p>
        </div>

        {error && (
          <div className="p-4 border border-rose-500/30 bg-rose-500/10 rounded-xl text-sm text-rose-300">{error}</div>
        )}

        <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
            <Workflow size={16} className="text-indigo-400" />
            Runs
          </h3>

          {loading && <div className="h-24 rounded-xl bg-slate-200 dark:bg-slate-800/60 animate-pulse" />}
          {!loading && runs.length === 0 && (
            <p className="py-8 text-center text-sm text-slate-600 dark:text-slate-400">No workflow runs yet for this organization.</p>
          )}

          {runs.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase font-bold tracking-wider text-slate-500">
                    <th className="pb-3">Run</th>
                    <th className="pb-3">Status</th>
                    <th className="pb-3">Started</th>
                    <th className="pb-3">Updated</th>
                    <th className="pb-3 text-right">Detail</th>
                  </tr>
                </thead>
                <tbody>
                  {runs.map(run => (
                    <tr key={run.id} className="border-b border-slate-200 dark:border-slate-900 hover:bg-slate-100 dark:hover:bg-slate-950/20 transition">
                      <td className="py-3.5 pr-4 font-mono text-[10px] text-slate-500 dark:text-slate-400">{run.id.slice(0, 8)}</td>
                      <td className="py-3.5">
                        <span className={`text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${statusStyles[run.status] || statusStyles.pending}`}>
                          {run.status}
                        </span>
                      </td>
                      <td className="py-3.5 text-slate-500 font-mono text-[10px]">{new Date(run.created_at).toLocaleString()}</td>
                      <td className="py-3.5 text-slate-500 font-mono text-[10px]">{new Date(run.updated_at).toLocaleString()}</td>
                      <td className="py-3.5 text-right">
                        <Link
                          href={`/workflows/${run.id}`}
                          className="text-[11px] font-bold text-indigo-400 hover:text-indigo-300 underline underline-offset-2"
                        >
                          Open →
                        </Link>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

      </div>
    </DashboardLayout>
  );
}
