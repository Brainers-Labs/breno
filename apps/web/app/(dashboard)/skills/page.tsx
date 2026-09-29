'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { BookOpenCheck, Check, ChevronDown, ChevronRight, GraduationCap, History, Loader2, Pencil, Plus, RotateCcw, X } from 'lucide-react';
import { Procedure } from '@/components/skills/procedure';
import { SkillEditor, TeachForm } from '@/components/skills/editor';
import { Content, Envelope, Skill, SkillVersion, ago } from '@/components/skills/types';

// Skills (ADR-019): the organization's procedures, versioned. Drafts —
// written, or taught by demonstration — are used by no agent until an owner
// or admin approves them; any earlier version can be restored.

const sourceLabel: Record<string, string> = { manual: 'written', teach: 'taught by demonstration', revert: 'restored' };

function content(v: SkillVersion): Content {
  return v;
}

function Evidence({ v }: { v: SkillVersion }) {
  const ref = v.source_ref || {};
  if (v.source !== 'teach') return null;
  return (
    <details className="text-xs text-slate-500">
      <summary className="cursor-pointer font-semibold text-brand-emerald dark:text-brand-mint">What it was drafted from</summary>
      <div className="mt-2 space-y-2">
        {ref.notes && <p className="whitespace-pre-wrap"><span className="font-semibold">Notes:</span> {ref.notes}</p>}
        {ref.transcript && <p className="whitespace-pre-wrap"><span className="font-semibold">Narration:</span> {ref.transcript}</p>}
        {ref.frames?.map((f, i) => (
          <p key={i}>
            <span className="font-semibold">Screen at {f.at}:</span> {f.description}
          </p>
        ))}
      </div>
    </details>
  );
}

function Review({ skill, v, canReview, onChanged }: { skill: Skill; v: SkillVersion; canReview: boolean; onChanged: (m: string, ok: boolean) => void }) {
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState<'approve' | 'reject' | null>(null);
  const decide = async (kind: 'approve' | 'reject') => {
    setBusy(kind);
    try {
      const res = await fetch(`/api/skills/${skill.id}/versions/${v.version}/${kind}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ note }),
      });
      const json: Envelope<Skill> = await res.json();
      onChanged(res.ok ? (kind === 'approve' ? `Approved v${v.version} of ${skill.name}. Agents that follow it use this version now.` : `Rejected v${v.version}.`) : json.error?.message || 'That did not save.', res.ok);
    } finally {
      setBusy(null);
    }
  };
  return (
    <section className="p-4 rounded-xl border border-amber-500/30 bg-amber-500/5 space-y-3">
      <header className="flex items-center justify-between flex-wrap gap-2">
        <h4 className="text-xs font-bold text-slate-900 dark:text-slate-100">
          Draft v{v.version} · {sourceLabel[v.source]} {ago(v.created_at)}
        </h4>
        {skill.approved && <span className="text-[11px] text-slate-500">Changes against approved v{skill.approved.version} are highlighted</span>}
      </header>
      <Procedure content={content(v)} compare={skill.approved ? content(skill.approved) : undefined} />
      <Evidence v={v} />
      {canReview ? (
        <div className="space-y-2">
          <input value={note} onChange={(e) => setNote(e.target.value)} maxLength={2000} placeholder="Note (optional)" aria-label={`Review note for v${v.version}`}
            className="w-full px-3 py-2 text-sm rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950" />
          <div className="flex gap-2">
            <button onClick={() => decide('approve')} disabled={busy !== null} className="px-4 py-2 bg-brand-emerald hover:bg-brand-emerald-hover text-white rounded-xl text-xs font-semibold flex items-center gap-1.5 disabled:opacity-50">
              {busy === 'approve' ? <Loader2 size={12} className="animate-spin" /> : <Check size={12} />} Approve v{v.version}
            </button>
            <button onClick={() => decide('reject')} disabled={busy !== null} className="px-4 py-2 rounded-xl border border-slate-200 dark:border-slate-700 text-xs font-semibold text-rose-600 dark:text-rose-400 flex items-center gap-1.5 disabled:opacity-50">
              <X size={12} /> Reject
            </button>
          </div>
        </div>
      ) : (
        <p className="text-xs text-slate-500">A workspace owner or admin reviews drafts before agents use them.</p>
      )}
    </section>
  );
}

function VersionHistory({ skill, canReview, onChanged }: { skill: Skill; canReview: boolean; onChanged: (m: string, ok: boolean) => void }) {
  const [versions, setVersions] = useState<SkillVersion[] | null>(null);
  useEffect(() => {
    fetch(`/api/skills/${skill.id}/versions`).then((r) => r.json()).then((j: Envelope<SkillVersion[]>) => setVersions(j.data || []));
  }, [skill.id, skill.latest_version, skill.approved_version]);
  const restore = async (v: number) => {
    const res = await fetch(`/api/skills/${skill.id}/versions/${v}/restore`, { method: 'POST' });
    const json: Envelope<Skill> = await res.json();
    onChanged(res.ok ? `Restored v${v} as v${json.data?.approved_version}.` : json.error?.message || 'Could not restore.', res.ok);
  };
  if (!versions) return <Loader2 size={14} className="animate-spin text-brand-emerald" />;
  return (
    <ul className="space-y-1.5 text-xs">
      {versions.map((v) => (
        <li key={v.id} className="flex items-center justify-between gap-2">
          <span>
            <span className="font-semibold">v{v.version}</span> <span className="capitalize">{v.state}</span>
            <span className="text-slate-500">
              {' '}
              · {sourceLabel[v.source]} {ago(v.created_at)}
              {v.review_note && ` · “${v.review_note}”`}
            </span>
          </span>
          {canReview && v.state === 'superseded' && (
            <button onClick={() => restore(v.version)} className="flex items-center gap-1 font-semibold text-brand-emerald dark:text-brand-mint">
              <RotateCcw size={12} /> Restore
            </button>
          )}
        </li>
      ))}
    </ul>
  );
}

function SkillCard({ skill, canReview, onChanged, onDraft }: { skill: Skill; canReview: boolean; onChanged: (m: string, ok: boolean) => void; onDraft: () => void }) {
  const [open, setOpen] = useState(skill.candidates.length > 0 && canReview);
  const [history, setHistory] = useState(false);
  const post = async (path: string, msg: string) => {
    const res = await fetch(`/api/skills/${skill.id}/${path}`, { method: 'POST' });
    const json: Envelope<Skill> = await res.json();
    onChanged(res.ok ? msg : json.error?.message || 'That did not save.', res.ok);
  };
  return (
    <article className="p-5 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-3">
      <header className="flex items-start justify-between gap-3 flex-wrap">
        <button onClick={() => setOpen(!open)} className="text-left space-y-1" aria-expanded={open}>
          <h3 className="text-sm font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
            {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />} {skill.name}
          </h3>
          <p className="text-xs text-slate-500 pl-5">
            {skill.approved ? `v${skill.approved.version} in use · validated ${ago(skill.approved.last_validated_at)}` : 'No approved version yet — agents can’t use it'}
            {skill.candidates.length > 0 && <span className="text-amber-700 dark:text-amber-400"> · {skill.candidates.length} draft{skill.candidates.length === 1 ? '' : 's'} to review</span>}
          </p>
        </button>
        <div className="flex items-center gap-1.5 flex-wrap">
          <button onClick={onDraft} className="px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-semibold flex items-center gap-1">
            <Pencil size={12} /> Draft changes
          </button>
          {canReview && skill.approved && (
            <button onClick={() => post('validate', `Confirmed ${skill.name} is still accurate.`)} className="px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-semibold">
              Still accurate
            </button>
          )}
        </div>
      </header>
      {open && (
        <div className="space-y-4 pl-5">
          {skill.approved && <Procedure content={content(skill.approved)} />}
          {skill.candidates.map((v) => (
            <Review key={v.id} skill={skill} v={v} canReview={canReview} onChanged={onChanged} />
          ))}
          <div className="flex items-center gap-3">
            <button onClick={() => setHistory(!history)} className="text-xs font-semibold text-slate-600 dark:text-slate-300 flex items-center gap-1">
              <History size={12} /> Version history
            </button>
            {canReview && (
              <button onClick={() => post('archive', `Archived ${skill.name}; agents stop following it.`)} className="text-xs font-semibold text-rose-600 dark:text-rose-400">
                Archive
              </button>
            )}
          </div>
          {history && <VersionHistory skill={skill} canReview={canReview} onChanged={onChanged} />}
        </div>
      )}
    </article>
  );
}

export default function SkillsPage() {
  const [skills, setSkills] = useState<Skill[]>([]);
  const [canReview, setCanReview] = useState(false);
  const [tools, setTools] = useState<string[]>([]);
  const [loading, setLoading] = useState(true);
  const [mode, setMode] = useState<{ kind: 'write'; skill?: Skill } | { kind: 'teach' } | null>(null);
  const [message, setMessage] = useState<{ text: string; ok: boolean } | null>(null);

  const load = useCallback(async () => {
    try {
      const [s, c] = await Promise.all([fetch('/api/skills'), fetch('/api/agents/definitions/catalog')]);
      const sj: Envelope<{ skills: Skill[]; can_review: boolean }> = await s.json();
      const cj: Envelope<{ tools: { key: string }[] }> = await c.json();
      setSkills(sj.data?.skills || []);
      setCanReview(!!sj.data?.can_review);
      setTools((cj.data?.tools || []).map((t) => t.key));
    } catch {
      setMessage({ text: 'Could not load skills.', ok: false });
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const changed = useCallback(
    (text: string, ok: boolean) => {
      setMessage({ text, ok });
      if (ok) setMode(null);
      load();
    },
    [load]
  );

  return (
    <DashboardLayout title="Skills">
      <div className="space-y-6 max-w-4xl mx-auto font-sans text-slate-700 dark:text-slate-300 pb-16">
        <div className="flex items-center justify-between gap-4 flex-wrap pb-4 border-b border-slate-200 dark:border-slate-800">
          <div>
            <h1 className="text-2xl font-bold tracking-tight text-slate-900 dark:text-slate-100 flex items-center gap-2.5">
              <BookOpenCheck className="text-brand-emerald dark:text-brand-mint" size={26} />
              Skills
            </h1>
            <p className="text-sm text-slate-500 dark:text-slate-400 mt-1">
              How your organization does things, as versioned procedures. Agents follow approved versions only.
            </p>
          </div>
          {mode === null && (
            <div className="flex gap-2">
              <button onClick={() => setMode({ kind: 'teach' })} className="px-4 py-2 bg-brand-emerald hover:bg-brand-emerald-hover text-white rounded-xl text-xs font-semibold flex items-center gap-1.5">
                <GraduationCap size={14} /> Teach Breno
              </button>
              <button onClick={() => setMode({ kind: 'write' })} className="px-4 py-2 rounded-xl border border-slate-200 dark:border-slate-700 text-xs font-semibold flex items-center gap-1.5">
                <Plus size={14} /> Write a skill
              </button>
            </div>
          )}
        </div>

        {message && (
          <div role="status" className={`p-3 rounded-2xl text-sm border ${message.ok ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300' : 'border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-300'}`}>
            {message.text}
          </div>
        )}

        {mode?.kind === 'teach' && <TeachForm skills={skills} onDone={changed} onCancel={() => setMode(null)} />}
        {mode?.kind === 'write' && (
          <SkillEditor
            key={mode.skill?.id || 'new'}
            skill={mode.skill}
            start={mode.skill?.approved || mode.skill?.candidates[mode.skill.candidates.length - 1]}
            tools={tools}
            onDone={changed}
            onCancel={() => setMode(null)}
          />
        )}

        {loading ? (
          <div className="py-16 flex justify-center">
            <Loader2 className="animate-spin text-brand-emerald" />
          </div>
        ) : skills.length === 0 && mode === null ? (
          <div className="py-16 text-center space-y-1">
            <p className="text-sm font-semibold text-slate-900 dark:text-slate-100">No skills yet</p>
            <p className="text-xs text-slate-500">Teach Breno how a task is done — describe it or record yourself doing it — and review the draft.</p>
          </div>
        ) : (
          <div className="space-y-4">
            {skills.map((s) => (
              <SkillCard key={`${s.id}-${s.latest_version}-${s.approved_version}`} skill={s} canReview={canReview} onChanged={changed} onDraft={() => setMode({ kind: 'write', skill: s })} />
            ))}
          </div>
        )}
      </div>
    </DashboardLayout>
  );
}
