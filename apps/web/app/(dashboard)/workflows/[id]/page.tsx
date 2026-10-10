'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { useParams } from 'next/navigation';
import Link from 'next/link';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { AlertCircle, ArrowLeft, CheckCircle2, CircleDashed, Lightbulb, RotateCcw, XCircle } from 'lucide-react';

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
  succeeded: 'border-hairline bg-surface-subtle text-secondary',
  failed: 'border-hairline bg-surface-subtle text-secondary',
  cancelled: 'border-hairline-strong bg-surface-subtle text-secondary',
  skipped: 'border-hairline-strong bg-surface-subtle text-secondary',
  running: 'border-hairline bg-surface-subtle text-secondary',
  retrying: 'border-hairline bg-surface-subtle text-secondary',
  pending: 'border-hairline bg-surface-subtle text-secondary',
  suspended: 'border-hairline bg-surface-subtle text-secondary',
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
      <div className="space-y-8 max-w-5xl mx-auto font-sans text-secondary">

        <div className="flex items-center justify-between gap-4">
          <div className="flex flex-col gap-1">
            <Link href="/workflows" className="text-[11px] text-secondary hover:text-primary dark:hover:text-secondary flex items-center gap-1">
              <ArrowLeft size={12} /> All runs
            </Link>
            <h2 className="text-2xl font-bold text-primary tracking-tight font-mono">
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
                className="px-3 py-2 rounded-lg border border-hairline-strong text-[11px] font-bold text-secondary hover:bg-surface-subtle disabled:opacity-40 transition flex items-center gap-1.5"
              >
                <XCircle size={12} /> Cancel run
              </button>
            )}
            {retryable && (
              <button
                onClick={() => act(`/api/agents/workflows/runs/${runId}/retry`)}
                disabled={acting}
                className="px-3 py-2 rounded-lg border border-hairline-strong text-[11px] font-bold text-secondary hover:bg-surface-subtle disabled:opacity-40 transition flex items-center gap-1.5"
              >
                <RotateCcw size={12} /> Retry run
              </button>
            )}
          </div>
        </div>

        {error && (
          <div className="p-4 border border-hairline bg-surface-subtle rounded-xl text-sm text-secondary flex items-center gap-2"><AlertCircle size={15} className="shrink-0" /> {error}</div>
        )}

        {/* Step timeline */}
        <div className="p-6 bg-surface border border-hairline rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-primary text-sm">Step timeline</h3>
          {loading && <div className="h-24 rounded-xl bg-surface-subtle animate-pulse" />}
          {!loading && steps.length === 0 && (
            <p className="py-6 text-center text-sm text-secondary">No steps recorded for this run.</p>
          )}
          <ol className="space-y-3">
            {steps.map(step => (
              <li key={step.id} className="p-4 bg-surface-subtle border border-hairline rounded-xl">
                <div className="flex items-center justify-between gap-3">
                  <div className="flex items-center gap-2.5">
                    {step.status === 'succeeded' ? (
                      <CheckCircle2 size={16} className="text-secondary flex-shrink-0" />
                    ) : step.status === 'failed' ? (
                      <XCircle size={16} className="text-secondary flex-shrink-0" />
                    ) : (
                      <CircleDashed size={16} className="text-secondary flex-shrink-0" />
                    )}
                    <div>
                      <span className="text-xs font-bold text-primary">
                        {step.step_order}. {step.node_id}
                      </span>
                      <span className="text-[10px] text-secondary font-mono ml-2">{step.agent_name}</span>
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
                          className="px-3 py-1.5 rounded-lg bg-action-primary hover:bg-action-primary-hover disabled:opacity-40 text-[11px] font-bold text-action-primary-text transition"
                        >
                          Approve
                        </button>
                        <button
                          onClick={() => act(`/api/agents/workflows/steps/${step.id}/reject`)}
                          disabled={acting}
                          className="px-3 py-1.5 rounded-lg border border-hairline-strong disabled:opacity-40 text-[11px] font-bold text-secondary transition"
                        >
                          Reject
                        </button>
                      </>
                    )}
                  </div>
                </div>
                <p className="text-[11px] text-secondary mt-2">{step.goal}</p>
                {step.error_msg && <p className="text-[11px] text-secondary mt-1">{step.error_msg}</p>}
                <div className="text-[10px] text-secondary font-mono mt-1.5">
                  {step.duration_ms} ms · retries {step.retry_count}/{step.max_retries}
                </div>
              </li>
            ))}
          </ol>
        </div>

        {/* Reflection */}
        {reflection && (reflection.summary || reflection.lessons) && (
          <div className="p-6 bg-surface border border-hairline rounded-2xl space-y-2 backdrop-blur-md">
            <h3 className="font-bold text-primary text-sm flex items-center gap-2">
              <Lightbulb size={16} className="text-intelligence-accent" /> Post-run reflection
            </h3>
            {reflection.summary && <p className="text-xs text-secondary">{reflection.summary}</p>}
            {reflection.lessons && <p className="text-xs text-secondary">{reflection.lessons}</p>}
          </div>
        )}

      </div>
    </DashboardLayout>
  );
}
