'use client';

import React, { useEffect, useRef, useState } from 'react';
import { Loader2, Plus, Upload, X } from 'lucide-react';
import { Content, Envelope, Skill, emptyContent, listFields } from './types';

const input = 'w-full px-3 py-2 text-sm rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950';

// SkillEditor drafts a new skill or the next version of one. Drafts are
// candidates: nothing uses them until an owner or admin approves.
export function SkillEditor({
  skill,
  start,
  tools,
  onDone,
  onCancel,
}: {
  skill?: Skill;
  start?: Content;
  tools: string[];
  onDone: (msg: string, ok: boolean, skillId?: string) => void;
  onCancel: () => void;
}) {
  const [name, setName] = useState('');
  const [c, setC] = useState<Content>(() => (start ? JSON.parse(JSON.stringify(start)) : emptyContent()));
  const [busy, setBusy] = useState(false);
  const set = <K extends keyof Content>(k: K, v: Content[K]) => setC((x) => ({ ...x, [k]: v }));

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const body = { ...c, name, steps: c.steps.filter((s) => s.text.trim()) };
      const res = await fetch(skill ? `/api/skills/${skill.id}/drafts` : '/api/skills', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      const json: Envelope<Skill> = await res.json();
      if (!res.ok || !json.data) {
        onDone(json.error?.message || 'Could not save the draft.', false);
        return;
      }
      onDone(`Draft v${json.data.latest_version} of ${json.data.name} saved. It isn't used until it's approved.`, true, json.data.id);
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="p-5 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4">
      <div className="flex items-center justify-between">
        <h2 className="text-sm font-bold text-slate-900 dark:text-slate-100">{skill ? `Draft a new version of ${skill.name}` : 'Write a skill'}</h2>
        <button type="button" onClick={onCancel} aria-label="Close" className="p-1 text-slate-500">
          <X size={16} />
        </button>
      </div>
      {!skill && (
        <div className="space-y-1">
          <label htmlFor="skill-name" className="block text-xs text-slate-500">Name</label>
          <input id="skill-name" value={name} onChange={(e) => setName(e.target.value)} required maxLength={100} placeholder="Handle refund requests" className={input} />
        </div>
      )}
      <div className="space-y-1">
        <label htmlFor="skill-purpose" className="block text-xs text-slate-500">Purpose</label>
        <input id="skill-purpose" value={c.purpose} onChange={(e) => set('purpose', e.target.value)} required maxLength={1000} className={input} />
      </div>
      <div className="space-y-1">
        <label htmlFor="skill-trigger" className="block text-xs text-slate-500">When it applies</label>
        <input id="skill-trigger" value={c.trigger} onChange={(e) => set('trigger', e.target.value)} maxLength={1000} placeholder="A customer asks for a refund" className={input} />
      </div>
      <fieldset className="space-y-2">
        <legend className="text-xs text-slate-500 mb-1">Steps</legend>
        {c.steps.map((s, i) => (
          <div key={i} className="flex gap-2 items-start">
            <span className="text-xs text-slate-400 pt-2.5 w-4">{i + 1}.</span>
            <input
              value={s.text}
              aria-label={`Step ${i + 1}`}
              onChange={(e) => set('steps', c.steps.map((x, j) => (j === i ? { ...x, text: e.target.value } : x)))}
              className={input}
            />
            <select
              value={s.tool || ''}
              aria-label={`Tool for step ${i + 1}`}
              onChange={(e) => set('steps', c.steps.map((x, j) => (j === i ? { ...x, tool: e.target.value || undefined } : x)))}
              className="px-2 py-2 text-xs rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950 max-w-[12rem]"
            >
              <option value="">No tool</option>
              {tools.map((t) => (
                <option key={t} value={t}>
                  {t}
                </option>
              ))}
            </select>
            {c.steps.length > 1 && (
              <button type="button" aria-label={`Remove step ${i + 1}`} onClick={() => set('steps', c.steps.filter((_, j) => j !== i))} className="pt-2 text-slate-400">
                <X size={14} />
              </button>
            )}
          </div>
        ))}
        <button type="button" onClick={() => set('steps', [...c.steps, { text: '' }])} className="text-xs font-semibold text-brand-emerald dark:text-brand-mint flex items-center gap-1">
          <Plus size={12} /> Add step
        </button>
      </fieldset>
      <div className="grid gap-3 sm:grid-cols-2">
        {listFields.map(({ key, label }) => (
          <div key={key} className="space-y-1">
            <label htmlFor={`skill-${key}`} className="block text-xs text-slate-500">
              {label} <span className="text-slate-400">(one per line)</span>
            </label>
            <textarea
              id={`skill-${key}`}
              rows={3}
              value={(c[key] as string[]).join('\n')}
              onChange={(e) => set(key, e.target.value.split('\n') as never)}
              className={input}
            />
          </div>
        ))}
      </div>
      <div className="space-y-1">
        <label htmlFor="skill-output" className="block text-xs text-slate-500">Expected output</label>
        <input id="skill-output" value={c.expected_output} onChange={(e) => set('expected_output', e.target.value)} maxLength={2000} className={input} />
      </div>
      <div className="flex justify-end gap-2">
        <button type="button" onClick={onCancel} className="px-4 py-2 rounded-xl text-xs font-semibold border border-slate-200 dark:border-slate-700">
          Cancel
        </button>
        <button type="submit" disabled={busy} className="px-4 py-2 bg-brand-emerald hover:bg-brand-emerald-hover text-white rounded-xl text-xs font-semibold disabled:opacity-50">
          {busy ? 'Saving…' : 'Save draft'}
        </button>
      </div>
    </form>
  );
}

interface TeachSession {
  id: string;
  status: 'processing' | 'drafted' | 'failed';
  stage?: string;
  error?: string;
  skill_id?: string;
  result_version?: number;
}

// TeachForm: show Breno how a task is done — notes, a voice recording, or a
// screen recording with narration — and get a draft to review.
export function TeachForm({ skills, onDone, onCancel }: { skills: Skill[]; onDone: (msg: string, ok: boolean, skillId?: string) => void; onCancel: () => void }) {
  const [target, setTarget] = useState('new');
  const [name, setName] = useState('');
  const [notes, setNotes] = useState('');
  const [file, setFile] = useState<File | null>(null);
  const [session, setSession] = useState<TeachSession | null>(null);
  const [busy, setBusy] = useState(false);
  const timer = useRef<ReturnType<typeof setInterval> | null>(null);

  useEffect(() => () => {
    if (timer.current) clearInterval(timer.current);
  }, []);

  const poll = (id: string) => {
    timer.current = setInterval(async () => {
      const res = await fetch(`/api/skills/teach/${id}`);
      const json: Envelope<TeachSession> = await res.json();
      if (!json.data) return;
      setSession(json.data);
      if (json.data.status !== 'processing') {
        if (timer.current) clearInterval(timer.current);
        setBusy(false);
        if (json.data.status === 'drafted') {
          onDone(`Breno drafted v${json.data.result_version}. Review it below before anything uses it.`, true, json.data.skill_id);
        }
      }
    }, 1500);
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setSession(null);
    const form = new FormData();
    if (target === 'new') form.set('name', name);
    else form.set('skill_id', target);
    form.set('notes', notes);
    if (file) form.set('file', file);
    const res = await fetch('/api/skills/teach', { method: 'POST', body: form });
    const json: Envelope<TeachSession> = await res.json();
    if (!res.ok || !json.data) {
      setBusy(false);
      onDone(json.error?.message || 'Could not start.', false);
      return;
    }
    setSession(json.data);
    poll(json.data.id);
  };

  return (
    <form onSubmit={submit} className="p-5 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4">
      <div className="flex items-center justify-between">
        <div>
          <h2 className="text-sm font-bold text-slate-900 dark:text-slate-100">Teach Breno</h2>
          <p className="text-xs text-slate-500">
            Show how a task is done: describe it, record yourself explaining it, or upload a screen recording with narration. Breno drafts a skill from
            what you show; you review it before anything uses it. Recordings are deleted after processing.
          </p>
        </div>
        <button type="button" onClick={onCancel} aria-label="Close" className="p-1 text-slate-500">
          <X size={16} />
        </button>
      </div>
      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1">
          <label htmlFor="teach-target" className="block text-xs text-slate-500">This is</label>
          <select id="teach-target" value={target} onChange={(e) => setTarget(e.target.value)} className={input}>
            <option value="new">A new skill</option>
            {skills.map((s) => (
              <option key={s.id} value={s.id}>
                An improvement to {s.name}
              </option>
            ))}
          </select>
        </div>
        {target === 'new' && (
          <div className="space-y-1">
            <label htmlFor="teach-name" className="block text-xs text-slate-500">Skill name</label>
            <input id="teach-name" value={name} onChange={(e) => setName(e.target.value)} required maxLength={100} placeholder="Onboard a new supplier" className={input} />
          </div>
        )}
      </div>
      <div className="space-y-1">
        <label htmlFor="teach-notes" className="block text-xs text-slate-500">Notes</label>
        <textarea id="teach-notes" rows={4} value={notes} onChange={(e) => setNotes(e.target.value)} maxLength={20000} placeholder="Walk through how you do it, including the exceptions and who signs off." className={input} />
      </div>
      <div className="space-y-1">
        <label htmlFor="teach-file" className="block text-xs text-slate-500">Recording (optional): audio, or a screen recording up to 30 minutes</label>
        <label htmlFor="teach-file" className="flex items-center gap-2 px-3 py-2 rounded-xl border border-dashed border-slate-300 dark:border-slate-700 text-xs cursor-pointer">
          <Upload size={14} /> {file ? `${file.name} (${Math.round(file.size / 1e6)} MB)` : 'Choose a file'}
        </label>
        <input id="teach-file" type="file" accept="audio/*,video/*" className="sr-only" onChange={(e) => setFile(e.target.files?.[0] || null)} />
      </div>
      {session && (
        <p role="status" className={`text-xs ${session.status === 'failed' ? 'text-rose-600 dark:text-rose-400' : 'text-slate-500'} flex items-center gap-2`}>
          {session.status === 'processing' && <Loader2 size={12} className="animate-spin" />}
          {session.status === 'processing' ? `Working: ${session.stage || 'starting'}…` : session.status === 'failed' ? session.error : 'Drafted.'}
        </p>
      )}
      <div className="flex justify-end gap-2">
        <button type="button" onClick={onCancel} className="px-4 py-2 rounded-xl text-xs font-semibold border border-slate-200 dark:border-slate-700">
          Cancel
        </button>
        <button type="submit" disabled={busy || (!notes.trim() && !file)} className="px-4 py-2 bg-brand-emerald hover:bg-brand-emerald-hover text-white rounded-xl text-xs font-semibold disabled:opacity-50">
          {busy ? 'Drafting…' : 'Draft the skill'}
        </button>
      </div>
    </form>
  );
}
