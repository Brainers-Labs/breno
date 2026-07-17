'use client';

import { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Loader2, Plus, FileWarning, Globe } from 'lucide-react';

interface Card {
  id: string;
  title: string;
  status: string;
  summary?: string;
  source_url?: string;
  thumbnail_url?: string;
  created_at: string;
}

// The brief is written as a title line, a blank line, then the body. The card
// face shows the title and the opening of the body; the whole thing lives on
// the document.
function splitBrief(summary?: string): { headline: string; body: string } {
  if (!summary) return { headline: '', body: '' };
  const [first, ...rest] = summary.trim().split('\n');
  return { headline: first.trim(), body: rest.join('\n').trim() };
}

// Bullets read as a list, not as one run-on line.
function bodyLines(body: string): string[] {
  return body
    .split('\n')
    .map(l => l.replace(/^[-*]\s*/, '').replace(/^#+\s*/, '').trim())
    .filter(Boolean);
}

function sourceLabel(url?: string): string {
  if (!url) return '';
  try {
    return new URL(url).hostname.replace(/^www\./, '').toUpperCase();
  } catch {
    return '';
  }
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

  // Cards are grouped by the day they were saved, so a growing brain reads as
  // a timeline rather than an undifferentiated wall.
  const groups = cards.reduce<Record<string, Card[]>>((acc, c) => {
    const k = dayLabel(c.created_at);
    (acc[k] ||= []).push(c);
    return acc;
  }, {});

  return (
    <DashboardLayout title="Cards">
      <div className="max-w-6xl mx-auto space-y-8">
        <div className="flex items-end justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight text-ink-1000 dark:text-paper-0">Cards</h2>
            <p className="text-sm text-ink-500 mt-1">Everything you have saved, newest first.</p>
          </div>
          <Link
            href="/capture"
            className="flex items-center gap-2 px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-semibold hover:opacity-90 transition"
          >
            <Plus size={16} /> Add
          </Link>
        </div>

        {state === 'loading' && (
          <div className="py-20 flex flex-col items-center gap-3 text-ink-500">
            <Loader2 size={28} className="animate-spin" />
            <p className="text-sm">Loading your cards…</p>
          </div>
        )}

        {state === 'error' && (
          <div className="py-20 flex flex-col items-center gap-3 text-ink-500">
            <FileWarning size={30} />
            <p className="text-sm">Could not load your cards.</p>
            <button onClick={load} className="text-sm font-semibold underline underline-offset-4 text-ink-1000 dark:text-paper-0">
              Try again
            </button>
          </div>
        )}

        {state === 'ready' && cards.length === 0 && (
          <div className="py-24 flex flex-col items-center gap-3 text-center">
            <p className="text-lg font-semibold text-ink-1000 dark:text-paper-0">Nothing saved yet</p>
            <p className="text-sm text-ink-500 max-w-sm">
              Save a link, a video, a podcast or a document and it becomes a card here — summarised, with its sources.
            </p>
            <Link href="/capture" className="mt-2 flex items-center gap-2 px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-semibold">
              <Plus size={16} /> Save your first thing
            </Link>
          </div>
        )}

        {state === 'ready' && Object.entries(groups).map(([day, items]) => (
          <section key={day} className="space-y-4">
            <h3 className="text-xs font-bold uppercase tracking-widest text-ink-500">{day}</h3>
            <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
              {items.map(card => {
                const { headline, body } = splitBrief(card.summary);
                const lines = bodyLines(body);
                const src = sourceLabel(card.source_url);
                return (
                  <Link
                    key={card.id}
                    href={`/documents/${card.id}`}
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
                      <p className="font-semibold leading-snug text-ink-1000 dark:text-paper-0 line-clamp-2">
                        {headline || card.title}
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
