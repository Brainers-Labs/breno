'use client';

import { useRouter } from 'next/navigation';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { BookOpen, CheckCircle2, Download, Plus, PlusCircle, Search, Sparkles, Wand2 } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, Chip, EmptyCard, LinkButton, Modal, Notice, PageContainer, PageHeader, Pill, Select, SkeletonRows, UnderlineTabs, inputClass,
} from '@/components/page/primitives';
import { Markdown } from '@/components/page/markdown';
import { AgentDefinition } from '@/lib/agents';
import { WorkspaceSkill, enableSkillForAgent } from '@/lib/skills-client';
import { getStoredUser, isWorkspaceAdmin } from '@/lib/auth';
import { cn } from '@/lib/utils';

interface LibrarySkill {
  key: string;
  name: string;
  description: string;
  category: string;
  tag: string;
  installed_skill_id?: string;
  installed_state?: 'approved' | 'draft';
}
interface Toolkit {
  key: string;
  name: string;
  description: string;
  cover: string;
  skills: string[];
  installed: number;
}

// A card in the library: library entries and custom skills look the same.
interface Entry {
  id: string; // library key or skill id
  name: string;
  description: string;
  category: string;
  tag: string;
  library?: LibrarySkill;
  custom?: WorkspaceSkill;
}

function SkillCard({ e, onOpen, onEnable }: { e: Entry; onOpen: () => void; onEnable: () => void }) {
  const state = e.library?.installed_state ?? (e.custom ? (e.custom.approved_version ? 'approved' : 'draft') : undefined);
  return (
    <Card className="flex h-full flex-col p-4">
      <button type="button" onClick={onOpen} className="flex items-start gap-3 text-left">
        <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px] bg-gradient-intelligence text-action-primary-text"><Sparkles size={16} /></span>
        <span className="min-w-0">
          <span className="block text-sm font-semibold text-primary">{e.name}</span>
          <span className="mt-1.5 line-clamp-2 block text-xs leading-relaxed text-secondary">{e.description}</span>
        </span>
      </button>
      <div className="mt-auto flex items-center justify-between gap-2 pt-4">
        <span className="text-xs text-secondary">{e.tag || e.category}</span>
        {state === 'draft' ? (
          <Pill>Awaiting review</Pill>
        ) : (
          <button type="button" onClick={onEnable} className="inline-flex items-center gap-1 rounded-full border border-hairline px-2.5 py-1 text-[11px] font-medium text-primary hover:bg-surface-subtle">
            <PlusCircle size={12} /> Enable for agent
          </button>
        )}
      </div>
    </Card>
  );
}

export default function SkillsPage() {
  const router = useRouter();
  const [library, setLibrary] = useState<LibrarySkill[] | null>(null);
  const [toolkits, setToolkits] = useState<Toolkit[]>([]);
  const [custom, setCustom] = useState<WorkspaceSkill[]>([]);
  const [agents, setAgents] = useState<AgentDefinition[]>([]);
  const [canReview, setCanReview] = useState(false);
  const [tab, setTab] = useState<'all' | 'custom'>('all');
  const [category, setCategory] = useState('All');
  const [q, setQ] = useState('');
  const [open, setOpen] = useState<{ entry: Entry; body?: string } | null>(null);
  const [enabling, setEnabling] = useState<Entry | null>(null);
  const [agentPick, setAgentPick] = useState('');
  const [busy, setBusy] = useState<string | null>(null);
  const [msg, setMsg] = useState<{ kind: 'success' | 'error'; text: string } | null>(null);

  const load = useCallback(() => {
    fetch('/api/skills/library').then((r) => r.json()).then((d) => {
      setLibrary(d.data?.skills ?? []);
      setToolkits(d.data?.toolkits ?? []);
      setCanReview(!!d.data?.can_review);
    }).catch(() => setLibrary([]));
    fetch('/api/skills').then((r) => r.json()).then((d) => setCustom((d.data?.skills ?? []) as WorkspaceSkill[])).catch(() => {});
    fetch('/api/agents/definitions').then((r) => r.json()).then((d) => setAgents((d.data ?? []).filter((a: AgentDefinition) => a.status !== 'archived'))).catch(() => {});
  }, []);
  useEffect(() => {
    setCanReview(isWorkspaceAdmin(getStoredUser()));
    load();
  }, [load]);

  const customOnly = custom.filter((s) => !s.library_key && s.status === 'active');
  const entries: Entry[] = useMemo(() => {
    const lib = (library ?? []).map((l) => ({ id: l.key, name: l.name, description: l.description, category: l.category, tag: l.tag, library: l }));
    const own = customOnly.map((s) => ({ id: s.id, name: s.name, description: s.description || s.approved?.purpose || s.candidates[0]?.purpose || '', category: s.category || 'Custom', tag: 'Custom', custom: s }));
    return tab === 'custom' ? own : [...lib, ...own];
  }, [library, customOnly, tab]);
  const term = q.trim().toLowerCase();
  const filtered = entries.filter((e) => (category === 'All' || e.category === category) && (!term || e.name.toLowerCase().includes(term) || e.description.toLowerCase().includes(term)));
  const categories = useMemo(() => {
    const m: Record<string, number> = {};
    for (const e of entries) m[e.category] = (m[e.category] ?? 0) + 1;
    return Object.entries(m).sort((a, b) => a[0].localeCompare(b[0]));
  }, [entries]);
  const grouped = useMemo(() => {
    const m: Record<string, Entry[]> = {};
    for (const e of filtered) (m[e.category] ??= []).push(e);
    return Object.entries(m).sort((a, b) => a[0].localeCompare(b[0]));
  }, [filtered]);

  const openEntry = async (e: Entry) => {
    if (e.library?.installed_skill_id) {
      router.push(`/skills/${e.library.installed_skill_id}`);
    } else if (e.library) {
      const d = await fetch(`/api/skills/library/${e.library.key}`).then((r) => r.json()).catch(() => ({}));
      setOpen({ entry: e, body: d.data?.body });
    } else if (e.custom) {
      router.push(`/skills/${e.custom.id}`);
    }
  };

  const install = async (key: string, kind: 'library' | 'toolkits') => {
    setBusy(key);
    const res = await fetch(`/api/skills/${kind}/${key}/install`, { method: 'POST' });
    const d = await res.json().catch(() => ({}));
    setBusy(null);
    if (!res.ok) { setMsg({ kind: 'error', text: d.error?.message || 'Couldn’t install' }); return null; }
    setMsg({ kind: 'success', text: canReview ? 'Installed and approved — enable it for an agent.' : 'Installed as a draft. An owner or admin approves it before agents can use it.' });
    load();
    return d.data;
  };

  const enable = async () => {
    if (!enabling || !agentPick) return;
    setBusy('enable');
    try {
      let skillId = enabling.custom?.id ?? enabling.library?.installed_skill_id;
      if (!skillId && enabling.library) {
        const sk = await install(enabling.library.key, 'library');
        if (!sk) return;
        if (!sk.approved_version) throw new Error('Installed as a draft — it needs approval before an agent can use it.');
        skillId = sk.id;
      }
      await enableSkillForAgent(skillId!, agentPick);
      setMsg({ kind: 'success', text: `${enabling.name} is enabled for ${agents.find((a) => a.id === agentPick)?.name}.` });
      setEnabling(null);
      load();
    } catch (e) {
      setMsg({ kind: 'error', text: (e as Error).message });
    } finally {
      setBusy(null);
    }
  };

  const approve = async (s: WorkspaceSkill) => {
    const v = s.candidates[0];
    if (!v) return;
    const res = await fetch(`/api/skills/${s.id}/versions/${v.version}/approve`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ note: 'approved from the skill library' }) });
    const d = await res.json().catch(() => ({}));
    setMsg(res.ok ? { kind: 'success', text: `Approved ${s.name}.` } : { kind: 'error', text: d.error?.message || 'Couldn’t approve' });
    setOpen(null);
    load();
  };

  const total = (library?.length ?? 0) + customOnly.length;

  return (
    <DashboardLayout title="Skills" bare>
      <PageContainer width="wide">
        <PageHeader
          title="Skill library"
          description="Browse skills available in your library, then enable the right ones for each agent."
          actions={<><LinkButton href="/knowledge" variant="secondary" icon={<BookOpen size={14} />}>Knowledge base</LinkButton><LinkButton href="/skills/new" icon={<Plus size={15} />}>New skill</LinkButton></>}
        />
        <div className="relative mb-4">
          <Search size={15} className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-secondary" />
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search skills…" aria-label="Search skills" className={cn(inputClass, 'h-11 rounded-[12px] pl-10')} />
        </div>
        <UnderlineTabs className="mb-4" value={tab} onChange={(v) => { setTab(v); setCategory('All'); }}
          items={[{ value: 'all', label: 'All skills', count: total }, { value: 'custom', label: 'Custom skills', count: customOnly.length }]}
          trailing={<span className="text-xs text-secondary">{filtered.length} skills</span>} />
        <div className="mb-6 flex flex-wrap gap-2">
          <Chip active={category === 'All'} count={entries.length} onClick={() => setCategory('All')}>All</Chip>
          {categories.map(([c, n]) => <Chip key={c} active={category === c} count={n} onClick={() => setCategory(c)}>{c}</Chip>)}
        </div>
        {msg && <Notice kind={msg.kind} className="mb-4">{msg.text}</Notice>}

        {library === null ? <SkeletonRows rows={3} /> : (
          <>
            {tab === 'all' && category === 'All' && !term && toolkits.length > 0 && (
              <div className="mb-8 grid grid-cols-1 gap-4 md:grid-cols-2">
                {toolkits.map((k) => (
                  <Card key={k.key} className="flex flex-col p-3">
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img src={k.cover} alt="" aria-hidden className="h-[200px] w-full rounded-[10px] object-cover" />
                    <div className="px-1 pt-3">
                      <p className="text-[15px] font-semibold text-primary">{k.name}</p>
                      <p className="mt-1 text-xs leading-relaxed text-secondary">{k.description}</p>
                    </div>
                    <div className="mt-4 flex items-center justify-between border-t border-hairline px-1 pt-3">
                      <span className="text-xs text-secondary">{k.skills.length} skills included{k.installed ? ` · ${k.installed} installed` : ''}</span>
                      {k.installed >= k.skills.length ? (
                        <Pill><CheckCircle2 size={11} /> Installed</Pill>
                      ) : (
                        <Button size="sm" variant="inverted" icon={<Download size={12} />} loading={busy === k.key} onClick={() => install(k.key, 'toolkits')}>Install</Button>
                      )}
                    </div>
                  </Card>
                ))}
              </div>
            )}
            {filtered.length === 0 ? (
              tab === 'custom' && !term ? (
                <EmptyCard icon={<Wand2 size={17} />} title="No custom skills yet" description="Write a SKILL.md for how your team does something, or upload a skill folder — or teach Breno by recording your screen."
                  actions={<><LinkButton href="/skills/new" icon={<Plus size={14} />}>New skill</LinkButton><LinkButton href="/teach" variant="secondary">Teach Breno</LinkButton></>} />
              ) : <Card className="px-6 py-12 text-center text-sm text-secondary">No skills match.</Card>
            ) : grouped.map(([cat, list]) => (
              <section key={cat} className="mb-7">
                <div className="mb-3 flex items-center justify-between text-xs">
                  <span className="flex items-center gap-1.5 font-medium text-secondary"><Sparkles size={12} /> {cat}</span>
                  <span className="text-secondary">{list.length}</span>
                </div>
                <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
                  {list.map((e) => <SkillCard key={e.id} e={e} onOpen={() => openEntry(e)} onEnable={() => { setEnabling(e); setAgentPick(agents[0]?.id ?? ''); }} />)}
                </div>
              </section>
            ))}
          </>
        )}
      </PageContainer>

      <Modal open={!!open} onClose={() => setOpen(null)} title={open?.entry.name} description={open?.entry.description} width="max-w-[720px]"
        footer={open && (
          open.entry.custom && !open.entry.custom.approved_version && canReview ? <Button onClick={() => approve(open.entry.custom!)}>Approve</Button>
            : <Button onClick={() => { setEnabling(open.entry); setAgentPick(agents[0]?.id ?? ''); setOpen(null); }}>Enable for agent</Button>
        )}>
        {open && (open.body ? <Markdown>{open.body}</Markdown> : <p className="text-sm text-secondary">Loading…</p>)}
      </Modal>
      <Modal open={!!enabling} onClose={() => setEnabling(null)} title={`Enable ${enabling?.name ?? ''}`} description="The agent follows this skill when a request matches its name or description."
        footer={<><Button variant="ghost" onClick={() => setEnabling(null)}>Cancel</Button><Button onClick={enable} loading={busy === 'enable'} disabled={!agentPick}>Enable</Button></>}>
        {agents.length === 0 ? <p className="text-sm text-secondary">Create an agent first.</p> : (
          <Select ariaLabel="Agent" value={agentPick} onChange={setAgentPick} options={agents.map((a) => ({ value: a.id, label: `${a.avatar || ''} ${a.name}` }))} />
        )}
        {!canReview && <p className="mt-3 text-xs text-secondary">Only owners and admins can change agents; ask one if this doesn’t go through.</p>}
      </Modal>
    </DashboardLayout>
  );
}
