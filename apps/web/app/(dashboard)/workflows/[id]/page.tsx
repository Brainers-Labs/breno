'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { useParams } from 'next/navigation';
import Link from 'next/link';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { ArrowLeft, CheckCircle2, CircleDashed, Lightbulb, RotateCcw, XCircle } from 'lucide-react';

interface WorkflowRun {
  id: string;
  status: string;
  created_at: string;
  updated_at: string;
}

interface WorkflowStep {
  id: string;
  node_id: string;
  agent_name: string;
  goal: string;
  status: string; // pending | running | waiting_approval | completed | failed | skipped
  duration_ms: number;
  error_msg?: string;
  step_order: number;
  retry_count: number;
  max_retries: number;
}

interface Reflection {
  id?: string;
  summary?: string;
  lessons?: string;
  score?: number;
}

// Canonical lowercase statuses from the API (run/step MarshalJSON): pending |
// running | succeeded | failed | suspended (awaiting approval) | retrying.
const statusStyles: Record<string, string> = {
  succeeded: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
  failed: 'border-rose-500/30 bg-rose-500/10 text-rose-600 dark:text-rose-400',
  cancelled: 'border-slate-300 dark:border-slate-500/30 bg-slate-100 dark:bg-slate-500/10 text-slate-500 dark:text-slate-400',
  skipped: 'border-slate-300 dark:border-slate-500/30 bg-slate-100 dark:bg-slate-500/10 text-slate-500 dark:text-slate-400',
  running: 'border-indigo-500/30 bg-indigo-500/10 text-indigo-600 dark:text-indigo-400',
  retrying: 'border-indigo-500/30 bg-indigo-500/10 text-indigo-600 dark:text-indigo-400',
  pending: 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400',
  suspended: 'border-amber-500/40 bg-amber-500/10 text-amber-600 dark:text-amber-300',
};

export default function WorkflowRunPage() {
  const params = useParams<{ id: string }>();
  const runId = params.id;

  const [run, setRun] = useState<WorkflowRun | null>(null);
  const [steps, setSteps] = useState<WorkflowStep[]>([]);
  const [reflection, setReflection] = useState<Reflection | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [acting, setActing] = useState(false);

  const load = useCallback(() => {
    if (!runId) return;
    setLoading(true);
    setError(null);
    Promise.all([
      fetch(`/api/agents/workflows/runs/${runId}`).then(r => r.json()),
      fetch(`/api/agents/workflows/runs/${runId}/steps`).then(r => r.json()),
    ])
      .then(([r, s]) => {
        if (r.success === false) { setError(r.error?.message || 'Run not found.'); return; }
        setRun(r.data ?? null);
        setSteps(Array.isArray(s.data) ? [...s.data].sort((a, b) => a.step_order - b.step_order) : []);
      })
      .catch(() => setError('Failed to reach the workflow service.'))
      .finally(() => setLoading(false));

    // Reflection exists only for finished runs; treat 404 as absence.
    fetch(`/api/agents/reflections/${runId}`)
      .then(r => (r.ok ? r.json() : null))
      .then(d => setReflection(d?.data ?? null))
      .catch(() => setReflection(null));
  }, [runId]);

  useEffect(() => { load(); }, [load]);

  const act = (path: string) => {
    setActing(true);
    fetch(path, { method: 'POST' })
      .then(r => r.json())
      .then(d => {
        if (d.success === false) { setError(d.error?.message || 'Action failed.'); return; }
        load();
      })
      .catch(() => setError('Action failed.'))
      .finally(() => setActing(false));
  };

  const cancellable = run && ['pending', 'running', 'suspended'].includes(run.status);
  const retryable = run && ['failed'].includes(run.status);

  return (
    <DashboardLayout title="Workflow Run">
      <div className="space-y-8 max-w-5xl mx-auto font-sans text-slate-700 dark:text-slate-300">

        <div className="flex items-center justify-between gap-4">
          <div className="flex flex-col gap-1">
            <Link href="/workflows" className="text-[11px] text-slate-500 hover:text-slate-800 dark:hover:text-slate-300 flex items-center gap-1">
              <ArrowLeft size={12} /> All runs
            </Link>
            <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight font-mono">
              {runId?.slice(0, 8)}
              {run && (
                <span className={`align-middle ml-3 text-[9px] font-sans font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${statusStyles[run.status] || statusStyles.pending}`}>
                  {run.status}
                </span>
              )}
            </h2>
          </div>
          <div className="flex items-center gap-2">
            {cancellable && (
              <button
                onClick={() => act(`/api/agents/workflows/runs/${runId}/cancel`)}
                disabled={acting}
                className="px-3 py-2 rounded-lg border border-rose-500/40 text-[11px] font-bold text-rose-400 hover:bg-rose-500/10 disabled:opacity-40 transition flex items-center gap-1.5"
              >
                <XCircle size={12} /> Cancel run
              </button>
            )}
            {retryable && (
              <button
                onClick={() => act(`/api/agents/workflows/runs/${runId}/retry`)}
                disabled={acting}
                className="px-3 py-2 rounded-lg border border-indigo-500/40 text-[11px] font-bold text-indigo-400 hover:bg-indigo-500/10 disabled:opacity-40 transition flex items-center gap-1.5"
              >
                <RotateCcw size={12} /> Retry run
              </button>
            )}
          </div>
        </div>

        {error && (
          <div className="p-4 border border-rose-500/30 bg-rose-500/10 rounded-xl text-sm text-rose-300">{error}</div>
        )}

        {/* Step timeline */}
        <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm">Step timeline</h3>
          {loading && <div className="h-24 rounded-xl bg-slate-200 dark:bg-slate-800/60 animate-pulse" />}
          {!loading && steps.length === 0 && (
            <p className="py-6 text-center text-sm text-slate-600 dark:text-slate-400">No steps recorded for this run.</p>
          )}
          <ol className="space-y-3">
            {steps.map(step => (
              <li key={step.id} className="p-4 bg-slate-50 dark:bg-slate-950/40 border border-slate-200 dark:border-slate-800/60 rounded-xl">
                <div className="flex items-center justify-between gap-3">
                  <div className="flex items-center gap-2.5">
                    {step.status === 'succeeded' ? (
                      <CheckCircle2 size={16} className="text-emerald-500 flex-shrink-0" />
                    ) : step.status === 'failed' ? (
                      <XCircle size={16} className="text-rose-500 flex-shrink-0" />
                    ) : (
                      <CircleDashed size={16} className="text-slate-500 flex-shrink-0" />
                    )}
                    <div>
                      <span className="text-xs font-bold text-slate-800 dark:text-slate-200">
                        {step.step_order}. {step.node_id}
                      </span>
                      <span className="text-[10px] text-slate-500 font-mono ml-2">{step.agent_name}</span>
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <span className={`text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${statusStyles[step.status] || statusStyles.pending}`}>
                      {step.status}
                    </span>
                    {step.status === 'suspended' && (
                      <>
                        <button
                          onClick={() => act(`/api/agents/workflows/steps/${step.id}/approve`)}
                          disabled={acting}
                          className="px-3 py-1.5 rounded-lg bg-emerald-600 hover:bg-emerald-500 disabled:opacity-40 text-[11px] font-bold text-white transition"
                        >
                          Approve
                        </button>
                        <button
                          onClick={() => act(`/api/agents/workflows/steps/${step.id}/reject`)}
                          disabled={acting}
                          className="px-3 py-1.5 rounded-lg border border-slate-300 dark:border-slate-700 disabled:opacity-40 text-[11px] font-bold text-rose-600 dark:text-rose-400 transition"
                        >
                          Reject
                        </button>
                      </>
                    )}
                  </div>
                </div>
                <p className="text-[11px] text-slate-500 mt-2">{step.goal}</p>
                {step.error_msg && <p className="text-[11px] text-rose-400 mt-1">{step.error_msg}</p>}
                <div className="text-[10px] text-slate-600 dark:text-slate-400 font-mono mt-1.5">
                  {step.duration_ms} ms · retries {step.retry_count}/{step.max_retries}
                </div>
              </li>
            ))}
          </ol>
        </div>

        {/* Reflection */}
        {reflection && (reflection.summary || reflection.lessons) && (
          <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-indigo-500/30 rounded-2xl space-y-2 backdrop-blur-md">
            <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
              <Lightbulb size={16} className="text-indigo-400" /> Post-run reflection
            </h3>
            {reflection.summary && <p className="text-xs text-slate-500 dark:text-slate-400">{reflection.summary}</p>}
            {reflection.lessons && <p className="text-xs text-slate-500">{reflection.lessons}</p>}
          </div>
        )}

      </div>
    </DashboardLayout>
  );
}
