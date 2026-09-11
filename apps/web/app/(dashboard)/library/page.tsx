'use client';

import { Suspense, useCallback, useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Loader2, Plus, FileWarning, Globe, Link2, PenLine, BookOpen, FileText, LayoutGrid, List, ArrowUpDown, Clock, X } from 'lucide-react';
import { splitBrief, bodyLines, sourceLabel } from '@/lib/card-brief';
import { CollectionsBar } from '@/components/library/collections-bar';
import { SensitivityPill } from '@/components/sensitivity-pill';
import { CommitmentBriefing } from '@/components/commitments/commitment-briefing';
import { BridgeConfirmModal } from '@/components/bridge/bridge-confirm-modal';

interface Card {
  id: string;
  title: string;
  status: string;
  summary?: string;
  source_url?: string;
  thumbnail_url?: string;
  created_at: string;
  updated_at?: string;
  word_count?: number;
  connection_count?: number;
  tags?: string[];
  sensitivity?: string;
}

type ViewMode = 'grid' | 'list';
type SortKey = 'created' | 'updated' | 'connections' | 'title';

const VIEW_KEY = 'breno-library-view';
const SORT_KEY = 'breno-library-sort';

const SORT_OPTIONS: { value: SortKey; label: string }[] = [
  { value: 'created', label: 'Date created' },
  { value: 'updated', label: 'Last updated' },
  { value: 'connections', label: 'Most connected' },
  { value: 'title', label: 'Title A–Z' },
];

// A rough, honest estimate — real reading speed varies, but ~200wpm is the
// standard rule of thumb — rather than pretending to more precision than a
// word count can give.
function readTime(words?: number): string {
  if (!words || words <= 0) return '';
  const minutes = Math.max(1, Math.round(words / 200));
  return `${minutes} min read`;
}

// The first tile of the most-recent group — one click into each quick-add
// path, matching the reference's "Add Link / Write Note / Wikipedia / PDF"
// quadrant. Each opens the Add Content modal pre-selecting that content type.
const QUICK_ADD: { label: string; type?: string; icon: typeof Link2 }[] = [
  { label: 'Add link', icon: Link2 },
  { label: 'Write note', type: 'note', icon: PenLine },
  { label: 'Wikipedia', type: 'wikipedia', icon: BookOpen },
  { label: 'PDF', type: 'pdf', icon: FileText },
];

function openAddContent(type?: string) {
  window.dispatchEvent(new CustomEvent('open-add-content', { detail: { type } }));
}

function dayLabel(iso: string): string {
  const d = new Date(iso);
  const today = new Date();
  const yesterday = new Date(today);
  yesterday.setDate(today.getDate() - 1);
  const same = (a: Date, b: Date) => a.toDateString() === b.toDateString();
  if (same(d, today)) return 'Today';
  if (same(d, yesterday)) return 'Yesterday';
  return d.toLocaleDateString(undefined, { month: 'long', day: 'numeric' });
}

// useSearchParams() requires a Suspense boundary during static prerender —
// this used to be silently satisfied by the app's root loading.tsx (now
// removed since it was causing a full-screen splash on every navigation).
export default function CardsPage() {
  return (
    <Suspense fallback={null}>
      <CardsPageInner />
    </Suspense>
  );
}

function CardsPageInner() {
  const [cards, setCards] = useState<Card[]>([]);
  const [state, setState] = useState<'loading' | 'error' | 'ready'>('loading');
  const [view, setView] = useState<ViewMode>('grid');
  const [sortKey, setSortKey] = useState<SortKey>('created');
  const [sortMenuOpen, setSortMenuOpen] = useState(false);
  const sortMenuRef = useRef<HTMLDivElement>(null);
  const [showBridgeModal, setShowBridgeModal] = useState(false);
  const searchParams = useSearchParams();
  const query = (searchParams.get('q') ?? '').trim().toLowerCase();

  // Collections (item 1b): selecting one filters the grid down to just its
  // documents, fetched as an id set the same way the search filter narrows
  // the grid client-side.
  const [activeCollection, setActiveCollection] = useState<string | null>(null);
  const [collectionDocIDs, setCollectionDocIDs] = useState<Set<string> | null>(null);

  useEffect(() => {
    if (!activeCollection) { setCollectionDocIDs(null); return; }
    fetch(`/api/collections/${activeCollection}/documents`)
      .then(r => r.json())
      .then(d => setCollectionDocIDs(new Set(Array.isArray(d.data) ? d.data : [])))
      .catch(() => setCollectionDocIDs(new Set()));
  }, [activeCollection]);

  const removeFromActiveCollection = async (docId: string) => {
    if (!activeCollection) return;
    setCollectionDocIDs(prev => {
      if (!prev) return prev;
      const next = new Set(prev);
      next.delete(docId);
      return next;
    });
    await fetch(`/api/collections/${activeCollection}/documents/${docId}`, { method: 'DELETE' });
  };

  // Bulk AI actions (item 10): summarize/tag/connect up to MAX_BULK_SELECT
  // items at once, mirroring the backend's own 100-item cap
  // (apps/api/internal/interfaces/http/processing_handler.go).
  const MAX_BULK_SELECT = 100;
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [bulkRunning, setBulkRunning] = useState(false);
  const [bulkMsg, setBulkMsg] = useState('');

  const toggleSelected = (id: string) => {
    setSelected(prev => {
      const next = new Set(prev);
      if (next.has(id)) {
        next.delete(id);
      } else if (next.size < MAX_BULK_SELECT) {
        next.add(id);
      }
      return next;
    });
  };
  const clearSelection = () => setSelected(new Set());

  const runBulkAction = async (action: 'summarize' | 'tag' | 'connect') => {
    if (selected.size === 0 || bulkRunning) return;
    setBulkRunning(true);
    setBulkMsg('');
    try {
      const res = await fetch('/api/documents/bulk-action', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ids: Array.from(selected), action }),
      });
      const data = await res.json();
      if (!res.ok) {
        setBulkMsg(data.error?.message || 'Could not run that action.');
        return;
      }
      const queued = Array.isArray(data.data) ? data.data.filter((r: { status: string }) => r.status === 'queued').length : 0;
      setBulkMsg(`${queued} of ${selected.size} queued.`);
      clearSelection();
      setTimeout(load, 1500); // let queued jobs start before the next poll picks them up
    } finally {
      setBulkRunning(false);
    }
  };

  useEffect(() => {
    const storedView = localStorage.getItem(VIEW_KEY);
    if (storedView === 'grid' || storedView === 'list') setView(storedView);
    const storedSort = localStorage.getItem(SORT_KEY);
    if (storedSort === 'created' || storedSort === 'updated' || storedSort === 'connections' || storedSort === 'title') {
      setSortKey(storedSort);
    }
  }, []);

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (sortMenuRef.current && !sortMenuRef.current.contains(e.target as Node)) setSortMenuOpen(false);
    };
    document.addEventListener('mousedown', onClick);
    return () => document.removeEventListener('mousedown', onClick);
  }, []);

  const updateView = (v: ViewMode) => { setView(v); localStorage.setItem(VIEW_KEY, v); };
  const updateSort = (s: SortKey) => { setSortKey(s); localStorage.setItem(SORT_KEY, s); setSortMenuOpen(false); };

  const load = useCallback(() => {
    fetch('/api/documents/cards?limit=60')
      .then(r => r.json())
      .then(d => {
        if (d.success === false) { setState('error'); return; }
        setCards(Array.isArray(d.data) ? d.data : []);
        setState('ready');
      })
      .catch(() => setState('error'));
  }, []);

  useEffect(() => { load(); }, [load]);

  useEffect(() => {
    window.addEventListener('cards-changed', load);
    return () => window.removeEventListener('cards-changed', load);
  }, [load]);

  // A just-added item shows "Still being read…" with no title/thumbnail/
  // summary until its ingestion job finishes — previously that only ever
  // updated on a manual page refresh. Poll while anything in the grid is
  // still queued/processing, and stop the moment nothing is.
  useEffect(() => {
    const stillProcessing = cards.some(c => c.status !== 'completed' && c.status !== 'failed');
    if (!stillProcessing) return;
    const interval = setInterval(load, 3000);
    return () => clearInterval(interval);
  }, [cards, load]);

  // The top bar's search box filters here client-side; a real search-backed
  // pass can replace this once the personal edition needs it (large libraries).
  const collectionFiltered = collectionDocIDs ? cards.filter(c => collectionDocIDs.has(c.id)) : cards;
  const visibleCards = query
    ? collectionFiltered.filter(c => {
        const haystack = `${c.title} ${c.summary ?? ''} ${(c.tags ?? []).join(' ')}`.toLowerCase();
        return haystack.includes(query);
      })
    : collectionFiltered;

  const sortedCards = [...visibleCards].sort((a, b) => {
    switch (sortKey) {
      case 'updated':
        return new Date(b.updated_at ?? b.created_at).getTime() - new Date(a.updated_at ?? a.created_at).getTime();
      case 'connections':
        return (b.connection_count ?? 0) - (a.connection_count ?? 0);
      case 'title':
        return a.title.localeCompare(b.title);
      case 'created':
      default:
        return new Date(b.created_at).getTime() - new Date(a.created_at).getTime();
    }
  });

  // Day-grouping is the default "newest first" timeline reading; any other
  // sort axis is a deliberate reordering, so it gets a flat list instead —
  // grouping by day would fight a sort the user just asked for.
  const groupByDay = sortKey === 'created' && !query;
  const groups = groupByDay
    ? sortedCards.reduce<Record<string, Card[]>>((acc, c) => {
        const k = dayLabel(c.created_at);
        (acc[k] ||= []).push(c);
        return acc;
      }, {})
    : { '': sortedCards };
  const groupEntries = Object.entries(groups);

  return (
    <DashboardLayout title="Library">
      <div className="max-w-6xl mx-auto space-y-8">
        <div className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight text-ink-1000 dark:text-paper-0">Library</h2>
            <p className="text-sm text-ink-500 mt-1">Everything you have saved, newest first.</p>
          </div>
          <div className="flex items-center gap-2">
            <div className="relative" ref={sortMenuRef}>
              <button
                onClick={() => setSortMenuOpen(v => !v)}
                className="flex items-center gap-1.5 h-9 px-3 rounded-lg border border-ink-150 dark:border-ink-700 text-xs font-semibold text-ink-700 dark:text-ink-150 hover:border-ink-500 transition"
              >
                <ArrowUpDown size={13} /> <span className="hidden sm:inline">{SORT_OPTIONS.find(o => o.value === sortKey)?.label}</span>
              </button>
              {sortMenuOpen && (
                <div className="absolute right-0 top-10 w-44 bg-paper-0 dark:bg-ink-900 border border-ink-150 dark:border-ink-700 rounded-xl shadow-lg py-1.5 z-modal">
                  {SORT_OPTIONS.map(opt => (
                    <button
                      key={opt.value}
                      onClick={() => updateSort(opt.value)}
                      className={`block w-full text-left px-3.5 py-2 text-xs font-semibold transition ${
                        sortKey === opt.value ? 'text-ink-1000 dark:text-paper-0' : 'text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700'
                      }`}
                    >
                      {opt.label}
                    </button>
                  ))}
                </div>
              )}
            </div>
            <div className="flex items-center rounded-lg border border-ink-150 dark:border-ink-700 overflow-hidden">
              <button
                onClick={() => updateView('grid')}
                aria-label="Grid view"
                aria-pressed={view === 'grid'}
                className={`h-9 w-9 flex items-center justify-center transition ${view === 'grid' ? 'bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0' : 'text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700'}`}
              >
                <LayoutGrid size={14} />
              </button>
              <button
                onClick={() => updateView('list')}
                aria-label="List view"
                aria-pressed={view === 'list'}
                className={`h-9 w-9 flex items-center justify-center border-l border-ink-150 dark:border-ink-700 transition ${view === 'list' ? 'bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0' : 'text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700'}`}
              >
                <List size={14} />
              </button>
            </div>
            {/* Hidden on mobile: MobileBottomNav already has a floating
                add-content action, so this would be a redundant second one. */}
            <button
              onClick={() => openAddContent()}
              className="hidden sm:flex items-center gap-2 px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-semibold hover:opacity-90 transition"
            >
              <Plus size={16} /> Add
            </button>
          </div>
        </div>

        <CollectionsBar activeId={activeCollection} onSelect={setActiveCollection} />

        <div className="mt-4 flex flex-col gap-3">
          <CommitmentBriefing horizon="24h" />
          {showBridgeModal ? (
            <div className="relative">
              <BridgeConfirmModal
                content="Discussing Acme deal and deliverables tomorrow"
                onClose={() => setShowBridgeModal(false)}
              />
            </div>
          ) : (
            <div className="flex justify-end">
              <button
                type="button"
                onClick={() => setShowBridgeModal(true)}
                className="text-xs text-slate-500 hover:text-slate-800 dark:hover:text-slate-200 underline transition"
              >
                Test Context Bridge (Personal ↔ Work)
              </button>
            </div>
          )}
        </div>

        {state === 'loading' && (
          <div className="py-20 flex flex-col items-center gap-3 text-ink-500">
            <Loader2 size={28} className="animate-spin" />
            <p className="text-sm">Loading your library…</p>
          </div>
        )}

        {state === 'error' && (
          <div className="py-20 flex flex-col items-center gap-3 text-ink-500">
            <FileWarning size={30} />
            <p className="text-sm">Could not load your library.</p>
            <button onClick={load} className="text-sm font-semibold underline underline-offset-4 text-ink-1000 dark:text-paper-0">
              Try again
            </button>
          </div>
        )}

        {state === 'ready' && cards.length === 0 && (
          <div className="py-24 flex flex-col items-center gap-3 text-center">
            <p className="text-lg font-semibold text-ink-1000 dark:text-paper-0">Your library is empty</p>
            <p className="text-sm text-ink-500 max-w-sm">
              Save a link, a video, a podcast or a document and it joins your library — summarised, with its sources.
            </p>
            <button onClick={() => openAddContent()} className="mt-2 flex items-center gap-2 px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-semibold">
              <Plus size={16} /> Save your first thing
            </button>
          </div>
        )}

        {state === 'ready' && cards.length > 0 && visibleCards.length === 0 && (
          <div className="py-24 flex flex-col items-center gap-3 text-center">
            <p className="text-lg font-semibold text-ink-1000 dark:text-paper-0">Nothing matches &ldquo;{searchParams.get('q')}&rdquo;</p>
            <p className="text-sm text-ink-500 max-w-sm">Try a different word, or check the title, summary and tags on your items.</p>
          </div>
        )}

        {state === 'ready' && groupEntries.map(([day, items], groupIdx) => (
          <section key={day || 'all'} className="space-y-4">
            {groupByDay && <h3 className="text-xs font-bold uppercase tracking-widest text-ink-500">{day}</h3>}
            <div className={view === 'grid' ? 'grid gap-5 sm:grid-cols-2 lg:grid-cols-3' : 'flex flex-col gap-3'}>
              {groupIdx === 0 && !query && !activeCollection && view === 'grid' && (
                <div className="grid grid-cols-2 rounded-xl border border-ink-150 dark:border-ink-700 overflow-hidden">
                  {QUICK_ADD.map(({ label, type, icon: Icon }) => (
                    <button
                      key={label}
                      onClick={() => openAddContent(type)}
                      className="group flex flex-col items-center justify-center gap-2 py-6 bg-paper-0 dark:bg-ink-900 hover:bg-ink-075 dark:hover:bg-ink-700 transition border-ink-150 dark:border-ink-700 [&:nth-child(odd)]:border-r [&:nth-child(-n+2)]:border-b"
                    >
                      <Icon size={18} className="text-ink-500 group-hover:text-ink-1000 dark:group-hover:text-paper-0 transition" />
                      <span className="text-[11px] font-bold uppercase tracking-wider text-ink-500 group-hover:text-ink-1000 dark:group-hover:text-paper-0 transition">
                        {label}
                      </span>
                    </button>
                  ))}
                </div>
              )}
              {items.map(card => {
                const { headline, body } = splitBrief(card.summary);
                const lines = bodyLines(body);
                const src = sourceLabel(card.source_url);
                const title = headline || card.title;
                const minutes = readTime(card.word_count);

                if (view === 'list') {
                  return (
                    <Link
                      key={card.id}
                      href={`/library/${card.id}`}
                      className="group flex items-center gap-4 rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 px-4 py-3 hover:border-ink-500 dark:hover:border-ink-500 transition"
                    >
                      <input
                        type="checkbox"
                        checked={selected.has(card.id)}
                        onClick={e => e.stopPropagation()}
                        onChange={e => { e.stopPropagation(); toggleSelected(card.id); }}
                        aria-label={`Select ${title}`}
                        className="shrink-0 h-4 w-4 accent-ink-1000 dark:accent-paper-0"
                      />
                      {card.thumbnail_url && (
                        // eslint-disable-next-line @next/next/no-img-element
                        <img
                          src={card.thumbnail_url}
                          alt=""
                          loading="lazy"
                          className="h-12 w-16 rounded-lg object-cover bg-ink-075 dark:bg-ink-700 shrink-0"
                          onError={e => { (e.currentTarget as HTMLImageElement).style.display = 'none'; }}
                        />
                      )}
                      <div className="min-w-0 flex-1">
                        <p title={title} className="font-semibold leading-snug text-ink-1000 dark:text-paper-0 truncate">
                          {title}
                        </p>
                        <p className="text-xs text-ink-500 truncate">
                          {lines[0] ?? (card.status === 'completed' ? 'No summary yet.' : 'Still being read…')}
                        </p>
                      </div>
                      <div className="hidden sm:flex items-center gap-3 shrink-0 text-[11px] font-semibold text-ink-500">
                        {src && <span className="inline-flex items-center gap-1"><Globe size={11} /> {src}</span>}
                        {minutes && <span className="inline-flex items-center gap-1"><Clock size={11} /> {minutes}</span>}
                      </div>
                      {activeCollection && (
                        <button
                          onClick={e => { e.preventDefault(); e.stopPropagation(); removeFromActiveCollection(card.id); }}
                          aria-label="Remove from this collection"
                          className="shrink-0 h-6 w-6 flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0 transition"
                        >
                          <X size={13} />
                        </button>
                      )}
                    </Link>
                  );
                }

                return (
                  <Link
                    key={card.id}
                    href={`/library/${card.id}`}
                    className="group relative flex flex-col rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 overflow-hidden hover:border-ink-500 dark:hover:border-ink-500 transition"
                  >
                    <input
                      type="checkbox"
                      checked={selected.has(card.id)}
                      onClick={e => e.stopPropagation()}
                      onChange={e => { e.stopPropagation(); toggleSelected(card.id); }}
                      aria-label={`Select ${title}`}
                      className="absolute top-2 left-2 z-10 h-4 w-4 accent-ink-1000 dark:accent-paper-0"
                    />
                    {activeCollection && (
                      <button
                        onClick={e => { e.preventDefault(); e.stopPropagation(); removeFromActiveCollection(card.id); }}
                        aria-label="Remove from this collection"
                        className="absolute top-2 right-2 z-10 h-6 w-6 flex items-center justify-center rounded-full bg-ink-1000/70 text-paper-0 hover:bg-ink-1000 transition"
                      >
                        <X size={13} />
                      </button>
                    )}
                    {card.thumbnail_url && (
                      // Remote host, so next/image would need every source
                      // domain allow-listed; a plain img keeps any source
                      // working. Errors hide the frame rather than leaving a
                      // broken-image icon on the card.
                      // eslint-disable-next-line @next/next/no-img-element
                      <img
                        src={card.thumbnail_url}
                        alt=""
                        loading="lazy"
                        className="h-40 w-full object-cover bg-ink-075 dark:bg-ink-700"
                        onError={e => { (e.currentTarget as HTMLImageElement).style.display = 'none'; }}
                      />
                    )}
                    <div className="flex flex-col gap-2 p-4">
                      <p title={title} className="font-semibold leading-snug text-ink-1000 dark:text-paper-0 line-clamp-2">
                        {title}
                      </p>

                      {lines.length > 0 ? (
                        <ul className="space-y-1">
                          {lines.slice(0, 3).map((l, i) => (
                            <li key={i} className="text-xs leading-relaxed text-ink-700 dark:text-ink-150 line-clamp-2">
                              {l}
                            </li>
                          ))}
                        </ul>
                      ) : (
                        <p className="text-xs text-ink-500">
                          {card.status === 'completed' ? 'No summary yet.' : 'Still being read…'}
                        </p>
                      )}

                      {(src || minutes) && (
                        <span className="mt-1 flex items-center gap-3 text-[10px] font-bold tracking-wider text-ink-500">
                          {src && <span className="inline-flex items-center gap-1.5"><Globe size={11} /> {src}</span>}
                          {minutes && <span className="inline-flex items-center gap-1.5"><Clock size={11} /> {minutes}</span>}
                        </span>
                      )}

                      <div className="mt-1 flex items-center gap-2">
                        <SensitivityPill sensitivity={card.sensitivity} />
                        {card.tags && card.tags.length > 0 && (
                          <div className="flex flex-wrap gap-1.5">
                            {card.tags.map(tag => (
                              <span
                                key={tag}
                                className="px-2 py-0.5 rounded-md border border-ink-150 dark:border-ink-700 text-[10px] font-semibold text-ink-700 dark:text-ink-150"
                              >
                                {tag}
                              </span>
                            ))}
                          </div>
                        )}
                      </div>
                    </div>
                  </Link>
                );
              })}
            </div>
          </section>
        ))}
      </div>

      {selected.size > 0 && (
        <div className="fixed bottom-6 left-1/2 -translate-x-1/2 flex items-center gap-3 px-4 py-2.5 rounded-xl bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-xs font-semibold shadow-xl z-modal">
          <span>{selected.size} selected{selected.size >= MAX_BULK_SELECT ? ` (max ${MAX_BULK_SELECT})` : ''}</span>
          <span className="h-4 w-px bg-paper-0/30 dark:bg-ink-1000/30" />
          <button onClick={() => runBulkAction('summarize')} disabled={bulkRunning} className="hover:opacity-80 disabled:opacity-40 transition">Summarize</button>
          <button onClick={() => runBulkAction('tag')} disabled={bulkRunning} className="hover:opacity-80 disabled:opacity-40 transition">Tag</button>
          <button onClick={() => runBulkAction('connect')} disabled={bulkRunning} className="hover:opacity-80 disabled:opacity-40 transition">Connect</button>
          <span className="h-4 w-px bg-paper-0/30 dark:bg-ink-1000/30" />
          <button onClick={clearSelection} disabled={bulkRunning} aria-label="Clear selection" className="hover:opacity-80 disabled:opacity-40 transition">
            {bulkRunning ? <Loader2 size={13} className="animate-spin" /> : <X size={13} />}
          </button>
        </div>
      )}
      {bulkMsg && (
        <div className="fixed bottom-20 left-1/2 -translate-x-1/2 px-3.5 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-xs font-semibold shadow-lg z-modal">
          {bulkMsg}
        </div>
      )}
    </DashboardLayout>
  );
}
