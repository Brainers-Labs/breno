'use client';

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { CalendarDays, ChevronLeft, ChevronRight, Clock, List, Pause, Play, Plus, Search, Trash2, Zap } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, EmptyCard, HelpButton, Modal, Notice, PageContainer, PageHeader, Pill, PillTabs, Select, SkeletonRows, inputClass,
} from '@/components/page/primitives';
import { HowItWorksModal, MockLine, MockPill, MockWindow, useHowItWorks } from '@/components/page/how-it-works';
import { Markdown } from '@/components/page/markdown';
import { CreateRoutineModal } from '@/components/routines/create-routine';
import { cn } from '@/lib/utils';

interface Run {
  id: string;
  routine_id: string;
  trigger: string;
  scheduled_for: string;
  status: string;
  summary: string;
  error?: string;
  finished_at?: string;
  created_at: string;
  routine_name?: string;
  agent_name?: string;
}
interface Routine {
  id: string;
  name: string;
  agent_name: string;
  instructions: string;
  days: number[];
  times: string[];
  timezone: string;
  status: 'active' | 'paused';
  pause_reason?: string;
  next_run_at?: string;
  last_run?: Run;
  run_once: boolean;
  can_change: boolean;
}
interface Occurrence {
  routine_id: string;
  routine_name: string;
  at: string;
  kind: 'run' | 'scheduled';
  status: string;
}

const DAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

function scheduleText(r: Routine) {
  const d = [...r.days].sort();
  const when = d.length === 7 ? 'Daily' : d.join() === '1,2,3,4,5' ? 'Weekdays' : d.map((x) => DAYS[x]).join(', ');
  return `${r.run_once ? 'Once · ' : ''}${when} at ${r.times.join(', ')}`;
}

const STATUS_LABEL: Record<string, string> = { succeeded: '✓ Succeeded', failed: '! Failed', skipped: '– Skipped', running: '… Running', queued: '… Queued' };

const STEPS = [
  {
    title: 'Pick a time',
    body: 'Daily, on weekdays, or once a week — at the time that suits you, in your own time zone. Or just one time, like a reminder.',
    art: (
      <MockWindow label="Daily schedule" className="w-[300px]">
        <div className="flex items-center gap-2 text-[11px] text-primary"><Clock size={12} /> Every weekday at 09:00</div>
        <div className="mt-2 flex gap-1">{DAYS.map((d, i) => <span key={d} className={cn('rounded-full px-1.5 py-0.5 text-[9px]', i > 0 && i < 6 ? 'bg-action-primary text-action-primary-text' : 'bg-surface-subtle text-secondary')}>{d}</span>)}</div>
      </MockWindow>
    ),
  },
  {
    title: 'Tell the agent what to do',
    body: 'Write the job like a message to a colleague. Mention apps with @ and skills with /, so the agent knows exactly what to use.',
    art: (
      <MockWindow label="Routine prompt" className="w-[320px]">
        <p className="text-[11px] text-primary">Summarize <b>@Slack</b> #sales and follow <b>/Weekly Status Report</b>.</p>
        <div className="mt-2"><MockPill dark>Create routine</MockPill></div>
      </MockWindow>
    ),
  },
  {
    title: 'It runs without you',
    body: 'When the time comes, the agent runs the prompt on its own, even if nobody is signed in. The result is sent to you as a notification and kept in History; anything sensitive still waits for approval.',
    art: (
      <MockWindow label="History" className="w-[320px]">
        {['Morning standup', 'Inbox triage'].map((t) => (
          <div key={t} className="flex items-center justify-between border-b border-hairline py-1.5 text-[10px] last:border-0"><span className="text-primary">{t}</span><span className="text-secondary">✓ Succeeded</span></div>
        ))}
        <div className="mt-1.5"><MockLine w="w-1/2" /></div>
      </MockWindow>
    ),
  },
];

function CalendarView() {
  const [month, setMonth] = useState(() => { const d = new Date(); return new Date(d.getFullYear(), d.getMonth(), 1); });
  const [items, setItems] = useState<Occurrence[] | null>(null);

  useEffect(() => {
    const from = new Date(month.getFullYear(), month.getMonth(), 1);
    const to = new Date(month.getFullYear(), month.getMonth() + 1, 1);
    setItems(null);
    fetch(`/api/routines/calendar?from=${encodeURIComponent(from.toISOString())}&to=${encodeURIComponent(to.toISOString())}`)
      .then((r) => r.json()).then((d) => setItems(d.data ?? [])).catch(() => setItems([]));
  }, [month]);

  const cells = useMemo(() => {
    const first = month.getDay();
    const daysIn = new Date(month.getFullYear(), month.getMonth() + 1, 0).getDate();
    return Array.from({ length: Math.ceil((first + daysIn) / 7) * 7 }, (_, i) => {
      const day = i - first + 1;
      return day >= 1 && day <= daysIn ? day : null;
    });
  }, [month]);
  const byDay = useMemo(() => {
    const m: Record<number, Occurrence[]> = {};
    for (const o of items ?? []) {
      const d = new Date(o.at);
      if (d.getMonth() !== month.getMonth()) continue;
      (m[d.getDate()] ??= []).push(o);
    }
    return m;
  }, [items, month]);
  const today = new Date();

  return (
    <Card className="p-4">
      <div className="mb-3 flex items-center justify-between">
        <p className="text-sm font-semibold text-primary">{month.toLocaleDateString(undefined, { month: 'long', year: 'numeric' })}</p>
        <div className="flex gap-1">
          <Button size="sm" variant="ghost" aria-label="Previous month" icon={<ChevronLeft size={14} />} onClick={() => setMonth(new Date(month.getFullYear(), month.getMonth() - 1, 1))} />
          <Button size="sm" variant="secondary" onClick={() => { const d = new Date(); setMonth(new Date(d.getFullYear(), d.getMonth(), 1)); }}>Today</Button>
          <Button size="sm" variant="ghost" aria-label="Next month" icon={<ChevronRight size={14} />} onClick={() => setMonth(new Date(month.getFullYear(), month.getMonth() + 1, 1))} />
        </div>
      </div>
      <div className="grid grid-cols-7 border-l border-t border-hairline text-xs">
        {DAYS.map((d) => <div key={d} className="border-b border-r border-hairline bg-surface-subtle px-2 py-1.5 font-semibold text-secondary">{d}</div>)}
        {cells.map((day, i) => {
          const isToday = day && today.getFullYear() === month.getFullYear() && today.getMonth() === month.getMonth() && today.getDate() === day;
          const list = day ? byDay[day] ?? [] : [];
          return (
            <div key={i} className={cn('min-h-[92px] border-b border-r border-hairline p-1.5', !day && 'bg-surface-subtle')}>
              {day && <p className={cn('mb-1 inline-flex h-5 min-w-5 items-center justify-center rounded-full px-1 text-[11px]', isToday ? 'bg-action-primary font-semibold text-action-primary-text' : 'text-secondary')}>{day}</p>}
              <div className="space-y-0.5">
                {list.slice(0, 3).map((o, j) => (
                  <p key={j} title={`${o.routine_name} · ${new Date(o.at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}`}
                    className={cn('truncate rounded px-1 py-0.5 text-[10px]', o.kind === 'run' ? 'bg-surface-subtle text-primary' : 'border border-hairline text-secondary')}>
                    {new Date(o.at).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })} {o.routine_name}{o.kind === 'run' && o.status === 'failed' ? ' !' : ''}
                  </p>
                ))}
                {list.length > 3 && <p className="text-[10px] text-secondary">+{list.length - 3} more</p>}
              </div>
            </div>
          );
        })}
      </div>
      {items === null && <p className="mt-2 text-xs text-secondary">Loading…</p>}
      <p className="mt-3 text-xs text-secondary">Filled entries ran; outlined entries are upcoming.</p>
    </Card>
  );
}

export default function RoutinesPage() {
  const how = useHowItWorks('routines');
  const [view, setView] = useState<'list' | 'calendar' | 'history'>('list');
  const [routines, setRoutines] = useState<Routine[] | null>(null);
  const [history, setHistory] = useState<Run[] | null>(null);
  const [agents, setAgents] = useState<{ id: string; name: string; avatar?: string; status: string }[]>([]);
  const [q, setQ] = useState('');
  const [status, setStatus] = useState('all');
  const [creating, setCreating] = useState(false);
  const [openRun, setOpenRun] = useState<Run | null>(null);
  const [msg, setMsg] = useState<{ kind: 'error' | 'success'; text: string } | null>(null);

  const load = useCallback(() => {
    fetch('/api/routines').then((r) => r.json()).then((d) => setRoutines(d.data ?? [])).catch(() => setRoutines([]));
    fetch('/api/routines/history').then((r) => r.json()).then((d) => setHistory(d.data ?? [])).catch(() => setHistory([]));
    fetch('/api/agents/definitions').then((r) => r.json()).then((d) => setAgents(d.data ?? [])).catch(() => {});
  }, []);
  useEffect(load, [load]);

  const act = async (r: Routine, action: 'pause' | 'resume' | 'run' | 'delete') => {
    const res = await fetch(action === 'delete' ? `/api/routines/${r.id}` : `/api/routines/${r.id}/${action}`, { method: action === 'delete' ? 'DELETE' : 'POST' });
    const d = await res.json().catch(() => ({}));
    setMsg(res.ok ? { kind: 'success', text: action === 'run' ? `“${r.name}” is running now.` : action === 'delete' ? `Deleted “${r.name}”.` : `${action === 'pause' ? 'Paused' : 'Resumed'} “${r.name}”.` } : { kind: 'error', text: d.error?.message || 'That didn’t work' });
    load();
  };

  const shown = (routines ?? []).filter((r) => (status === 'all' || r.status === status) && (!q || r.name.toLowerCase().includes(q.toLowerCase())));
  const shownHistory = (history ?? []).filter((r) => !q || (r.routine_name ?? '').toLowerCase().includes(q.toLowerCase()));

  return (
    <DashboardLayout title="Routines" bare>
      <PageContainer width="wide">
        <PageHeader
          title="Routines"
          description="Scheduled jobs and reminders."
          actions={
            <>
              <PillTabs framed value={view} onChange={setView}
                items={[{ value: 'list', label: 'List', icon: <List size={14} /> }, { value: 'calendar', label: 'Calendar', icon: <CalendarDays size={14} /> }, { value: 'history', label: 'History', icon: <Clock size={14} /> }]} />
              <Button icon={<Plus size={15} />} onClick={() => setCreating(true)}>Create routine</Button>
              <HelpButton onClick={how.show} />
            </>
          }
        />
        {msg && <Notice kind={msg.kind} className="mb-4">{msg.text}</Notice>}

        {view !== 'calendar' && (
          <div className="mb-4 flex flex-wrap items-center gap-2">
            <div className="relative w-full max-w-[300px]">
              <Search size={14} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-secondary" />
              <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search routines" aria-label="Search routines" className={cn(inputClass, 'h-9 rounded-full pl-8')} />
            </div>
            {view === 'list' && (
              <Select className="w-36" ariaLabel="Status" value={status} onChange={setStatus}
                options={[{ value: 'all', label: 'Status' }, { value: 'active', label: 'Active' }, { value: 'paused', label: 'Paused' }]} />
            )}
            <span className="ml-auto text-sm text-secondary">
              {view === 'list' ? 'All routines' : 'History'} <span className="font-semibold text-primary">{view === 'list' ? shown.length : shownHistory.length}</span>
            </span>
          </div>
        )}

        {view === 'list' && (
          routines === null ? <SkeletonRows rows={3} /> : shown.length === 0 ? (
            <EmptyCard className="min-h-[260px]" icon={<CalendarDays size={17} />} title="No routines yet"
              description="Schedule an agent to run on its own: a daily summary, a weekly report, or a routine check-in. Create one here, or just ask your agent in chat."
              actions={<Button icon={<Plus size={15} />} onClick={() => setCreating(true)}>Create routine</Button>} />
          ) : (
            <div className="space-y-2.5">
              {shown.map((r) => (
                <Card key={r.id} className="flex flex-wrap items-center gap-3 p-4">
                  <span className="flex h-9 w-9 items-center justify-center rounded-full bg-surface-subtle text-primary"><Zap size={15} /></span>
                  <div className="min-w-0 flex-1">
                    <p className="text-sm font-semibold text-primary">{r.name}</p>
                    <p className="text-xs text-secondary">{scheduleText(r)} · {r.agent_name} · {r.status === 'active' && r.next_run_at ? `next ${new Date(r.next_run_at).toLocaleString()}` : r.pause_reason || 'Paused'}</p>
                  </div>
                  <Pill>{r.status === 'active' ? 'Active' : 'Paused'}</Pill>
                  {r.last_run && <button type="button" onClick={() => setOpenRun({ ...r.last_run!, routine_name: r.name })} className="text-xs text-secondary hover:underline">{STATUS_LABEL[r.last_run.status] ?? r.last_run.status}</button>}
                  {r.can_change && (
                    <div className="flex gap-1">
                      <Button size="sm" variant="secondary" onClick={() => act(r, 'run')}>Run now</Button>
                      <Button size="sm" variant="ghost" aria-label={r.status === 'active' ? 'Pause' : 'Resume'} icon={r.status === 'active' ? <Pause size={13} /> : <Play size={13} />} onClick={() => act(r, r.status === 'active' ? 'pause' : 'resume')} />
                      <Button size="sm" variant="ghost" aria-label="Delete" icon={<Trash2 size={13} />} onClick={() => act(r, 'delete')} />
                    </div>
                  )}
                </Card>
              ))}
            </div>
          )
        )}
        {view === 'list' && <p className="mt-4 text-xs text-secondary">Results appear here after a routine runs.</p>}

        {view === 'calendar' && <CalendarView />}

        {view === 'history' && (
          <>
            {history === null ? <SkeletonRows rows={3} /> : shownHistory.length === 0 ? (
              <EmptyCard className="min-h-[220px]" icon={<Clock size={17} />} title="No history yet" description="Every routine that has run shows up here with how its last run went." />
            ) : (
              <Card className="divide-y divide-hairline">
                {shownHistory.map((r) => (
                  <button key={r.id} type="button" onClick={() => setOpenRun(r)} className="flex w-full items-center gap-3 px-4 py-3 text-left hover:bg-surface-subtle">
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-sm font-semibold text-primary">{r.routine_name}</p>
                      <p className="truncate text-xs text-secondary">{r.summary || r.error || '—'}</p>
                    </div>
                    <span className="text-xs text-secondary">{STATUS_LABEL[r.status] ?? r.status}</span>
                    <span className="w-36 text-right text-xs text-secondary">{new Date(r.scheduled_for).toLocaleString()}</span>
                  </button>
                ))}
              </Card>
            )}
            <p className="mt-4 text-xs text-secondary">Open a run to read its saved result.</p>
          </>
        )}
      </PageContainer>

      <CreateRoutineModal open={creating} onClose={() => setCreating(false)} agents={agents}
        onCreated={(text) => { setCreating(false); setMsg({ kind: 'success', text }); load(); }} />
      <Modal open={!!openRun} onClose={() => setOpenRun(null)} title={openRun?.routine_name} description={openRun ? `${STATUS_LABEL[openRun.status] ?? openRun.status} · ${new Date(openRun.scheduled_for).toLocaleString()} · ${openRun.trigger === 'manual' ? 'Run manually' : 'Scheduled'}` : ''}>
        {openRun && (openRun.summary ? <Markdown>{openRun.summary}</Markdown> : <p className="text-sm text-secondary">{openRun.error || 'No result was saved for this run.'}</p>)}
      </Modal>
      <HowItWorksModal open={how.open} onClose={how.close} title="How routines work" subtitle="Scheduled work your agent runs even when you are away." steps={STEPS} />
    </DashboardLayout>
  );
}
