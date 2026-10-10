'use client';

import Link from 'next/link';
import { useParams } from 'next/navigation';
import React, { useCallback, useEffect, useState } from 'react';
import { ArrowLeft, Pencil } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Button, Card, EmptyCard, Field, Notice, PageContainer, SkeletonRows, inputClass } from '@/components/page/primitives';
import { SkillDetail } from '@/components/skills/skill-detail';
import { Skill } from '@/components/skills/types';
import { getStoredUser, isWorkspaceAdmin } from '@/lib/auth';

export default function SkillPage() {
  const { id } = useParams<{ id: string }>();
  const [skill, setSkill] = useState<(Skill & { description?: string; category?: string }) | null>(null);
  const [error, setError] = useState('');
  const [msg, setMsg] = useState<{ text: string; ok: boolean } | null>(null);
  const [drafting, setDrafting] = useState(false);
  const [body, setBody] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(() => {
    fetch(`/api/skills/${id}`).then((r) => r.json()).then((d) => {
      if (d.success === false) throw new Error(d.error?.message || 'Skill not found');
      setSkill(d.data);
    }).catch((e) => setError(e.message));
  }, [id]);
  useEffect(load, [load]);

  const startDraft = () => {
    const v = (skill?.candidates?.[0] ?? skill?.approved) as unknown as { body_md?: string } | undefined;
    setBody(v?.body_md ?? '');
    setDrafting(true);
  };

  const saveDraft = async () => {
    if (!skill) return;
    setBusy(true);
    const res = await fetch(`/api/skills/${skill.id}/drafts`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ purpose: skill.description || skill.approved?.purpose || skill.name, body_md: body }),
    });
    const d = await res.json().catch(() => ({}));
    setBusy(false);
    if (!res.ok) return setMsg({ text: d.error?.message || 'Could not save the draft', ok: false });
    setDrafting(false);
    setMsg({ text: 'Draft saved. It’s used once an owner or admin approves it.', ok: true });
    load();
  };

  return (
    <DashboardLayout title={skill?.name || 'Skill'} bare>
      <PageContainer width="default">
        <Link href="/skills" className="mb-4 inline-flex items-center gap-1.5 text-xs font-medium text-secondary hover:text-primary"><ArrowLeft size={13} /> Skill library</Link>
        {error ? <EmptyCard title="Skill not available" description={error} /> : !skill ? <SkeletonRows rows={3} /> : (
          <>
            <div className="mb-5 flex flex-wrap items-start justify-between gap-3">
              <div>
                <h1 className="text-[24px] font-semibold tracking-tight text-primary">{skill.name}</h1>
                {skill.description && <p className="mt-1 text-sm text-secondary">{skill.description}</p>}
              </div>
              <Button variant="secondary" icon={<Pencil size={13} />} onClick={startDraft}>Draft changes</Button>
            </div>
            {msg && <Notice kind={msg.ok ? 'success' : 'error'} className="mb-4">{msg.text}</Notice>}
            {drafting && (
              <Card className="mb-5 space-y-3 p-5">
                <Field label="SKILL.md body" hint="Saved as a new draft version for review.">
                  <textarea value={body} onChange={(e) => setBody(e.target.value)} rows={16} spellCheck={false} className={`${inputClass} font-mono text-[13px]`} />
                </Field>
                <div className="flex justify-end gap-2"><Button variant="ghost" onClick={() => setDrafting(false)}>Cancel</Button><Button onClick={saveDraft} loading={busy} disabled={!body.trim()}>Save draft</Button></div>
              </Card>
            )}
            <SkillDetail skill={skill} canReview={isWorkspaceAdmin(getStoredUser())} onChanged={(text, ok) => { setMsg({ text, ok }); load(); }} />
          </>
        )}
      </PageContainer>
    </DashboardLayout>
  );
}
