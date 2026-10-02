'use client';

import React, { useCallback, useEffect, useRef, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import Link from 'next/link';
import { Bot, Clock, Download, Loader2, Play, XCircle } from 'lucide-react';
import { GovernedAgents } from '@/components/agents/governed-agents';

interface AgentInfo {
  name: string;
  role: string;
}

interface AgentTrace { model?: string; total_tokens?: number; finish?: string }
interface AgentOutputs {
  result?: string;
  trace?: AgentTrace;
  // Present when the task generated a real file (e.g. ReportAgent's .docx) —
  // storage_path is intentionally not part of this type: it's an internal
  // detail the download route resolves server-side, never read by the client.
  file_name?: string;
  file_type?: string;
  // Governed agents: what happened to each action the agent proposed.
  action_outcomes?: ActionOutcome[];
  [k: string]: unknown;
}
interface ActionOutcome {
  tool: string;
  status: 'executed' | 'waiting_for_approval' | 'denied' | 'failed' | string;
  approval_id?: string;
  reason?: string;
}
const outcomeCopy: Record<string, string> = {
  executed: 'ran',
  waiting_for_approval: 'waiting for approval',
  denied: 'not allowed',
  failed: 'failed',
};
interface AgentTask {
  id: string;
  agent_name: string;
  goal: string;
  status: string; // pending | running | succeeded | failed | cancelled
  outputs?: AgentOutputs;
  error_msg?: string;
  duration_ms: number;
  cost?: number;
  created_at: string;
}

// Canonical lowercase statuses emitted by the API (agent/domain TaskStatus
// marshals lowercase): pending | running | succeeded | failed | cancelled.
// Status is conveyed by the label text (and the spinner for pending/running)
// only now — no per-status color-coding.
const STATUS_PILL = 'border-hairline bg-surface-subtle text-secondary';

const TERMINAL_STATUSES = ['succeeded', 'failed', 'cancelled'];

export default function AgentsPage() {
  const [agents, setAgents] = useState<AgentInfo[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [selected, setSelected] = useState<string | null>(null);
  const [goal, setGoal] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [task, setTask] = useState<AgentTask | null>(null);
  const pollRef = useRef<ReturnType<typeof setInterval> | null>(null);

  // Task history — without this, a page refresh lost every submitted task
  // back to an empty in-memory list even though they were persisted server-side.
  const [history, setHistory] = useState<AgentTask[]>([]);
  const [historyLoading, setHistoryLoading] = useState(true);

  const loadHistory = useCallback(() => {
    fetch('/api/agents/tasks')
      .then(r => r.json())
      .then(d => setHistory(Array.isArray(d.data) ? d.data : []))
      .catch(() => {})
      .finally(() => setHistoryLoading(false));
  }, []);

  useEffect(() => {
    fetch('/api/agents')
      .then(r => r.json())
      .then(d => {
        if (d.success === false) { setError('Failed to load the agent catalog.'); return; }
        setAgents(Array.isArray(d.data) ? d.data : []);
      })
      .catch(() => setError('Failed to reach the agent service.'))
      .finally(() => setLoading(false));
    loadHistory();
  }, [loadHistory]);

  const stopPolling = useCallback(() => {
    if (pollRef.current) {
      clearInterval(pollRef.current);
      pollRef.current = null;
    }
  }, []);

  useEffect(() => stopPolling, [stopPolling]);

  const pollTask = useCallback((id: string) => {
    stopPolling();
    pollRef.current = setInterval(() => {
      fetch(`/api/agents/tasks/${id}`)
        .then(r => r.json())
        .then(d => {
          if (!d.data) return;
          setTask(d.data);
          setHistory(prev => prev.map(t => (t.id === d.data.id ? d.data : t)));
          if (TERMINAL_STATUSES.includes(d.data.status)) stopPolling();
        })
        .catch(() => {});
    }, 2000);
  }, [stopPolling]);

  const submit = () => {
    if (!selected || goal.trim().length === 0) return;
    setSubmitting(true);
    setTask(null);
    fetch('/api/agents/tasks', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ agent_name: selected, goal, inputs: {} }),
    })
      .then(r => r.json())
      .then(d => {
        if (d.success === false || !d.data) {
          setError(d.error?.message || 'Task submission failed.');
          return;
        }
        setTask(d.data);
        setHistory(prev => [d.data, ...prev]);
        pollTask(d.data.id);
      })
      .catch(() => setError('Failed to submit the task.'))
      .finally(() => setSubmitting(false));
  };

  // Selecting a past task loads it into the detail panel above; if it's still
  // running (a refresh landing mid-task), polling resumes rather than leaving
  // a stale "running" badge that never updates.
  const selectHistoryTask = (t: AgentTask) => {
    setTask(t);
    if (TERMINAL_STATUSES.includes(t.status)) {
      stopPolling();
    } else {
      pollTask(t.id);
    }
  };

  const timeAgo = (iso: string) => {
    const seconds = Math.floor((Date.now() - new Date(iso).getTime()) / 1000);
    if (seconds < 60) return 'just now';
    const minutes = Math.floor(seconds / 60);
    if (minutes < 60) return `${minutes}m ago`;
    const hours = Math.floor(minutes / 60);
    if (hours < 24) return `${hours}h ago`;
    return `${Math.floor(hours / 24)}d ago`;
  };

  return (
    <DashboardLayout title="Agents">
      <div className="space-y-8 max-w-6xl mx-auto font-sans text-primary">

        <GovernedAgents
          onLaunched={(t) => {
            const launched = t as AgentTask;
            setTask(launched);
            setHistory(prev => [launched, ...prev]);
            pollTask(launched.id);
          }}
        />

        <div className="flex flex-col gap-2 pt-4 border-t border-hairline">
          <h2 className="text-lg font-bold text-primary tracking-tight">Quick tasks</h2>
          <p className="text-sm text-secondary max-w-xl">
            Built-in runtimes for one-off, read-only jobs. Give one a goal and watch it run.
          </p>
        </div>

        {error && (
          <div className="p-4 border border-hairline bg-surface-subtle rounded-xl text-sm text-secondary">{error}</div>
        )}

        {/* Agent catalog */}
        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          {loading && [0, 1, 2].map(i => <div key={i} className="h-28 rounded-2xl bg-surface-subtle animate-pulse" />)}
          {!loading && agents.length === 0 && (
            <p className="col-span-3 py-8 text-center text-sm text-secondary">No agents are registered for this organization.</p>
          )}
          {agents.map(a => (
            <button
              key={a.name}
              onClick={() => setSelected(a.name)}
              className={`text-left p-5 rounded-2xl border transition backdrop-blur-sm ${
                selected === a.name
                  ? 'bg-action-primary/10 border-action-primary/50'
                  : 'bg-surface border-hairline hover:border-hairline-strong'
              }`}
            >
              <div className="flex items-center gap-2 mb-2">
                <Bot size={16} className="text-intelligence-accent" />
                <span className="text-sm font-bold text-primary">{a.name}</span>
              </div>
              <p className="text-xs text-secondary">{a.role}</p>
            </button>
          ))}
        </div>

        {/* Run-task form */}
        <div className="p-6 bg-surface border border-hairline rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-primary text-sm flex items-center gap-2">
            <Play size={16} className="text-action-primary" />
            Run a task {selected ? <span className="text-action-primary font-mono text-xs">→ {selected}</span> : <span className="text-secondary text-xs">(select an agent above)</span>}
          </h3>
          <div className="flex items-center gap-2">
            <input
              value={goal}
              onChange={e => setGoal(e.target.value)}
              placeholder="Describe the goal, e.g. 'Summarize this week's new documents'"
              className="flex-1 px-3 py-2.5 rounded-lg bg-surface border border-hairline text-xs text-primary placeholder:text-secondary focus:border-action-primary/50 focus:outline-none"
            />
            <button
              onClick={submit}
              disabled={!selected || goal.trim().length === 0 || submitting}
              className="px-4 py-2.5 rounded-lg bg-action-primary hover:bg-action-primary-hover disabled:opacity-40 text-xs font-bold text-white transition flex items-center gap-2"
            >
              {submitting && <Loader2 size={12} className="animate-spin" />}
              Submit task
            </button>
          </div>
        </div>

        {/* Task status */}
        {task && (
          <div className="p-6 bg-surface border border-hairline rounded-2xl space-y-3 backdrop-blur-md">
            <div className="flex items-center justify-between">
              <h3 className="font-bold text-primary text-sm">
                Task <span className="font-mono text-xs text-secondary">{task.id.slice(0, 8)}</span>
              </h3>
              <span className={`text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${STATUS_PILL}`}>
                {['pending', 'running'].includes(task.status) && <Loader2 size={9} className="animate-spin inline mr-1" />}
                {task.status}
              </span>
            </div>
            <p className="text-xs text-secondary">{task.goal}</p>

            {/* Execution trace: model routed to, tokens, cost, duration */}
            {(task.status === 'succeeded' || task.status === 'failed') && (
              <div className="flex flex-wrap gap-1.5">
                {task.outputs?.trace?.model && <Meta label="model" value={task.outputs.trace.model} />}
                {task.outputs?.trace?.total_tokens != null && <Meta label="tokens" value={String(task.outputs.trace.total_tokens)} />}
                {task.cost != null && task.cost > 0 && <Meta label="cost" value={`$${task.cost.toFixed(4)}`} />}
                {task.duration_ms > 0 && <Meta label="took" value={`${task.duration_ms}ms`} />}
              </div>
            )}

            {task.error_msg && (
              <p className="text-xs text-secondary flex items-start gap-1.5"><XCircle size={12} className="mt-0.5 flex-shrink-0" /> <span className="break-all">{task.error_msg}</span></p>
            )}
            {task.status === 'succeeded' && task.outputs?.file_name && (
              <a
                href={`/api/agents/tasks/${task.id}/download`}
                className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-action-primary hover:bg-action-primary-hover text-xs font-bold text-white transition w-fit"
              >
                <Download size={12} /> Download {task.outputs.file_name}
              </a>
            )}
            {task.status === 'succeeded' && task.outputs?.result && (
              <div className="text-xs text-primary whitespace-pre-wrap p-3 bg-surface-subtle rounded-xl border border-hairline max-h-72 overflow-y-auto leading-relaxed">
                {task.outputs.result}
              </div>
            )}
            {task.outputs?.action_outcomes && task.outputs.action_outcomes.length > 0 && (
              <div className="space-y-1.5">
                <p className="text-[11px] font-bold uppercase tracking-wider text-secondary">Proposed actions</p>
                {task.outputs.action_outcomes.map((o, i) => (
                  <div key={i} className="text-xs flex items-center gap-2 flex-wrap">
                    <span className="font-semibold text-primary">{o.tool}</span>
                    <span className="text-secondary">— {outcomeCopy[o.status] || o.status}{o.reason ? `: ${o.reason}` : ''}</span>
                    {o.status === 'waiting_for_approval' && (
                      <Link href="/approvals" className="text-brand-emerald dark:text-brand-mint font-semibold">Review in Approvals →</Link>
                    )}
                  </div>
                ))}
              </div>
            )}
            {task.status === 'succeeded' && !task.outputs?.result && task.outputs != null && (
              <pre className="text-[11px] text-secondary whitespace-pre-wrap font-mono p-3 bg-surface-subtle rounded-xl border border-hairline max-h-64 overflow-y-auto">
                {JSON.stringify(task.outputs, null, 2)}
              </pre>
            )}
          </div>
        )}

        {/* Task history — survives a refresh, unlike the single in-memory task above */}
        <div className="space-y-2">
          <h3 className="font-bold text-primary text-sm flex items-center gap-2">
            <Clock size={16} className="text-action-primary" /> Recent tasks
          </h3>
          {historyLoading ? (
            <div className="h-16 rounded-2xl bg-surface-subtle animate-pulse" />
          ) : history.length === 0 ? (
            <p className="text-xs text-secondary py-4">No tasks submitted yet.</p>
          ) : (
            <div className="divide-y divide-hairline border border-hairline rounded-2xl overflow-hidden bg-surface">
              {history.map(t => (
                <button
                  key={t.id}
                  onClick={() => selectHistoryTask(t)}
                  className={`w-full text-left px-4 py-3 flex items-center gap-3 transition hover:bg-surface-subtle ${
                    task?.id === t.id ? 'bg-action-primary/5' : ''
                  }`}
                >
                  <span className={`shrink-0 text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${STATUS_PILL}`}>
                    {['pending', 'running'].includes(t.status) && <Loader2 size={9} className="animate-spin inline mr-1" />}
                    {t.status}
                  </span>
                  <span className="text-xs font-mono text-action-primary shrink-0">{t.agent_name}</span>
                  <span className="text-xs text-secondary truncate flex-1">{t.goal}</span>
                  <span className="text-[10px] text-secondary shrink-0">{timeAgo(t.created_at)}</span>
                </button>
              ))}
            </div>
          )}
        </div>

      </div>
    </DashboardLayout>
  );
}

function Meta({ label, value }: { label: string; value: string }) {
  return (
    <span className="inline-flex items-center gap-1 text-[10px] px-2 py-0.5 rounded-full bg-surface-subtle border border-hairline">
      <span className="text-secondary">{label}</span>
      <span className="font-semibold text-secondary">{value}</span>
    </span>
  );
}
