'use client';

import { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Loader2, Plus, FileWarning, Globe, Link2, PenLine, BookOpen, FileText } from 'lucide-react';
import { splitBrief, bodyLines, sourceLabel } from '@/lib/card-brief';

interface Card {
  id: string;
  title: string;
  status: string;
  summary?: string;
  source_url?: string;
  thumbnail_url?: string;
  created_at: string;
  tags?: string[];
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

export default function CardsPage() {
  const [cards, setCards] = useState<Card[]>([]);
  const [state, setState] = useState<'loading' | 'error' | 'ready'>('loading');
  const searchParams = useSearchParams();
  const query = (searchParams.get('q') ?? '').trim().toLowerCase();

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

  // The top bar's search box filters here client-side; a real search-backed
  // pass can replace this once the personal edition needs it (large libraries).
  const visibleCards = query
    ? cards.filter(c => {
        const haystack = `${c.title} ${c.summary ?? ''} ${(c.tags ?? []).join(' ')}`.toLowerCase();
        return haystack.includes(query);
      })
    : cards;

  // Cards are grouped by the day they were saved, so a growing brain reads as
  // a timeline rather than an undifferentiated wall.
  const groups = visibleCards.reduce<Record<string, Card[]>>((acc, c) => {
    const k = dayLabel(c.created_at);
    (acc[k] ||= []).push(c);
    return acc;
  }, {});
  const groupEntries = Object.entries(groups);

  return (
    <DashboardLayout title="Library">
      <div className="max-w-6xl mx-auto space-y-8">
        <div className="flex items-end justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight text-ink-1000 dark:text-paper-0">Library</h2>
            <p className="text-sm text-ink-500 mt-1">Everything you have saved, newest first.</p>
          </div>
          <button
            onClick={() => openAddContent()}
            className="flex items-center gap-2 px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-semibold hover:opacity-90 transition"
          >
            <Plus size={16} /> Add
          </button>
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
          <section key={day} className="space-y-4">
            <h3 className="text-xs font-bold uppercase tracking-widest text-ink-500">{day}</h3>
            <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
              {groupIdx === 0 && !query && (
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
                return (
                  <Link
                    key={card.id}
                    href={`/library/${card.id}`}
                    className="group flex flex-col rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 overflow-hidden hover:border-ink-500 dark:hover:border-ink-500 transition"
                  >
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

                      {src && (
                        <span className="mt-1 inline-flex items-center gap-1.5 text-[10px] font-bold tracking-wider text-ink-500">
                          <Globe size={11} /> {src}
                        </span>
                      )}

                      {card.tags && card.tags.length > 0 && (
                        <div className="mt-1 flex flex-wrap gap-1.5">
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
                  </Link>
                );
              })}
            </div>
          </section>
        ))}
      </div>
    </DashboardLayout>
  );
}
