'use client';

import React, { useEffect, useState } from 'react';
import { Check, History, Loader2, RotateCcw, X } from 'lucide-react';
import { Procedure } from '@/components/skills/procedure';
import { Markdown } from '@/components/page/markdown';
import { Button, Card, Pill, inputClass } from '@/components/page/primitives';
import { Content, Envelope, Skill, SkillVersion, ago } from '@/components/skills/types';

// Skills (ADR-019) are versioned: drafts — written, uploaded, installed from
// the library or taught by demonstration — reach no agent until an owner or
// admin approves them; any earlier version can be restored.

const sourceLabel: Record<string, string> = {
  manual: 'written', teach: 'taught by demonstration', revert: 'restored', library: 'installed from the library', upload: 'uploaded',
};

type V = SkillVersion & { body_md?: string };

function View({ v, compare }: { v: V; compare?: Content }) {
  return v.body_md ? <Markdown>{v.body_md}</Markdown> : <Procedure content={v} compare={compare} />;
}

function Evidence({ v }: { v: SkillVersion }) {
  const ref = v.source_ref || {};
  if (v.source !== 'teach') return null;
  return (
    <details className="text-xs text-secondary">
      <summary className="cursor-pointer font-semibold text-primary">What it was drafted from</summary>
      <div className="mt-2 space-y-2">
        {ref.notes && <p className="whitespace-pre-wrap"><span className="font-semibold">Notes:</span> {ref.notes}</p>}
        {ref.transcript && <p className="whitespace-pre-wrap"><span className="font-semibold">Narration:</span> {ref.transcript}</p>}
        {ref.frames?.map((f, i) => <p key={i}><span className="font-semibold">Screen at {f.at}:</span> {f.description}</p>)}
      </div>
    </details>
  );
}

function Review({ skill, v, canReview, onChanged }: { skill: Skill; v: V; canReview: boolean; onChanged: (m: string, ok: boolean) => void }) {
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState<'approve' | 'reject' | null>(null);
  const decide = async (kind: 'approve' | 'reject') => {
    setBusy(kind);
    const res = await fetch(`/api/skills/${skill.id}/versions/${v.version}/${kind}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ note }) });
    const json: Envelope<Skill> = await res.json().catch(() => ({ success: false }));
    setBusy(null);
    onChanged(res.ok ? (kind === 'approve' ? `Approved v${v.version}. Agents that follow it use this version now.` : `Rejected v${v.version}.`) : json.error?.message || 'That did not save.', res.ok);
  };
  return (
    <Card className="space-y-3 bg-surface-subtle p-4">
      <p className="text-xs font-semibold text-primary">Draft v{v.version} · {sourceLabel[v.source] ?? v.source} {ago(v.created_at)}</p>
      <View v={v} compare={skill.approved ?? undefined} />
      <Evidence v={v} />
      {canReview ? (
        <div className="flex flex-wrap items-center gap-2">
          <input value={note} onChange={(e) => setNote(e.target.value)} maxLength={2000} placeholder="Note (optional)" aria-label="Review note" className={`${inputClass} h-9 flex-1`} />
          <Button variant="secondary" icon={<X size={13} />} loading={busy === 'reject'} onClick={() => decide('reject')}>Reject</Button>
          <Button icon={<Check size={13} />} loading={busy === 'approve'} onClick={() => decide('approve')}>Approve v{v.version}</Button>
        </div>
      ) : (
        <p className="text-xs text-secondary">A workspace owner or admin reviews drafts before agents use them.</p>
      )}
    </Card>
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
  if (!versions) return <Loader2 size={14} className="animate-spin text-secondary" />;
  return (
    <ul className="space-y-1.5 text-xs">
      {versions.map((v) => (
        <li key={v.id} className="flex items-center justify-between gap-2">
          <span className="text-primary">
            <span className="font-semibold">v{v.version}</span> <span className="capitalize">{v.state}</span>
            <span className="text-secondary"> · {sourceLabel[v.source] ?? v.source} {ago(v.created_at)}{v.review_note && ` · “${v.review_note}”`}</span>
          </span>
          {canReview && v.state === 'superseded' && (
            <button type="button" onClick={() => restore(v.version)} className="flex items-center gap-1 font-semibold text-primary hover:underline"><RotateCcw size={12} /> Restore</button>
          )}
        </li>
      ))}
    </ul>
  );
}

/** A skill with its approved version, drafts to review and history. */
export function SkillDetail({ skill, canReview, onChanged }: { skill: Skill; canReview: boolean; onChanged: (m: string, ok: boolean) => void }) {
  const [history, setHistory] = useState(false);
  const post = async (path: string, msg: string) => {
    const res = await fetch(`/api/skills/${skill.id}/${path}`, { method: 'POST' });
    const json: Envelope<Skill> = await res.json().catch(() => ({ success: false }));
    onChanged(res.ok ? msg : json.error?.message || 'That did not save.', res.ok);
  };
  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center gap-2">
        <Pill>{skill.approved ? `v${skill.approved.version} in use` : 'No approved version yet — agents can’t use it'}</Pill>
        {skill.approved?.last_validated_at && <Pill>Validated {ago(skill.approved.last_validated_at)}</Pill>}
        {canReview && skill.approved && <Button size="sm" variant="secondary" onClick={() => post('validate', 'Confirmed it’s still accurate.')}>Still accurate</Button>}
        {canReview && <Button size="sm" variant="ghost" onClick={() => post('archive', `Archived ${skill.name}; agents stop following it.`)}>Archive</Button>}
      </div>
      {skill.approved && <Card className="p-5"><View v={skill.approved as V} /></Card>}
      {skill.candidates.map((v) => <Review key={v.id} skill={skill} v={v as V} canReview={canReview} onChanged={onChanged} />)}
      <button type="button" onClick={() => setHistory(!history)} className="flex items-center gap-1 text-xs font-semibold text-secondary hover:text-primary"><History size={12} /> Version history</button>
      {history && <VersionHistory skill={skill} canReview={canReview} onChanged={onChanged} />}
    </div>
  );
}
