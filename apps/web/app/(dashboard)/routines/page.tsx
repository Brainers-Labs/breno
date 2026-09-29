'use client';

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { CalendarClock, ChevronDown, ChevronRight, Loader2, Pause, Pencil, Play, Plus, Trash2, X } from 'lucide-react';

// Routines (ADR-018): a governed agent on a schedule. Each run launches the
// agent as the routine's owner under the agent's approval policy, so
// anything it proposes still waits in Approvals.

type Kind = 'weekly' | 'cron';

interface Run {
  id: string;
  trigger: 'schedule' | 'manual';
  scheduled_for: string;
  status: 'queued' | 'running' | 'succeeded' | 'failed' | 'skipped';
  summary: string;
  action_outcomes: { tool: string; status: string; reason?: string }[];
  error?: string;
  finished_at?: string;
  created_at: string;
}

interface Routine {
  id: string;
  owner_id: string;
  name: string;
  agent_definition_id: string;
  agent_name: string;
  instructions: string;
  schedule_kind: Kind;
  days: number[];
  times: string[];
  cron: string;
  timezone: string;
  destination: 'notify' | 'history';
  status: 'active' | 'paused';
  pause_reason?: string;
  next_run_at?: string;
  last_run?: Run;
  can_change: boolean;
}

interface Agent {
  id: string;
  name: string;
  status: string;
}

interface Envelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
}

const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

function describeSchedule(r: Pick<Routine, 'schedule_kind' | 'days' | 'times' | 'cron' | 'timezone'>): string {
  if (r.schedule_kind === 'cron') return `cron ${r.cron} · ${r.timezone}`;
  const days = r.days.length === 7 ? 'Every day' : r.days.length === 5 && [1, 2, 3, 4, 5].every((d) => r.days.includes(d)) ? 'Weekdays' : [...r.days].sort().map((d) => DAYS[d]).join(', ');
  return `${days} at ${r.times.join(', ')} · ${r.timezone}`;
}

function when(iso?: string, tz?: string): string {
  if (!iso) return '—';
  return new Date(iso).toLocaleString(undefined, { weekday: 'short', day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit', timeZone: tz });
}

const runStyles: Record<Run['status'], string> = {
  queued: 'text-slate-500',
  running: 'text-amber-700 dark:text-amber-400',
  succeeded: 'text-emerald-700 dark:text-brand-mint',
  failed: 'text-rose-600 dark:text-rose-400',
  skipped: 'text-slate-500',
};

function RunList({ routine }: { routine: Routine }) {
  const [runs, setRuns] = useState<Run[] | null>(null);
  useEffect(() => {
    fetch(`/api/routines/${routine.id}/runs`)
      .then((r) => r.json())
      .then((j: Envelope<Run[]>) => setRuns(j.data || []))
      .catch(() => setRuns([]));
  }, [routine.id, routine.last_run?.id, routine.last_run?.status]);
  if (!runs) return <Loader2 size={14} className="animate-spin text-brand-emerald" />;
  if (runs.length === 0) return <p className="text-xs text-slate-500">No runs yet.</p>;
  return (
    <ul className="space-y-2">
      {runs.map((run) => {
        const waiting = run.action_outcomes?.filter((o) => o.status === 'waiting_for_approval').length || 0;
        return (
          <li key={run.id} className="text-xs border-l-2 border-slate-200 dark:border-slate-800 pl-3">
            <p>
              <span className={`font-semibold capitalize ${runStyles[run.status]}`}>{run.status}</span>
              <span className="text-slate-500">
                {' '}
                · {run.trigger === 'manual' ? 'run now' : 'scheduled'} {when(run.scheduled_for, routine.timezone)}
              </span>
            </p>
            {run.summary && <p className="mt-1 whitespace-pre-wrap text-slate-700 dark:text-slate-300 line-clamp-4">{run.summary}</p>}
            {run.error && <p className="mt-1 text-rose-600 dark:text-rose-400">{run.error}</p>}
            {run.action_outcomes?.length > 0 && (
              <p className="mt-1 text-slate-500">
                {run.action_outcomes.map((o) => `${o.tool}: ${o.status.replace(/_/g, ' ')}`).join(' · ')}
                {waiting > 0 && (
                  <>
                    {' '}
                    ·{' '}
                    <Link href="/approvals" className="font-semibold text-brand-emerald dark:text-brand-mint">
                      Review in Approvals
                    </Link>
                  </>
                )}
              </p>
            )}
          </li>
        );
      })}
    </ul>
  );
}

interface FormState {
  name: string;
  agent_definition_id: string;
  instructions: string;
  schedule_kind: Kind;
  days: number[];
  times: string[];
  cron: string;
  timezone: string;
  destination: 'notify' | 'history';
}

function browserTZ(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
  } catch {
    return 'UTC';
  }
}

function timezones(current: string): string[] {
  let all: string[] = [];
  try {
    all = (Intl as unknown as { supportedValuesOf?: (k: string) => string[] }).supportedValuesOf?.('timeZone') || [];
  } catch {
    all = [];
  }
  return Array.from(new Set(['UTC', current, ...all]));
}

function RoutineForm({
  agents,
  initial,
  onSaved,
  onCancel,
}: {
  agents: Agent[];
  initial?: Routine;
  onSaved: (msg: string, ok: boolean) => void;
  onCancel: () => void;
}) {
  const [f, setF] = useState<FormState>(() =>
    initial
      ? {
          name: initial.name,
          agent_definition_id: initial.agent_definition_id,
          instructions: initial.instructions,
          schedule_kind: initial.schedule_kind,
          days: initial.days,
          times: initial.times.length ? initial.times : ['09:00'],
          cron: initial.cron,
          timezone: initial.timezone,
          destination: initial.destination,
        }
      : {
          name: '',
          agent_definition_id: agents[0]?.id || '',
          instructions: '',
          schedule_kind: 'weekly',
          days: [1],
          times: ['09:00'],
          cron: '0 9 * * 1-5',
          timezone: browserTZ(),
          destination: 'notify',
        }
  );
  const [busy, setBusy] = useState(false);
  const zones = useMemo(() => timezones(f.timezone), [f.timezone]);
  const set = <K extends keyof FormState>(k: K, v: FormState[K]) => setF((x) => ({ ...x, [k]: v }));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const body = { ...f, paused: initial?.status === 'paused', times: f.schedule_kind === 'weekly' ? f.times : [], days: f.schedule_kind === 'weekly' ? f.days : [] };
      const res = await fetch(initial ? `/api/routines/${initial.id}` : '/api/routines', {
        method: initial ? 'PUT' : 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      const json: Envelope<Routine> = await res.json();
      if (!res.ok || !json.data) {
        onSaved(json.error?.message || 'Could not save the routine.', false);
        return;
      }
      onSaved(`${initial ? 'Saved' : 'Created'} ${json.data.name}. Next run ${when(json.data.next_run_at, json.data.timezone)}.`, true);
    } finally {
      setBusy(false);
    }
  };

  const input = 'px-3 py-2 text-sm rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950';

  return (
    <form onSubmit={submit} className="p-5 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-bold text-slate-900 dark:text-slate-100">{initial ? `Edit ${initial.name}` : 'New routine'}</h2>
        <button type="button" onClick={onCancel} aria-label="Close" className="p-1 text-slate-500">
          <X size={16} />
        </button>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1 text-xs text-slate-500">
          <label htmlFor="routine-name" className="block">Name</label>
          <input id="routine-name" value={f.name} onChange={(e) => set('name', e.target.value)} required maxLength={80} placeholder="Monday decisions digest" className={`${input} w-full`} />
        </div>
        <div className="space-y-1 text-xs text-slate-500">
          <label htmlFor="routine-agent" className="block">Agent</label>
          <select id="routine-agent" value={f.agent_definition_id} onChange={(e) => set('agent_definition_id', e.target.value)} required className={`${input} w-full`}>
            {agents.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name}
              </option>
            ))}
          </select>
        </div>
      </div>
      <div className="block space-y-1 text-xs text-slate-500">
          <label htmlFor="routine-instructions" className="block">Instructions for each run</label>
        <textarea
          id="routine-instructions"
          value={f.instructions}
          onChange={(e) => set('instructions', e.target.value)}
          required
          maxLength={3500}
          rows={3}
          placeholder="Summarize last week's decisions and what changed, and propose a Slack post to #leadership."
          className={`${input} w-full`}
        />
      </div>

      <fieldset className="space-y-3">
        <legend className="text-xs text-slate-500 mb-1">Schedule</legend>
        <div className="flex p-1 bg-slate-100 dark:bg-slate-900 rounded-xl border border-slate-200 dark:border-slate-800 w-fit" role="tablist">
          {(['weekly', 'cron'] as Kind[]).map((k) => (
            <button
              key={k}
              type="button"
              role="tab"
              aria-selected={f.schedule_kind === k}
              onClick={() => set('schedule_kind', k)}
              className={`px-3 py-1 rounded-lg text-xs font-semibold ${f.schedule_kind === k ? 'bg-white dark:bg-slate-800 text-slate-900 dark:text-slate-100 shadow-sm' : 'text-slate-500'}`}
            >
              {k === 'weekly' ? 'Days and times' : 'Cron'}
            </button>
          ))}
        </div>
        {f.schedule_kind === 'weekly' ? (
          <div className="space-y-2">
            <div className="flex gap-1 flex-wrap">
              {DAYS.map((d, i) => {
                const on = f.days.includes(i);
                return (
                  <button
                    key={d}
                    type="button"
                    aria-pressed={on}
                    onClick={() => set('days', on ? f.days.filter((x) => x !== i) : [...f.days, i])}
                    className={`w-11 py-1.5 rounded-lg text-xs font-semibold border ${on ? 'bg-brand-forest text-white border-brand-forest dark:bg-brand-emerald dark:border-brand-emerald' : 'border-slate-200 dark:border-slate-700 text-slate-500'}`}
                  >
                    {d}
                  </button>
                );
              })}
            </div>
            <div className="flex gap-2 flex-wrap items-center">
              {f.times.map((t, i) => (
                <span key={i} className="flex items-center gap-1">
                  <input
                    type="time"
                    value={t}
                    aria-label={`Time ${i + 1}`}
                    onChange={(e) => set('times', f.times.map((x, j) => (j === i ? e.target.value : x)))}
                    className={input}
                    required
                  />
                  {f.times.length > 1 && (
                    <button type="button" aria-label="Remove time" onClick={() => set('times', f.times.filter((_, j) => j !== i))} className="text-slate-400">
                      <X size={14} />
                    </button>
                  )}
                </span>
              ))}
              <button type="button" onClick={() => set('times', [...f.times, '17:00'])} className="text-xs font-semibold text-brand-emerald dark:text-brand-mint">
                + Add time
              </button>
            </div>
          </div>
        ) : (
          <input
            value={f.cron}
            onChange={(e) => set('cron', e.target.value)}
            aria-label="Cron expression"
            placeholder="minute hour day-of-month month day-of-week"
            className={`${input} font-mono w-full sm:w-80`}
          />
        )}
        <div className="flex items-center gap-2 text-xs text-slate-500">
          <label htmlFor="routine-tz" className="block">Timezone</label>
          <select id="routine-tz" value={f.timezone} onChange={(e) => set('timezone', e.target.value)} className={input}>
            {zones.map((z) => (
              <option key={z} value={z}>
                {z}
              </option>
            ))}
          </select>
        </div>
        <p className="text-[11px] text-slate-500">Runs must be at least 15 minutes apart.</p>
      </fieldset>

      <fieldset className="space-y-1">
        <legend className="text-xs text-slate-500 mb-1">Results</legend>
        {(
          [
            ['notify', 'Send me each result in notifications'],
            ['history', 'Keep results in the run history only (failures and approvals still notify)'],
          ] as const
        ).map(([v, label]) => (
          <label key={v} className="flex items-center gap-2 text-sm">
            <input type="radio" name="destination" checked={f.destination === v} onChange={() => set('destination', v)} />
            {label}
          </label>
        ))}
      </fieldset>

      <div className="flex justify-end gap-2">
        <button type="button" onClick={onCancel} className="px-4 py-2 rounded-xl text-xs font-semibold border border-slate-200 dark:border-slate-700">
          Cancel
        </button>
        <button type="submit" disabled={busy} className="px-4 py-2 bg-brand-emerald hover:bg-brand-emerald-hover text-white rounded-xl text-xs font-semibold disabled:opacity-50">
          {busy ? 'Saving…' : initial ? 'Save' : 'Create routine'}
        </button>
      </div>
    </form>
  );
}

function RoutineCard({ r, onChanged, onEdit }: { r: Routine; onChanged: (msg: string, ok: boolean) => void; onEdit: () => void }) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [confirmDelete, setConfirmDelete] = useState(false);

  const act = async (kind: 'run' | 'pause' | 'resume' | 'delete') => {
    setBusy(kind);
    try {
      const res = await fetch(kind === 'delete' ? `/api/routines/${r.id}` : `/api/routines/${r.id}/${kind}`, { method: kind === 'delete' ? 'DELETE' : 'POST' });
      const json: Envelope<unknown> = await res.json();
      const done = { run: `Started ${r.name}. Its result will appear in the history.`, pause: `Paused ${r.name}.`, resume: `Resumed ${r.name}.`, delete: `Deleted ${r.name}.` };
      onChanged(res.ok ? done[kind] : json.error?.message || 'That did not work.', res.ok);
      if (kind === 'run' && res.ok) setOpen(true);
    } finally {
      setBusy(null);
      setConfirmDelete(false);
    }
  };

  const last = r.last_run;
  return (
    <article className="p-5 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-3">
      <header className="flex items-start justify-between gap-3 flex-wrap">
        <div className="space-y-1 min-w-0">
          <h3 className="text-sm font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
            {r.name}
            {r.status === 'paused' && <span className="px-2 py-0.5 rounded-full border border-slate-300 dark:border-slate-700 text-[10px] font-bold uppercase text-slate-500">Paused</span>}
          </h3>
          <p className="text-xs text-slate-500">
            {r.agent_name} · {describeSchedule(r)}
          </p>
          {r.status === 'active' ? (
            <p className="text-xs text-slate-500">Next run {when(r.next_run_at, r.timezone)}</p>
          ) : (
            r.pause_reason && <p className="text-xs text-amber-700 dark:text-amber-400">{r.pause_reason}</p>
          )}
          {last && (
            <p className="text-xs">
              Last run: <span className={`font-semibold capitalize ${runStyles[last.status]}`}>{last.status}</span>
              <span className="text-slate-500"> {when(last.created_at, r.timezone)}</span>
            </p>
          )}
        </div>
        {r.can_change && (
          <div className="flex items-center gap-1.5 flex-wrap">
            <button onClick={() => act('run')} disabled={busy !== null} className="px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-semibold flex items-center gap-1 disabled:opacity-50">
              {busy === 'run' ? <Loader2 size={12} className="animate-spin" /> : <Play size={12} />} Run now
            </button>
            <button
              onClick={() => act(r.status === 'active' ? 'pause' : 'resume')}
              disabled={busy !== null}
              className="px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-semibold flex items-center gap-1 disabled:opacity-50"
            >
              {r.status === 'active' ? <Pause size={12} /> : <Play size={12} />} {r.status === 'active' ? 'Pause' : 'Resume'}
            </button>
            <button onClick={onEdit} aria-label={`Edit ${r.name}`} className="p-1.5 rounded-lg text-slate-500">
              <Pencil size={14} />
            </button>
            {confirmDelete ? (
              <>
                <button onClick={() => act('delete')} disabled={busy !== null} className="px-3 py-1.5 rounded-lg bg-rose-600 text-white text-xs font-semibold">
                  Delete routine
                </button>
                <button onClick={() => setConfirmDelete(false)} className="px-2 text-xs text-slate-500">
                  Cancel
                </button>
              </>
            ) : (
              <button onClick={() => setConfirmDelete(true)} aria-label={`Delete ${r.name}`} className="p-1.5 rounded-lg text-rose-600 dark:text-rose-400">
                <Trash2 size={14} />
              </button>
            )}
          </div>
        )}
      </header>
      <button onClick={() => setOpen(!open)} className="text-xs font-semibold text-slate-600 dark:text-slate-300 flex items-center gap-1" aria-expanded={open}>
        {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />} Instructions and history
      </button>
      {open && (
        <div className="space-y-3 pl-5">
          <p className="text-xs whitespace-pre-wrap text-slate-600 dark:text-slate-300">{r.instructions}</p>
          <RunList routine={r} />
        </div>
      )}
    </article>
  );
}

export default function RoutinesPage() {
  const [routines, setRoutines] = useState<Routine[]>([]);
  const [agents, setAgents] = useState<Agent[]>([]);
  const [loading, setLoading] = useState(true);
  const [editing, setEditing] = useState<Routine | 'new' | null>(null);
  const [message, setMessage] = useState<{ text: string; ok: boolean } | null>(null);

  const load = useCallback(async () => {
    try {
      const [r, a] = await Promise.all([fetch('/api/routines'), fetch('/api/agents/definitions')]);
      const rj: Envelope<Routine[]> = await r.json();
      const aj: Envelope<Agent[]> = await a.json();
      setRoutines(rj.data || []);
      setAgents((aj.data || []).filter((x) => x.status === 'active'));
    } catch {
      setMessage({ text: 'Could not load routines.', ok: false });
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
    // Keep next-run times and run states fresh while the page is open.
    const t = setInterval(load, 30000);
    return () => clearInterval(t);
  }, [load]);

  const changed = useCallback(
    (text: string, ok: boolean) => {
      setMessage({ text, ok });
      if (ok) setEditing(null);
      load();
    },
    [load]
  );

  return (
    <DashboardLayout title="Routines">
      <div className="space-y-6 max-w-4xl mx-auto font-sans text-slate-700 dark:text-slate-300 pb-16">
        <div className="flex items-center justify-between gap-4 flex-wrap pb-4 border-b border-slate-200 dark:border-slate-800">
          <div>
            <h1 className="text-2xl font-bold tracking-tight text-slate-900 dark:text-slate-100 flex items-center gap-2.5">
              <CalendarClock className="text-brand-emerald dark:text-brand-mint" size={26} />
              Routines
            </h1>
            <p className="text-sm text-slate-500 dark:text-slate-400 mt-1">
              Run an agent on a schedule. Each run follows the agent&apos;s approval policy; anything it proposes waits in Approvals.
            </p>
          </div>
          {editing === null && agents.length > 0 && (
            <button onClick={() => setEditing('new')} className="px-4 py-2 bg-brand-emerald hover:bg-brand-emerald-hover text-white rounded-xl text-xs font-semibold flex items-center gap-1.5">
              <Plus size={14} /> New routine
            </button>
          )}
        </div>

        {message && (
          <div
            role="status"
            className={`p-3 rounded-2xl text-sm border ${
              message.ok ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300' : 'border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-300'
            }`}
          >
            {message.text}
          </div>
        )}

        {editing !== null && (
          <RoutineForm key={editing === 'new' ? 'new' : editing.id} agents={agents} initial={editing === 'new' ? undefined : editing} onSaved={changed} onCancel={() => setEditing(null)} />
        )}

        {loading ? (
          <div className="py-16 flex justify-center">
            <Loader2 className="animate-spin text-brand-emerald" />
          </div>
        ) : routines.length === 0 && editing === null ? (
          <div className="py-16 text-center space-y-1">
            <p className="text-sm font-semibold text-slate-900 dark:text-slate-100">No routines yet</p>
            <p className="text-xs text-slate-500">
              {agents.length > 0 ? (
                'A routine runs one of your agents on a schedule, like a Monday digest of last week’s decisions.'
              ) : (
                <>
                  Routines run your workspace&apos;s agents.{' '}
                  <Link href="/agents" className="font-semibold text-brand-emerald dark:text-brand-mint">
                    Create an agent
                  </Link>{' '}
                  first.
                </>
              )}
            </p>
          </div>
        ) : (
          <div className="space-y-4">
            {routines.map((r) => (
              <RoutineCard key={r.id} r={r} onChanged={changed} onEdit={() => setEditing(r)} />
            ))}
          </div>
        )}
      </div>
    </DashboardLayout>
  );
}
