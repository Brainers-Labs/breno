'use client';

import Link from 'next/link';
import { useRouter } from 'next/navigation';
import React, { useEffect, useRef, useState } from 'react';
import { ArrowUpRight, BookOpen, Eye, FileCode2, FolderUp, Save, Wand2, X } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Button, Card, Field, Notice, PageContainer, inputClass } from '@/components/page/primitives';
import { Markdown } from '@/components/page/markdown';
import { getStoredUser, isWorkspaceAdmin } from '@/lib/auth';
import { parseSkillMD } from '@/lib/skills-client';
import { cn } from '@/lib/utils';

const TEMPLATE = `---
description: One sentence on what this skill does and when the agent should use it.
---

# How to ...

## When to use
- ...

## Steps
1. ...
2. ...

## Rules
- Ask before sending, deleting or paying for anything.
`;

export default function NewSkillPage() {
  const router = useRouter();
  const folder = useRef<HTMLInputElement>(null);
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [category, setCategory] = useState('');
  const [body, setBody] = useState(TEMPLATE);
  const [mode, setMode] = useState<'markdown' | 'preview'>('markdown');
  const [categories, setCategories] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [note, setNote] = useState('');

  useEffect(() => {
    fetch('/api/skills/library').then((r) => r.json()).then((d) => {
      setCategories(Array.from(new Set(((d.data?.skills ?? []) as { category: string }[]).map((s) => s.category))).sort());
    }).catch(() => {});
    folder.current?.setAttribute('webkitdirectory', '');
  }, []);

  // Upload folder: read SKILL.md from the chosen folder and fill the form.
  const onFolder = async (files: FileList | null) => {
    if (!files?.length) return;
    const skill = Array.from(files).find((f) => f.name.toLowerCase() === 'skill.md');
    if (!skill) return setError('That folder has no SKILL.md file.');
    const text = await skill.text();
    const { fields, body: md } = parseSkillMD(text);
    const folderName = (skill as File & { webkitRelativePath?: string }).webkitRelativePath?.split('/')[0] ?? '';
    setName((fields.name || folderName.replace(/[-_]/g, ' ')).slice(0, 64));
    setDescription((fields.description || '').slice(0, 280));
    if (fields.category) setCategory(fields.category);
    setBody(text.slice(0, 64000));
    const others = files.length - 1;
    setNote(`Loaded SKILL.md${md ? '' : ' (empty body)'} from “${folderName}”.${others > 0 ? ` ${others} other file${others === 1 ? '' : 's'} in the folder aren’t used — put what the agent needs into SKILL.md.` : ''}`);
    setError('');
  };

  const create = async () => {
    setSaving(true);
    setError('');
    const { body: md } = parseSkillMD(body);
    try {
      const res = await fetch('/api/skills', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: name.trim(), category: category.trim(), description: description.trim(), purpose: description.trim(), body_md: md }),
      });
      const d = await res.json();
      if (!res.ok) throw new Error(d.error?.message || 'Could not create the skill');
      // An owner or admin writing a skill is also its reviewer.
      if (isWorkspaceAdmin(getStoredUser()) && d.data?.candidates?.[0]) {
        await fetch(`/api/skills/${d.data.id}/versions/${d.data.candidates[0].version}/approve`, {
          method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ note: 'written in the skill editor' }),
        });
      }
      router.push('/skills');
    } catch (e) {
      setError((e as Error).message);
      setSaving(false);
    }
  };

  return (
    <DashboardLayout title="New skill" bare>
      <PageContainer width="wide">
        <div className="mb-6 flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between">
          <div className="max-w-[560px]">
            <h1 className="text-[26px] font-semibold tracking-tight text-primary">New skill</h1>
            <p className="mt-2 text-sm leading-relaxed text-secondary">
              Skills appear in the library for your whole workspace and can be turned on per agent. When a message relates to this skill’s name or description, the agent opens the full skill and follows the instructions you write below.
            </p>
          </div>
          <div className="flex flex-wrap gap-2">
            <input ref={folder} type="file" multiple hidden onChange={(e) => onFolder(e.target.files)} />
            <Button variant="secondary" icon={<FolderUp size={14} />} onClick={() => folder.current?.click()}>Upload folder</Button>
            <Link href="/skills" className="inline-flex h-9 items-center gap-1.5 rounded-full border border-hairline px-4 text-[13px] font-semibold text-primary hover:bg-surface-subtle"><X size={14} /> Cancel</Link>
            <Button icon={<Save size={14} />} loading={saving} disabled={!name.trim() || !description.trim() || !parseSkillMD(body).body} onClick={create}>Create skill</Button>
          </div>
        </div>

        <Card className="mb-6 flex items-start gap-3 bg-surface-subtle p-4">
          <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[8px] border border-hairline bg-surface"><Wand2 size={15} /></span>
          <div>
            <p className="text-sm font-semibold text-primary">Recommended: let your agent build this skill for you</p>
            <p className="mt-0.5 text-xs leading-relaxed text-secondary">
              If you don’t already have a skill written, you don’t have to fill this out by hand. <Link href="/teach" className="underline">Teach Breno</Link> by recording the task once, or ask your agent in chat to draft a SKILL.md — then refine it by talking back and forth.
            </p>
          </div>
        </Card>
        {error && <Notice kind="error" className="mb-4">{error}</Notice>}
        {note && <Notice kind="info" className="mb-4">{note}</Notice>}

        <div className="grid grid-cols-1 gap-6 lg:grid-cols-[1fr_260px]">
          <div className="space-y-5">
            <Field label="Name" counter={`${name.length}/64`}>
              <input value={name} onChange={(e) => setName(e.target.value.slice(0, 64))} placeholder="e.g. Metricool API" className={inputClass} />
            </Field>
            <Field label="Description" counter={`${description.length}/280`} hint="The agent reads this to decide when to open the skill. It’s saved as the description line at the top of the SKILL.md.">
              <textarea value={description} onChange={(e) => setDescription(e.target.value.slice(0, 280))} rows={3}
                placeholder="e.g. Pull a client’s ad spend from the connected ad accounts and summarize what changed this week." className={inputClass} />
            </Field>
            <Field label="Category" hint="Groups the skill in your library. Pick one or type a new name to create it.">
              <input value={category} onChange={(e) => setCategory(e.target.value)} list="skill-categories" placeholder="Choose a category" className={inputClass} />
              <datalist id="skill-categories">{categories.map((c) => <option key={c} value={c} />)}</datalist>
            </Field>
            <Field label="SKILL.md" counter={`${body.length}/64000`}>
              <div className="mb-2 flex gap-1">
                {(['markdown', 'preview'] as const).map((m) => (
                  <button key={m} type="button" onClick={() => setMode(m)} aria-pressed={mode === m}
                    className={cn('inline-flex h-7 items-center gap-1.5 rounded-full px-3 text-xs font-medium', mode === m ? 'border border-hairline bg-surface-subtle text-primary' : 'text-secondary')}>
                    {m === 'markdown' ? <FileCode2 size={12} /> : <Eye size={12} />}{m === 'markdown' ? 'Markdown' : 'Preview'}
                  </button>
                ))}
              </div>
              {mode === 'markdown' ? (
                <textarea value={body} onChange={(e) => setBody(e.target.value.slice(0, 64000))} rows={20} spellCheck={false} className={cn(inputClass, 'font-mono text-[13px] leading-relaxed')} />
              ) : (
                <Card className="min-h-[360px] p-5"><Markdown>{parseSkillMD(body).body || '_Nothing to preview yet._'}</Markdown></Card>
              )}
            </Field>
          </div>
          <aside className="space-y-4">
            <Card className="bg-surface-subtle p-4">
              <p className="flex items-center gap-2 text-sm font-semibold text-primary"><BookOpen size={14} /> New to skills?</p>
              <p className="mt-2 text-xs leading-relaxed text-secondary">Custom skills are more powerful than they look, and easier to make than you’d think. Browse the library’s skills for examples of good ones.</p>
              <Link href="/skills" className="mt-3 inline-flex items-center gap-1 text-xs font-semibold text-primary hover:underline">Read the library <ArrowUpRight size={12} /></Link>
            </Card>
            <Card className="p-4">
              <p className="text-sm font-semibold text-primary">How agents use this</p>
              <p className="mt-2 text-xs leading-relaxed text-secondary">
                When someone’s message relates to this skill’s name or description, the agent pulls up the full skill and follows the instructions you write in the body. Write it like a clear step-by-step guide. Spell out what to do and anything needed first. Skills from members are reviewed by an owner or admin before agents use them.
              </p>
            </Card>
          </aside>
        </div>
      </PageContainer>
    </DashboardLayout>
  );
}
