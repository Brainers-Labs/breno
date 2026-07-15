'use client';

import React, { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Workflow, Plus, Trash2, Play, Loader2 } from 'lucide-react';

interface WorkflowRun {
  id: string;
  workflow_version_id: string;
  status: string;
  created_at: string;
  updated_at: string;
}
interface AgentInfo { name: string; role: string }
interface StepDraft { node_id: string; agent_name: string; goal: string; depends_on: string[] }

// Canonical lowercase statuses from the API (WorkflowRunStatus MarshalJSON).
const statusStyles: Record<string, string> = {
  succeeded: 'border-emerald-500/30 bg-emerald-500/10 text-emerald-600 dark:text-emerald-400',
  failed: 'border-rose-500/30 bg-rose-500/10 text-rose-600 dark:text-rose-400',
  cancelled: 'border-slate-300 dark:border-slate-500/30 bg-slate-100 dark:bg-slate-500/10 text-slate-500',
  running: 'border-indigo-500/30 bg-indigo-500/10 text-indigo-600 dark:text-indigo-400',
  retrying: 'border-indigo-500/30 bg-indigo-500/10 text-indigo-600 dark:text-indigo-400',
  pending: 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400',
  suspended: 'border-amber-500/30 bg-amber-500/10 text-amber-600 dark:text-amber-400',
};
const styleFor = (s: string) => statusStyles[s] || 'border-slate-300 dark:border-slate-700 bg-slate-100 dark:bg-slate-800 text-slate-500';

const inputCls = 'bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2 rounded-lg text-xs outline-none transition';

export default function WorkflowsPage() {
  const [runs, setRuns] = useState<WorkflowRun[]>([]);
  const [agents, setAgents] = useState<AgentInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [name, setName] = useState('');
  const [steps, setSteps] = useState<StepDraft[]>([{ node_id: 'step1', agent_name: '', goal: '', depends_on: [] }]);
  const [running, setRunning] = useState(false);

  const loadRuns = useCallback(() => {
    fetch('/api/agents/workflows/runs')
      .then(r => r.json())
      .then(d => { if (d.success !== false) setRuns(Array.isArray(d.data) ? d.data : []); })
      .catch(() => setError('Failed to reach the workflow service.'))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    loadRuns();
    fetch('/api/agents').then(r => r.json()).then(d => setAgents(Array.isArray(d.data) ? d.data : [])).catch(() => {});
  }, [loadRuns]);

  const addStep = () => setSteps(s => [...s, { node_id: `step${s.length + 1}`, agent_name: '', goal: '', depends_on: s.length ? [s[s.length - 1].node_id] : [] }]);
  const removeStep = (i: number) => setSteps(s => s.filter((_, j) => j !== i));
  const updateStep = (i: number, patch: Partial<StepDraft>) => setSteps(s => s.map((st, j) => j === i ? { ...st, ...patch } : st));

  const createAndRun = async () => {
    if (!name.trim() || steps.some(s => !s.agent_name || !s.goal.trim())) {
      setError('Give the workflow a name and every step an agent + goal.');
      setTimeout(() => setError(null), 3500);
      return;
    }
    setRunning(true); setError(null);
    try {
      const created = await (await fetch('/api/agents/workflows', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name, description: 'Created from the UI', steps }),
      })).json();
      const versionId = created.data?.version_id;
      if (!versionId) { setError(created.error?.message || 'Failed to create workflow.'); return; }
      await fetch(`/api/agents/workflows/versions/${versionId}/run`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ context: {} }),
      });
      setName(''); setSteps([{ node_id: 'step1', agent_name: '', goal: '', depends_on: [] }]);
      setTimeout(loadRuns, 500);
    } catch { setError('Failed to create and run the workflow.'); }
    finally { setRunning(false); }
  };

  return (
    <DashboardLayout title="Workflows">
      <div className="space-y-6 max-w-6xl mx-auto">
        <div>
          <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight">Workflows</h2>
          <p className="text-sm text-slate-500 mt-1">Author multi-step agent workflows with dependencies and human-approval gates, then run and monitor them.</p>
        </div>

        {error && <div className="p-3 border border-rose-500/30 bg-rose-500/10 rounded-xl text-sm text-rose-600 dark:text-rose-300">{error}</div>}

        {/* Authoring */}
        <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2"><Plus size={16} className="text-indigo-400" /> New Workflow</h3>
          <input value={name} onChange={e => setName(e.target.value)} placeholder="Workflow name, e.g. 'Weekly compliance review'" className={`w-full ${inputCls} py-2.5 text-sm`} />
          <div className="space-y-2">
            {steps.map((s, i) => (
              <div key={i} className="grid grid-cols-1 md:grid-cols-[90px_170px_1fr_auto] gap-2 items-center">
                <span className="text-[10px] font-mono text-slate-400">{s.node_id}</span>
                <select value={s.agent_name} onChange={e => updateStep(i, { agent_name: e.target.value })} className={inputCls}>
                  <option value="">agent…</option>
                  <option value="HumanApproval">HumanApproval (gate)</option>
                  {agents.map(a => <option key={a.name} value={a.name}>{a.name}</option>)}
                </select>
                <input value={s.goal} onChange={e => updateStep(i, { goal: e.target.value })} placeholder="step goal" className={inputCls} />
                <button onClick={() => removeStep(i)} disabled={steps.length === 1} className="text-slate-400 hover:text-rose-500 disabled:opacity-30 p-1"><Trash2 size={14} /></button>
              </div>
            ))}
          </div>
          <div className="flex items-center gap-3">
            <button onClick={addStep} className="text-xs font-semibold text-indigo-500 hover:text-indigo-600 flex items-center gap-1"><Plus size={13} /> Add step</button>
            <div className="flex-1" />
            <button onClick={createAndRun} disabled={running} className="px-4 py-2 rounded-lg bg-indigo-600 hover:bg-indigo-500 disabled:opacity-40 text-xs font-bold text-white flex items-center gap-2 transition">
              {running ? <Loader2 size={13} className="animate-spin" /> : <Play size={13} />} Create &amp; Run
            </button>
          </div>
          <p className="text-[11px] text-slate-400">Steps run in order with dependencies; each later step depends on the previous by default. Add a <code className="text-indigo-500">HumanApproval</code> step to gate execution.</p>
        </div>

        {/* Runs */}
        <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2"><Workflow size={16} className="text-indigo-400" /> Runs</h3>
          {loading && <div className="h-24 rounded-xl bg-slate-200 dark:bg-slate-800/60 animate-pulse" />}
          {!loading && runs.length === 0 && <p className="py-8 text-center text-sm text-slate-500">No workflow runs yet. Create one above.</p>}
          {runs.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase font-bold tracking-wider text-slate-500">
                    <th className="pb-3">Run</th><th className="pb-3">Status</th><th className="pb-3">Started</th><th className="pb-3 text-right">Detail</th>
                  </tr>
                </thead>
                <tbody>
                  {runs.map(run => (
                    <tr key={run.id} className="border-b border-slate-100 dark:border-slate-800/60 hover:bg-slate-50 dark:hover:bg-slate-950/20 transition">
                      <td className="py-3.5 pr-4 font-mono text-[10px] text-slate-500">{run.id.slice(0, 8)}</td>
                      <td className="py-3.5"><span className={`text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${styleFor(run.status)}`}>{run.status}</span></td>
                      <td className="py-3.5 text-slate-500 font-mono text-[10px]">{new Date(run.created_at).toLocaleString()}</td>
                      <td className="py-3.5 text-right"><Link href={`/workflows/${run.id}`} className="text-[11px] font-bold text-indigo-500 hover:text-indigo-400 underline underline-offset-2">Open →</Link></td>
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
