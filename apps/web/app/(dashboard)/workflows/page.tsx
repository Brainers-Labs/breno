'use client';

import React, { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { AlertCircle, Workflow, Plus, Trash2, Play, Loader2 } from 'lucide-react';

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
  succeeded: 'border-hairline bg-surface-subtle text-secondary',
  failed: 'border-hairline bg-surface-subtle text-secondary',
  cancelled: 'border-hairline-strong bg-surface-subtle text-secondary',
  running: 'border-hairline bg-surface-subtle text-secondary',
  retrying: 'border-hairline bg-surface-subtle text-secondary',
  pending: 'border-hairline bg-surface-subtle text-secondary',
  suspended: 'border-hairline bg-surface-subtle text-secondary',
};
const styleFor = (s: string) => statusStyles[s] || 'border-hairline-strong bg-surface-subtle text-secondary';

const inputCls = 'bg-surface border border-hairline focus:border-action-primary text-primary px-3 py-2 rounded-lg text-xs outline-none transition';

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
          <h2 className="text-2xl font-bold text-primary tracking-tight">Workflows</h2>
          <p className="text-sm text-secondary mt-1">Author multi-step agent workflows with dependencies and human-approval gates, then run and monitor them.</p>
        </div>

        {error && <div className="p-3 border border-hairline bg-surface-subtle rounded-xl text-sm text-secondary flex items-center gap-2"><AlertCircle size={15} className="shrink-0" /> {error}</div>}

        {/* Authoring */}
        <div className="p-6 bg-surface border border-hairline rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-primary text-sm flex items-center gap-2"><Plus size={16} className="text-action-primary" /> New Workflow</h3>
          <input value={name} onChange={e => setName(e.target.value)} placeholder="Workflow name, e.g. 'Weekly compliance review'" className={`w-full ${inputCls} py-2.5 text-sm`} />
          <div className="space-y-2">
            {steps.map((s, i) => (
              <div key={i} className="grid grid-cols-1 md:grid-cols-[90px_170px_1fr_auto] gap-2 items-center">
                <span className="text-[10px] font-mono text-secondary">{s.node_id}</span>
                <select value={s.agent_name} onChange={e => updateStep(i, { agent_name: e.target.value })} className={inputCls}>
                  <option value="">agent…</option>
                  <option value="HumanApproval">HumanApproval (gate)</option>
                  {agents.map(a => <option key={a.name} value={a.name}>{a.name}</option>)}
                </select>
                <input value={s.goal} onChange={e => updateStep(i, { goal: e.target.value })} placeholder="step goal" className={inputCls} />
                <button onClick={() => removeStep(i)} disabled={steps.length === 1} className="text-secondary hover:text-primary disabled:opacity-30 p-1"><Trash2 size={14} /></button>
              </div>
            ))}
          </div>
          <div className="flex items-center gap-3">
            <button onClick={addStep} className="text-xs font-semibold text-action-primary hover:text-action-primary-hover flex items-center gap-1"><Plus size={13} /> Add step</button>
            <div className="flex-1" />
            <button onClick={createAndRun} disabled={running} className="px-4 py-2 rounded-lg bg-action-primary hover:bg-action-primary-hover disabled:opacity-40 text-xs font-bold text-action-primary-text flex items-center gap-2 transition">
              {running ? <Loader2 size={13} className="animate-spin" /> : <Play size={13} />} Create &amp; Run
            </button>
          </div>
          <p className="text-[11px] text-secondary">Steps run in order with dependencies; each later step depends on the previous by default. Add a <code className="text-action-primary">HumanApproval</code> step to gate execution.</p>
        </div>

        {/* Runs */}
        <div className="p-6 bg-surface border border-hairline rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-primary text-sm flex items-center gap-2"><Workflow size={16} className="text-action-primary" /> Runs</h3>
          {loading && <div className="h-24 rounded-xl bg-surface-subtle animate-pulse" />}
          {!loading && runs.length === 0 && <p className="py-8 text-center text-sm text-secondary">No workflow runs yet. Create one above.</p>}
          {runs.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-hairline text-[10px] uppercase font-bold tracking-wider text-secondary">
                    <th className="pb-3">Run</th><th className="pb-3">Status</th><th className="pb-3">Started</th><th className="pb-3 text-right">Detail</th>
                  </tr>
                </thead>
                <tbody>
                  {runs.map(run => (
                    <tr key={run.id} className="border-b border-hairline hover:bg-surface-subtle transition">
                      <td className="py-3.5 pr-4 font-mono text-[10px] text-secondary">{run.id.slice(0, 8)}</td>
                      <td className="py-3.5"><span className={`text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${styleFor(run.status)}`}>{run.status}</span></td>
                      <td className="py-3.5 text-secondary font-mono text-[10px]">{new Date(run.created_at).toLocaleString()}</td>
                      <td className="py-3.5 text-right"><Link href={`/workflows/${run.id}`} className="text-[11px] font-bold text-action-primary hover:text-action-primary-hover underline underline-offset-2">Open →</Link></td>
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
