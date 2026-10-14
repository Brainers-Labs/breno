'use client';

import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Bot, Clock, Lightbulb, Repeat } from 'lucide-react';
import { Button, Modal, Notice, Select, Toggle, inputClass } from '@/components/page/primitives';
import { cn } from '@/lib/utils';

export interface RoutineInput {
  name: string;
  agent_definition_id: string;
  instructions: string;
  schedule_kind: 'weekly';
  days: number[];
  times: string[];
  cron: string;
  timezone: string;
  destination: 'notify' | 'history';
  run_once: boolean;
}

const IDEAS = [
  { tag: 'Daily', title: 'Morning standup & priorities', freq: 'daily', time: '09:00', prompt: 'Every morning, summarize yesterday’s progress, today’s meetings and the three priorities for the team, with anything overdue first.' },
  { tag: 'Weekly', title: 'Weekly metrics & progress digest', freq: 'weekly', time: '16:00', prompt: 'Every Friday, compile this week’s metrics, wins, blockers and next week’s focus into a short digest. Publish it as a report artifact.' },
  { tag: 'Inbox', title: 'Daily inbox & alert triage', freq: 'weekdays', time: '08:30', prompt: 'Go through new email and alerts since yesterday. List what needs a reply or action, summarize the rest, and draft replies for approval.' },
  { tag: 'Uptime', title: 'Service uptime & health check', freq: 'daily', time: '07:00', prompt: 'Check the status of our key services and integrations and tell me about anything degraded, with what changed since the last check.' },
];

const DAY_NAMES = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

function daysFor(freq: string, weekday: number): number[] {
  if (freq === 'daily') return [0, 1, 2, 3, 4, 5, 6];
  if (freq === 'weekdays') return [1, 2, 3, 4, 5];
  return [weekday];
}

function nextRun(days: number[], time: string): Date | null {
  const [h, m] = time.split(':').map(Number);
  if (Number.isNaN(h) || Number.isNaN(m)) return null;
  const now = new Date();
  for (let d = 0; d < 8; d++) {
    const at = new Date(now.getFullYear(), now.getMonth(), now.getDate() + d, h, m, 0, 0);
    if (days.includes(at.getDay()) && at > now) return at;
  }
  return null;
}

interface Mentionable {
  label: string;
  kind: 'app' | 'skill';
}

export function CreateRoutineModal({
  open, onClose, onCreated, agents,
}: {
  open: boolean;
  onClose: () => void;
  onCreated: (msg: string) => void;
  agents: { id: string; name: string; avatar?: string; status: string }[];
}) {
  const [name, setName] = useState('');
  const [prompt, setPrompt] = useState('');
  const [freq, setFreq] = useState('daily');
  const [weekday, setWeekday] = useState(1);
  const [time, setTime] = useState('10:00');
  const [recurring, setRecurring] = useState(true);
  const [agent, setAgent] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [mentionables, setMentionables] = useState<Mentionable[]>([]);
  const [menu, setMenu] = useState<{ kind: 'app' | 'skill'; query: string; start: number } | null>(null);
  const area = useRef<HTMLTextAreaElement>(null);
  const tz = typeof Intl !== 'undefined' ? Intl.DateTimeFormat().resolvedOptions().timeZone : 'UTC';

  useEffect(() => {
    if (!open) return;
    setName(''); setPrompt(''); setFreq('daily'); setTime('10:00'); setRecurring(true); setError('');
    setAgent(agents.find((a) => a.status === 'active')?.id ?? '');
    Promise.all([
      fetch('/api/integrations/providers').then((r) => r.json()).catch(() => ({})),
      fetch('/api/skills').then((r) => r.json()).catch(() => ({})),
    ]).then(([p, s]) => {
      const apps: Mentionable[] = ((p.data?.providers ?? []) as { name: string; status: string }[])
        .filter((x) => x.status === 'connected').map((x) => ({ label: x.name, kind: 'app' }));
      const skills: Mentionable[] = ((s.data?.skills ?? []) as { name: string; approved_version?: number }[])
        .filter((x) => x.approved_version).map((x) => ({ label: x.name, kind: 'skill' }));
      setMentionables([...apps, ...skills]);
    });
  }, [open, agents]);

  const days = daysFor(freq, weekday);
  const next = useMemo(() => nextRun(days, time), [days, time]);
  const options = menu ? mentionables.filter((m) => m.kind === menu.kind && m.label.toLowerCase().includes(menu.query.toLowerCase())).slice(0, 6) : [];

  const onPromptChange = (v: string) => {
    setPrompt(v);
    const caret = area.current?.selectionStart ?? v.length;
    const before = v.slice(0, caret);
    const m = before.match(/(^|\s)([@/])([\w-]*)$/);
    setMenu(m ? { kind: m[2] === '@' ? 'app' : 'skill', query: m[3], start: caret - m[3].length - 1 } : null);
  };

  const insert = (label: string) => {
    if (!menu) return;
    const sigil = menu.kind === 'app' ? '@' : '/';
    const caret = area.current?.selectionStart ?? prompt.length;
    const v = `${prompt.slice(0, menu.start)}${sigil}${label} ${prompt.slice(caret)}`;
    setPrompt(v);
    setMenu(null);
    area.current?.focus();
  };

  const pickIdea = (i: (typeof IDEAS)[number]) => {
    setName(i.title);
    setPrompt(i.prompt);
    setFreq(i.freq);
    setTime(i.time);
    if (i.freq === 'weekly') setWeekday(5);
  };

  const create = async () => {
    setBusy(true);
    setError('');
    const body: RoutineInput = {
      name: name.trim(), agent_definition_id: agent, instructions: prompt.trim(), schedule_kind: 'weekly',
      days, times: [time], cron: '', timezone: tz, destination: 'notify', run_once: !recurring,
    };
    const res = await fetch('/api/routines', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    const d = await res.json().catch(() => ({}));
    setBusy(false);
    if (!res.ok) return setError(d.error?.message || 'Could not create the routine');
    onCreated(`Created “${d.data.name}”. Next run ${new Date(d.data.next_run_at).toLocaleString()}.`);
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      icon={<Repeat size={15} />}
      title="Create routine"
      description="The agent runs this routine on the schedule you set."
      width="max-w-[600px]"
      footer={
        <div className="flex w-full items-center gap-3">
          <label className="flex items-center gap-2 text-xs font-medium text-secondary">
            Agent:
            <span className="relative">
              <Bot size={13} className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2" />
              <select value={agent} onChange={(e) => setAgent(e.target.value)} aria-label="Agent"
                className="h-8 appearance-none rounded-full border border-hairline bg-surface pl-7 pr-3 text-xs text-primary">
                {agents.length === 0 && <option value="">Choose an agent</option>}
                {agents.map((a) => <option key={a.id} value={a.id} disabled={a.status !== 'active'}>{a.avatar} {a.name}</option>)}
              </select>
            </span>
          </label>
          <span className="flex-1" />
          <Button variant="ghost" onClick={onClose}>Cancel</Button>
          <Button onClick={create} loading={busy} disabled={!name.trim() || !prompt.trim() || !agent}>Create routine</Button>
        </div>
      }
    >
      <div className="space-y-4">
        {error && <Notice kind="error">{error}</Notice>}
        <div>
          <div className="mb-1.5 flex items-center justify-between text-[11px] font-semibold uppercase tracking-wider text-secondary">
            <label htmlFor="routine-title">Routine title</label>
            <span className="font-normal normal-case tracking-normal">{name.length}/120</span>
          </div>
          <input id="routine-title" value={name} onChange={(e) => setName(e.target.value.slice(0, 120))} placeholder="e.g. Morning standup reminder" className={cn(inputClass, 'h-11 text-[14px]')} />
        </div>
        <div className="rounded-[12px] border border-hairline bg-surface-subtle p-3">
          <p className="flex items-center gap-1.5 text-xs font-medium text-primary"><Lightbulb size={13} /> Prompt ideas to get started:</p>
          <div className="mt-2 flex flex-wrap gap-2">
            {IDEAS.map((i) => (
              <button key={i.title} type="button" onClick={() => pickIdea(i)} className="flex items-center gap-2 rounded-full border border-hairline bg-surface px-2.5 py-1 text-xs text-primary hover:border-hairline-strong">
                <span className="rounded-full bg-surface-subtle px-1.5 text-[10px] font-semibold">{i.tag}</span>{i.title}
              </button>
            ))}
          </div>
        </div>
        <div className="relative">
          <div className="mb-1.5 flex items-center justify-between text-[11px] font-semibold uppercase tracking-wider text-secondary">
            <label htmlFor="routine-prompt">What should the agent do?</label>
            <span className="font-normal normal-case tracking-normal">Use @ for apps, / for skills</span>
          </div>
          <textarea id="routine-prompt" ref={area} value={prompt} onChange={(e) => onPromptChange(e.target.value)} rows={5} maxLength={3500}
            onKeyDown={(e) => { if (menu && options.length && e.key === 'Enter') { e.preventDefault(); insert(options[0].label); } if (e.key === 'Escape') setMenu(null); }}
            placeholder="What should the agent do on each run? Use @ for apps, / for skills." className={cn(inputClass, 'resize-y')} />
          {menu && (
            <div className="absolute left-2 top-full z-modal mt-1 w-64 rounded-[10px] border border-hairline bg-surface p-1 shadow-elevated">
              {options.length === 0 ? (
                <p className="px-2.5 py-2 text-xs text-secondary">{menu.kind === 'app' ? 'No connected apps match — connect one under Integrations.' : 'No approved skills match.'}</p>
              ) : options.map((o) => (
                <button key={o.label} type="button" onMouseDown={(e) => { e.preventDefault(); insert(o.label); }} className="block w-full rounded-[8px] px-2.5 py-1.5 text-left text-xs text-primary hover:bg-surface-subtle">
                  {menu.kind === 'app' ? '@' : '/'}{o.label}
                </button>
              ))}
            </div>
          )}
        </div>
        <div className="rounded-[12px] border border-hairline p-3.5">
          <div className="flex items-center justify-between">
            <p className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-secondary"><Clock size={13} /> When</p>
            <label className="flex items-center gap-2 text-xs font-medium text-primary">Recurring <Toggle checked={recurring} onChange={setRecurring} label="Recurring" /></label>
          </div>
          <div className="mt-3 flex flex-wrap items-center gap-2 text-sm">
            <Select className="w-36" ariaLabel="Frequency" value={freq} onChange={setFreq}
              options={[{ value: 'daily', label: recurring ? 'Daily' : 'Next day' }, { value: 'weekdays', label: 'Weekdays' }, { value: 'weekly', label: 'Weekly' }]} />
            {freq === 'weekly' && (
              <Select className="w-36" ariaLabel="Day" value={String(weekday)} onChange={(v) => setWeekday(Number(v))}
                options={DAY_NAMES.map((d, i) => ({ value: String(i), label: `on ${d}` }))} />
            )}
            <span className="text-secondary">at</span>
            <input type="time" value={time} onChange={(e) => setTime(e.target.value)} aria-label="Time" className={cn(inputClass, 'h-9 w-28')} />
          </div>
          <p className="mt-2.5 text-xs text-secondary">
            Next run {next ? next.toLocaleString(undefined, { weekday: 'short', hour: '2-digit', minute: '2-digit', day: 'numeric', month: 'short' }) : '—'} ({tz}){!recurring && ' · runs once, then pauses'}
          </p>
        </div>
      </div>
    </Modal>
  );
}
