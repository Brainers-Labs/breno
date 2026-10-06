'use client';

import Link from 'next/link';
import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  ChevronDown, CloudUpload, Download, FileText, Globe, Link2, Plus, Search, StickyNote, Type, Video,
} from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, Chip, Field, HelpButton, Modal, Notice, PageContainer, PageHeader, Pill, SkeletonRows, inputClass,
} from '@/components/page/primitives';
import { HowItWorksModal, MockLine, MockPill, MockWindow, useHowItWorks } from '@/components/page/how-it-works';
import { cn } from '@/lib/utils';

interface Doc {
  id: string;
  title: string;
  status: string;
  summary?: string;
  source_url?: string;
  created_at: string;
  word_count?: number;
  tags?: string[];
  sensitivity?: string;
}

type Kind = 'file' | 'link' | 'note';
const kindOf = (d: Doc): Kind => (d.source_url ? 'link' : /\.md$/i.test(d.title) || d.title.startsWith('# ') ? 'note' : 'file');
const KIND_ICON = { file: FileText, link: Globe, note: StickyNote };

const STEPS = [
  {
    title: 'Everything you add lands in one place',
    body: 'Upload documents and images, paste a link, or type a note straight in. It all lands in one knowledge base that belongs to you — searchable, cited, and exportable whenever you want it.',
    art: (
      <div className="flex gap-3">
        {[[FileText, 'Policy.pdf'], [Globe, 'help.site.com'], [StickyNote, 'Pricing note']].map(([Icon, t]) => {
          const I = Icon as typeof FileText;
          return <MockWindow key={t as string} label={t as string} className="w-[150px]"><I size={18} className="text-secondary" /><div className="mt-2 space-y-1"><MockLine /><MockLine w="w-2/3" /></div></MockWindow>;
        })}
      </div>
    ),
  },
  {
    title: 'Breno reads it for you',
    body: 'Each source is read, split into passages and connected to the people, projects and decisions it mentions — with where every fact came from.',
    art: <MockWindow label="Processing" className="w-[320px]"><p className="text-[11px] text-primary">Policy.pdf · 42 passages</p><div className="mt-2 flex gap-1.5"><MockPill>3 people</MockPill><MockPill>2 decisions</MockPill></div></MockWindow>,
  },
  {
    title: 'A question finds the closest passages',
    body: 'Your question is matched against every passage by meaning rather than by exact words. A question about time off still finds the holiday policy, and only the closest handful come back.',
    art: <MockWindow label="“How many days off do I get?”" className="w-[320px]"><p className="text-[11px] text-primary">Holiday policy · §2</p><div className="mt-1.5"><MockLine /></div></MockWindow>,
  },
  {
    title: 'Answers come with their sources',
    body: 'Every answer cites the passages it used, so anyone can check it. When sources disagree, Breno says so instead of guessing.',
    art: <MockWindow label="Answer" className="w-[320px]"><div className="space-y-1.5"><MockLine strong /><MockLine /></div><div className="mt-2 flex gap-1"><MockPill>[1] Holiday policy</MockPill><MockPill>[2] Handbook</MockPill></div></MockWindow>,
  },
  {
    title: 'You decide who sees what',
    body: 'Put sensitive material in a space or give it a sensitivity label: people and connected AI tools only get answers from what they’re allowed to read.',
    art: <MockWindow label="Contract.pdf" className="w-[300px]"><MockPill>Confidential · Legal space</MockPill></MockWindow>,
  },
];

export default function KnowledgePage() {
  const how = useHowItWorks('knowledge');
  const [docs, setDocs] = useState<Doc[] | null>(null);
  const [filter, setFilter] = useState<'all' | Kind>('all');
  const [q, setQ] = useState('');
  const [menu, setMenu] = useState(false);
  const [dialog, setDialog] = useState<'link' | 'text' | null>(null);
  const [link, setLink] = useState('');
  const [depth, setDepth] = useState('detailed');
  const [title, setTitle] = useState('');
  const [text, setText] = useState('');
  const [busy, setBusy] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [msg, setMsg] = useState<{ kind: 'success' | 'error'; text: string } | null>(null);
  const picker = useRef<HTMLInputElement>(null);
  const menuRef = useRef<HTMLDivElement>(null);

  const load = useCallback(() => {
    fetch('/api/documents/cards?limit=200').then((r) => r.json()).then((d) => setDocs(Array.isArray(d.data) ? d.data : [])).catch(() => setDocs([]));
  }, []);
  useEffect(() => {
    load();
    const onChange = () => load();
    window.addEventListener('cards-changed', onChange);
    const onClick = (e: MouseEvent) => { if (menuRef.current && !menuRef.current.contains(e.target as Node)) setMenu(false); };
    document.addEventListener('mousedown', onClick);
    return () => { window.removeEventListener('cards-changed', onChange); document.removeEventListener('mousedown', onClick); };
  }, [load]);

  // Poll while sources are still being read.
  useEffect(() => {
    if (!docs?.some((d) => d.status === 'processing' || d.status === 'pending')) return;
    const h = setTimeout(load, 4000);
    return () => clearTimeout(h);
  }, [docs, load]);

  const upload = async (files: FileList | File[]) => {
    const list = Array.from(files);
    if (!list.length) return;
    setBusy(true);
    setMsg(null);
    let ok = 0;
    let dup = 0;
    let lastError = '';
    for (const f of list) {
      const form = new FormData();
      form.append('file', f);
      const res = await fetch('/api/documents/upload', { method: 'POST', body: form });
      const d = await res.json().catch(() => ({}));
      if (res.ok && d.success !== false) {
        // The same bytes are already in this workspace: nothing new was added.
        if (d.data?.duplicate) dup++;
        else ok++;
      } else lastError = d.error?.message || `Couldn’t upload ${f.name}`;
    }
    setBusy(false);
    const parts: string[] = [];
    if (ok) parts.push(`${ok} file${ok === 1 ? '' : 's'} added. Breno is reading ${ok === 1 ? 'it' : 'them'} now.`);
    if (dup) parts.push(dup === 1 && list.length === 1 ? 'Already in your knowledge.' : `${dup} already in your knowledge.`);
    setMsg(lastError ? { kind: 'error', text: `${ok + dup} uploaded. ${lastError}` } : { kind: 'success', text: parts.join(' ') });
    window.dispatchEvent(new Event('breno:wallet-changed'));
    load();
  };

  const addLink = async () => {
    setBusy(true);
    const res = await fetch('/api/documents/capture', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ url: link.trim(), depth }) });
    const d = await res.json().catch(() => ({}));
    setBusy(false);
    if (!res.ok || !d.data?.status) return setMsg({ kind: 'error', text: d.error?.message || 'Couldn’t add that link' });
    setDialog(null);
    setLink('');
    setMsg({ kind: 'success', text: 'Link added. Breno is reading the page now.' });
    load();
  };

  const addText = async () => {
    const t = title.trim() || 'Untitled note';
    const blob = new Blob([`# ${t}\n\n${text.trim()}`], { type: 'text/markdown' });
    await upload([new File([blob], `${t}.md`, { type: 'text/markdown' })]);
    setDialog(null);
    setTitle('');
    setText('');
  };

  const term = q.trim().toLowerCase();
  const shown = (docs ?? []).filter((d) => (filter === 'all' || kindOf(d) === filter) && (!term || d.title.toLowerCase().includes(term) || (d.summary ?? '').toLowerCase().includes(term)));
  const counts = { file: 0, link: 0, note: 0 } as Record<Kind, number>;
  (docs ?? []).forEach((d) => counts[kindOf(d)]++);

  const menuItems: { label: string; icon: typeof CloudUpload; act: () => void; href?: string }[] = [
    { label: 'Upload files', icon: CloudUpload, act: () => picker.current?.click() },
    { label: 'Add link', icon: Link2, act: () => setDialog('link') },
    { label: 'Add text', icon: Type, act: () => setDialog('text') },
    { label: 'Meeting', icon: Video, act: () => {}, href: '/meetings' },
  ];

  return (
    <DashboardLayout title="Knowledge" bare>
      <div
        className="min-h-full"
        onDragOver={(e) => { e.preventDefault(); setDragging(true); }}
        onDragLeave={(e) => { if (e.currentTarget === e.target) setDragging(false); }}
        onDrop={(e) => { e.preventDefault(); setDragging(false); upload(e.dataTransfer.files); }}
      >
        {dragging && (
          <div className="pointer-events-none fixed inset-0 z-modal flex items-center justify-center bg-brand-deep/20">
            <div className="rounded-[16px] border-2 border-dashed border-action-primary bg-surface px-10 py-8 text-center"><CloudUpload className="mx-auto" /><p className="mt-2 text-sm font-semibold text-primary">Drop to add to knowledge</p></div>
          </div>
        )}
        <PageContainer width="wide">
          <input ref={picker} type="file" multiple hidden onChange={(e) => e.target.files && upload(e.target.files)} />
          <PageHeader
            title="Knowledge"
            description="Everything you’ve captured, in one place. Your knowledge stays with you."
            actions={
              <>
                <div ref={menuRef} className="relative">
                  <Button icon={<Plus size={15} />} loading={busy} onClick={() => setMenu((v) => !v)} aria-expanded={menu}>
                    Add to knowledge <ChevronDown size={14} />
                  </Button>
                  {menu && (
                    <div className="absolute right-0 top-11 z-modal w-52 rounded-xl border border-hairline bg-surface p-1.5 shadow-elevated" role="menu">
                      {menuItems.map((m) => {
                        const I = m.icon;
                        const cls = 'flex w-full items-center gap-2.5 rounded-lg px-2.5 py-2 text-[13px] text-primary hover:bg-surface-subtle';
                        return m.href ? (
                          <Link key={m.label} href={m.href} className={cls} role="menuitem"><I size={14} /> {m.label}</Link>
                        ) : (
                          <button key={m.label} type="button" className={cls} role="menuitem" onClick={() => { setMenu(false); m.act(); }}><I size={14} /> {m.label}</button>
                        );
                      })}
                      <div className="my-1 border-t border-hairline" />
                      <Link href="/export" className="flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-[13px] text-primary hover:bg-surface-subtle"><Download size={14} /> Import or export</Link>
                    </div>
                  )}
                </div>
                <HelpButton onClick={how.show} />
              </>
            }
          />
          {msg && <Notice kind={msg.kind} className="mb-4">{msg.text}</Notice>}

          {docs === null ? <SkeletonRows rows={3} /> : docs.length === 0 ? (
            <Card className="flex flex-col items-center px-6 py-14 text-center">
              <span className="flex h-11 w-11 items-center justify-center rounded-full border border-hairline bg-surface-subtle text-primary"><CloudUpload size={18} /></span>
              <p className="mt-4 text-sm font-semibold text-primary">Nothing here yet</p>
              <p className="mt-1.5 max-w-[400px] text-[13px] leading-relaxed text-secondary">Add the documents, images, links and notes you rely on. Breno keeps them, answers from them with citations, and lets you take them anywhere.</p>
              <div className="mt-5 flex flex-wrap justify-center gap-2">
                <Button icon={<CloudUpload size={14} />} onClick={() => picker.current?.click()}>Upload files</Button>
                <Button variant="secondary" icon={<Link2 size={14} />} onClick={() => setDialog('link')}>Add link</Button>
                <Button variant="secondary" icon={<Type size={14} />} onClick={() => setDialog('text')}>Add text</Button>
              </div>
              <p className="mt-4 text-xs text-secondary">You can also drag and drop files anywhere on this page.</p>
            </Card>
          ) : (
            <>
              <div className="mb-4 flex flex-wrap items-center gap-2">
                <div className="relative w-full max-w-[300px]">
                  <Search size={14} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-secondary" />
                  <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search knowledge" aria-label="Search knowledge" className={cn(inputClass, 'h-9 rounded-full pl-8')} />
                </div>
                <Chip active={filter === 'all'} count={docs.length} onClick={() => setFilter('all')}>All</Chip>
                <Chip active={filter === 'file'} count={counts.file} onClick={() => setFilter('file')}>Files</Chip>
                <Chip active={filter === 'link'} count={counts.link} onClick={() => setFilter('link')}>Links</Chip>
                <Chip active={filter === 'note'} count={counts.note} onClick={() => setFilter('note')}>Notes</Chip>
                <Link href="/meetings" className="ml-auto text-xs font-semibold text-primary hover:underline">Meetings ›</Link>
              </div>
              <Card className="divide-y divide-hairline">
                {shown.map((d) => {
                  const I = KIND_ICON[kindOf(d)];
                  return (
                    <Link key={d.id} href={`/library/${d.id}`} className="flex items-center gap-3 px-4 py-3 hover:bg-surface-subtle">
                      <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px] bg-surface-subtle text-primary"><I size={15} /></span>
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-sm font-medium text-primary">{d.title.replace(/\.md$/i, '')}</span>
                        <span className="block truncate text-xs text-secondary">{d.summary || d.source_url || (d.word_count ? `${d.word_count.toLocaleString()} words` : '')}</span>
                      </span>
                      {d.sensitivity && d.sensitivity !== 'internal' && <Pill>{d.sensitivity}</Pill>}
                      {(d.status === 'processing' || d.status === 'pending') && <Pill>… Reading</Pill>}
                      {d.status === 'failed' && <Pill>! Failed</Pill>}
                      <span className="w-24 shrink-0 text-right text-xs text-secondary">{new Date(d.created_at).toLocaleDateString()}</span>
                    </Link>
                  );
                })}
                {shown.length === 0 && <p className="px-4 py-10 text-center text-sm text-secondary">Nothing matches.</p>}
              </Card>
            </>
          )}
        </PageContainer>
      </div>

      <Modal open={dialog === 'link'} onClose={() => setDialog(null)} title="Add link" description="Breno reads the page and adds it to your knowledge."
        footer={<><Button variant="ghost" onClick={() => setDialog(null)}>Cancel</Button><Button onClick={addLink} loading={busy} disabled={!link.trim()}>Add link</Button></>}>
        <div className="space-y-4">
          <Field label="URL"><input value={link} onChange={(e) => setLink(e.target.value)} placeholder="https://…" className={inputClass} autoFocus /></Field>
          <Field label="How much to keep">
            <div className="flex flex-wrap gap-2">
              {[['concise', 'Concise summary'], ['detailed', 'Detailed summary'], ['full-notes', 'Full text']].map(([v, l]) => (
                <Chip key={v} active={depth === v} onClick={() => setDepth(v)}>{l}</Chip>
              ))}
            </div>
          </Field>
        </div>
      </Modal>
      <Modal open={dialog === 'text'} onClose={() => setDialog(null)} title="Add text" description="Type or paste anything worth keeping."
        footer={<><Button variant="ghost" onClick={() => setDialog(null)}>Cancel</Button><Button onClick={addText} loading={busy} disabled={!text.trim()}>Add to knowledge</Button></>}>
        <div className="space-y-4">
          <Field label="Title"><input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="e.g. Refund policy" className={inputClass} /></Field>
          <Field label="Text"><textarea value={text} onChange={(e) => setText(e.target.value)} rows={10} className={inputClass} /></Field>
        </div>
      </Modal>
      <HowItWorksModal open={how.open} onClose={how.close} title="How the knowledge base works" subtitle="Your documents, turned into answers." steps={STEPS} />
    </DashboardLayout>
  );
}
