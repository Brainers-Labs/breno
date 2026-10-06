'use client';

import { useCallback, useEffect, useRef, useState } from 'react';
import { useParams } from 'next/navigation';
import Link from 'next/link';
import dynamic from 'next/dynamic';
import {
  Bell,
  Check,
  ChevronRight,
  Columns2,
  FolderPlus,
  Globe,
  Link2,
  Loader2,
  MoreHorizontal,
  Share2,
  Type,
  X,
} from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { CardNotebook } from '@/components/cards/card-notebook';
import { CardChat } from '@/components/cards/card-chat';
import { CardConnections } from '@/components/cards/card-connections';
import { CardQuiz } from '@/components/cards/card-quiz';
import { CardTour } from '@/components/cards/card-tour';
import { sourceLabel } from '@/lib/card-brief';

const CardGraph = dynamic(() => import('@/components/cards/card-graph'), {
  ssr: false,
  loading: () => (
    <div className="h-[420px] rounded-xl border border-hairline flex items-center justify-center text-secondary">
      <Loader2 size={22} className="animate-spin" />
    </div>
  ),
});

interface DocumentDetail {
  id: string;
  title: string;
  status: string;
  source_url?: string;
  thumbnail_url?: string;
  tags: string[];
  created_at: string;
  content_editable?: boolean;
  // Server's knowledge write rule for the caller (spaces.WriteRule).
  can_edit?: boolean;
  can_delete?: boolean;
}

type Tab = 'notebook' | 'chat' | 'quiz' | 'connections' | 'graph';

const TABS: { id: Tab; label: string }[] = [
  { id: 'notebook', label: 'Notebook' },
  { id: 'chat', label: 'Chat' },
  { id: 'quiz', label: 'Quiz' },
  { id: 'connections', label: 'Connections' },
  { id: 'graph', label: 'Graph' },
];

const FONT_SCALES = [90, 100, 110, 125, 150];

export default function CardDetailPage() {
  const params = useParams();
  const docId = params.id as string;

  const [doc, setDoc] = useState<DocumentDetail | null>(null);
  const [state, setState] = useState<'loading' | 'error' | 'ready'>('loading');
  const [tab, setTab] = useState<Tab>('notebook');
  const [copied, setCopied] = useState(false);
  const [fontMenuOpen, setFontMenuOpen] = useState(false);
  const [fontScale, setFontScale] = useState(100);
  const [tagInput, setTagInput] = useState('');
  const [addingTag, setAddingTag] = useState(false);
  const [splitView, setSplitView] = useState(false);
  const [shareMsg, setShareMsg] = useState('');
  const fontMenuRef = useRef<HTMLDivElement>(null);

  // "Add to collection" (item 1b) — a lightweight dropdown over the user's
  // own collections; removal from a collection happens from the Library
  // grid's filtered view instead, the same split tags already use (this page
  // edits, the grid displays/removes).
  const [collectionMenuOpen, setCollectionMenuOpen] = useState(false);
  const [collectionOptions, setCollectionOptions] = useState<{ id: string; name: string }[]>([]);
  const [addedToCollection, setAddedToCollection] = useState<string | null>(null);
  const collectionMenuRef = useRef<HTMLDivElement>(null);

  const load = useCallback(() => {
    fetch(`/api/documents/${docId}`)
      .then(r => r.json())
      .then(d => {
        if (d.success === false) { setState('error'); return; }
        setDoc(d.data);
        setState('ready');
      })
      .catch(() => setState('error'));
  }, [docId]);

  useEffect(() => { load(); }, [load]);

  // A freshly-added item's title/thumbnail/status only fill in once ingestion
  // finishes — without this, opening the item right after adding it left the
  // page stuck showing placeholder details until a manual refresh. Polling
  // stops the moment status leaves queued/processing, same pattern as the
  // Notebook tab's own analysis polling (card-notebook.tsx).
  useEffect(() => {
    if (!doc || doc.status === 'completed' || doc.status === 'failed') return;
    const interval = setInterval(load, 3000);
    return () => clearInterval(interval);
  }, [doc, load]);

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (fontMenuRef.current && !fontMenuRef.current.contains(e.target as Node)) setFontMenuOpen(false);
      if (collectionMenuRef.current && !collectionMenuRef.current.contains(e.target as Node)) setCollectionMenuOpen(false);
    };
    document.addEventListener('mousedown', onClick);
    return () => document.removeEventListener('mousedown', onClick);
  }, []);

  useEffect(() => {
    if (!collectionMenuOpen) return;
    fetch('/api/collections')
      .then(r => r.json())
      .then(d => setCollectionOptions(Array.isArray(d.data) ? d.data.map((c: { id: string; name: string }) => ({ id: c.id, name: c.name })) : []))
      .catch(() => setCollectionOptions([]));
  }, [collectionMenuOpen]);

  const addToCollection = async (collectionId: string, name: string) => {
    setCollectionMenuOpen(false);
    await fetch(`/api/collections/${collectionId}/documents`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ doc_id: docId }),
    });
    setAddedToCollection(name);
    setTimeout(() => setAddedToCollection(null), 2000);
  };

  const copyLink = () => {
    navigator.clipboard.writeText(window.location.href).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    });
  };

  // "Share" mints a public, no-login link (item 8) — distinct from "Copy
  // link", which just copies this authenticated page's own URL.
  const shareItem = async () => {
    setShareMsg('');
    const res = await fetch(`/api/documents/${docId}/share`, { method: 'POST' });
    const data = await res.json();
    if (data.success && data.data?.url) {
      await navigator.clipboard.writeText(data.data.url).then(() => setShareMsg('Link copied to clipboard'));
    } else {
      setShareMsg(data.error?.message || 'Could not create a share link.');
    }
    setTimeout(() => setShareMsg(''), 3000);
  };

  const addTag = async () => {
    const value = tagInput.trim();
    if (!value || !doc || doc.tags.includes(value)) { setTagInput(''); return; }
    setAddingTag(true);
    const nextTags = [...doc.tags, value];
    setDoc({ ...doc, tags: nextTags });
    setTagInput('');
    try {
      await fetch(`/api/documents/${docId}/tags`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ tags: nextTags }),
      });
    } finally {
      setAddingTag(false);
    }
  };

  const removeTag = async (tag: string) => {
    if (!doc) return;
    const nextTags = doc.tags.filter(t => t !== tag);
    setDoc({ ...doc, tags: nextTags });
    await fetch(`/api/documents/${docId}/tags`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ tags: nextTags }),
    });
  };

  if (state === 'loading') {
    return (
      <DashboardLayout title="Library">
        <div className="py-24 flex flex-col items-center gap-3 text-secondary">
          <Loader2 size={26} className="animate-spin" />
          <p className="text-sm">Loading item…</p>
        </div>
      </DashboardLayout>
    );
  }

  if (state === 'error' || !doc) {
    return (
      <DashboardLayout title="Library">
        <div className="py-24 flex flex-col items-center gap-2 text-center text-secondary">
          <p className="text-sm font-semibold text-primary">Item not found</p>
          <Link href="/library" className="text-sm underline underline-offset-4">Back to Library</Link>
        </div>
      </DashboardLayout>
    );
  }

  const src = sourceLabel(doc.source_url);
  // Older APIs omit can_edit; the server still enforces the rule either way.
  const canEdit = doc.can_edit !== false;

  return (
    <DashboardLayout title="Library">
      <CardTour />
      <div className={`mx-auto space-y-5 transition-all ${splitView ? 'max-w-6xl' : 'max-w-4xl'}`} style={{ fontSize: `${fontScale}%` }}>
        {/* Breadcrumb + header controls */}
        <div className="flex items-center justify-between gap-4">
          <nav className="flex items-center gap-1.5 text-xs text-secondary min-w-0">
            <Link href="/library" className="font-semibold hover:text-primary dark:hover:text-brand-white transition">Library</Link>
            <ChevronRight size={12} />
            <span className="truncate max-w-[40ch]" title={doc.title}>{doc.title}</span>
          </nav>
          <div className="flex items-center gap-1 shrink-0">
            <button aria-label="Notifications" className="hidden sm:flex h-8 w-8 items-center justify-center rounded-full text-secondary hover:bg-surface-subtle transition">
              <Bell size={15} />
            </button>
            <button aria-label="More" className="hidden sm:flex h-8 w-8 items-center justify-center rounded-full text-secondary hover:bg-surface-subtle transition">
              <MoreHorizontal size={15} />
            </button>
            <div className="relative" ref={fontMenuRef}>
              <button
                onClick={() => setFontMenuOpen(v => !v)}
                aria-label="Font size"
                data-tour="card-font-size"
                className="h-8 w-8 flex items-center justify-center rounded-full text-secondary hover:bg-surface-subtle transition"
              >
                <Type size={15} />
              </button>
              {fontMenuOpen && (
                <div className="absolute right-0 top-10 w-56 bg-surface border border-hairline rounded-xl shadow-lg p-3 z-modal">
                  <p className="text-xs font-semibold text-primary mb-1">Font Size</p>
                  <div className="flex items-center gap-2">
                    <button onClick={() => setFontScale(s => FONT_SCALES[Math.max(0, FONT_SCALES.indexOf(s) - 1)])} className="h-6 w-6 flex items-center justify-center rounded bg-surface-subtle text-primary">−</button>
                    <span className="text-xs font-semibold text-primary w-10 text-center">{fontScale}%</span>
                    <button onClick={() => setFontScale(s => FONT_SCALES[Math.min(FONT_SCALES.length - 1, FONT_SCALES.indexOf(s) + 1)])} className="h-6 w-6 flex items-center justify-center rounded bg-surface-subtle text-primary">+</button>
                  </div>
                  <p className="text-[11px] text-secondary mt-1.5">Adjust text size in Notebook, Chat & Graph.</p>
                </div>
              )}
            </div>
            {/* Split view assumes room for a docked chat panel alongside
                content — not meaningful on a narrow phone screen. */}
            {tab !== 'chat' && (
              <button
                onClick={() => setSplitView(v => !v)}
                aria-pressed={splitView}
                data-tour="card-split-view"
                className={`hidden sm:flex items-center gap-1.5 h-8 px-3 rounded-lg text-xs font-semibold transition ${
                  splitView
                    ? 'bg-surface-subtle text-primary'
                    : 'text-secondary hover:bg-surface-subtle border border-hairline'
                }`}
              >
                <Columns2 size={13} /> Split
              </button>
            )}
            {canEdit && <button
              onClick={shareItem}
              title="Create a public link — no login required to view"
              data-tour="card-share"
              className="flex items-center gap-1.5 h-9 px-2.5 sm:px-3.5 rounded-lg border border-hairline text-primary text-sm font-semibold hover:border-hairline-strong transition"
            >
              <Share2 size={14} /> <span className="hidden sm:inline">Share</span>
            </button>}
            <button
              onClick={copyLink}
              data-tour="card-copy-link"
              className="flex items-center gap-1.5 h-9 px-2.5 sm:px-3.5 rounded-lg bg-brand-forest dark:bg-brand-white text-brand-white dark:text-primary text-sm font-semibold hover:opacity-90 transition"
            >
              {copied ? <Check size={14} /> : <Link2 size={14} />} <span className="hidden sm:inline">{copied ? 'Copied' : 'Copy link'}</span>
            </button>
          </div>
        </div>
        {shareMsg && <p className="text-xs font-medium text-secondary text-right -mt-3">{shareMsg}</p>}

        {/* Card header */}
        <div className="flex gap-4 items-start">
          {doc.thumbnail_url && (
            // eslint-disable-next-line @next/next/no-img-element
            <img
              src={doc.thumbnail_url}
              alt=""
              className="h-20 w-32 rounded-lg object-cover bg-surface-subtle shrink-0"
              onError={e => { (e.currentTarget as HTMLImageElement).style.display = 'none'; }}
            />
          )}
          <div className="min-w-0 flex-1 space-y-2">
            <h1 className="text-xl font-bold text-primary leading-snug">{doc.title}</h1>
            {src && (
              <span className="inline-flex items-center gap-1.5 text-[11px] font-bold tracking-wider text-secondary">
                <Globe size={12} /> {src}
              </span>
            )}
            <div className="flex flex-wrap items-center gap-1.5" data-tour="card-tags">
              {doc.tags.map(t => (
                <span key={t} className="group inline-flex items-center gap-1 px-2 py-0.5 rounded-md border border-hairline text-[11px] font-semibold text-primary">
                  {t}
                  {canEdit && (
                    <button onClick={() => removeTag(t)} aria-label={`Remove ${t}`} className="opacity-0 group-hover:opacity-100 transition">
                      <X size={10} />
                    </button>
                  )}
                </span>
              ))}
              {canEdit ? <form onSubmit={(e) => { e.preventDefault(); addTag(); }} className="inline-flex items-center">
                <input
                  value={tagInput}
                  onChange={(e) => setTagInput(e.target.value)}
                  placeholder="+ tag"
                  disabled={addingTag}
                  className="w-16 focus:w-24 transition-all bg-transparent text-[11px] font-semibold text-secondary placeholder:text-secondary outline-none border-b border-transparent focus:border-hairline-strong"
                />
              </form> : (
                <span className="text-[11px] text-secondary" title="Only this space's owners and contributors, or workspace admins, can change it">View only</span>
              )}
              <div className="relative" ref={collectionMenuRef}>
                <button
                  onClick={() => setCollectionMenuOpen(v => !v)}
                  className="inline-flex items-center gap-1 px-2 py-0.5 rounded-md border border-dashed border-hairline text-[11px] font-semibold text-secondary hover:border-hairline-strong hover:text-primary dark:hover:text-brand-white transition"
                >
                  <FolderPlus size={11} /> {addedToCollection ? `Added to ${addedToCollection}` : 'Add to collection'}
                </button>
                {collectionMenuOpen && (
                  <div className="absolute left-0 top-7 w-48 bg-surface border border-hairline rounded-xl shadow-lg py-1.5 z-modal">
                    {collectionOptions.length === 0 ? (
                      <p className="px-3 py-2 text-xs text-secondary">No collections yet — create one from the Library page.</p>
                    ) : (
                      collectionOptions.map(c => (
                        <button
                          key={c.id}
                          onClick={() => addToCollection(c.id, c.name)}
                          className="block w-full text-left px-3 py-1.5 text-xs font-semibold text-primary hover:bg-surface-subtle truncate"
                        >
                          {c.name}
                        </button>
                      ))
                    )}
                  </div>
                )}
              </div>
            </div>
          </div>
        </div>

        {/* Tab bar */}
        <div className="flex items-center gap-1 border-b border-hairline overflow-x-auto">
          {TABS.map(({ id, label }) => (
            <button
              key={id}
              onClick={() => { setTab(id); if (id === 'chat') setSplitView(false); }}
              data-tour={`card-tab-${id}`}
              className={`relative px-3 py-2.5 text-sm font-semibold whitespace-nowrap transition ${
                tab === id ? 'text-primary' : 'text-secondary hover:text-primary dark:hover:text-secondary'
              }`}
            >
              {label}
              {tab === id && <span className="absolute left-0 right-0 -bottom-px h-0.5 bg-brand-forest dark:bg-brand-white" />}
            </button>
          ))}
        </div>

        {/* Tab content — Split mode docks a live Chat panel alongside whatever tab is open */}
        <div className={splitView ? 'grid grid-cols-1 lg:grid-cols-[1fr_380px] gap-5 items-start' : ''}>
          <div>
            {tab === 'notebook' && <CardNotebook docId={docId} contentEditable={!!doc.content_editable && canEdit} />}
            {tab === 'chat' && <CardChat docId={docId} />}
            {tab === 'quiz' && <CardQuiz docId={docId} />}
            {tab === 'connections' && <CardConnections docId={docId} canEdit={canEdit} />}
            {tab === 'graph' && <CardGraph docId={docId} docTitle={doc.title} />}
          </div>
          {splitView && (
            <div className="space-y-2">
              <div className="flex items-center justify-between px-1">
                <span className="text-xs font-bold uppercase tracking-wider text-secondary">Chat</span>
                <button
                  onClick={() => setSplitView(false)}
                  aria-label="Hide panel"
                  className="text-secondary hover:text-primary dark:hover:text-brand-white transition"
                >
                  <X size={14} />
                </button>
              </div>
              <CardChat docId={docId} />
            </div>
          )}
        </div>
      </div>
    </DashboardLayout>
  );
}
