'use client';

import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';

type Entry = {
  slug: string;
  title: string;
  section: string;
  description: string;
  headings: { id: string; text: string }[];
  text: string;
};

type Hit = { entry: Entry; score: number; heading?: { id: string; text: string }; snippet: string };

const norm = (s: string) => s.toLowerCase();

function search(entries: Entry[], query: string): Hit[] {
  const terms = norm(query).split(/\s+/).filter((t) => t.length > 1 || /\d/.test(t));
  if (!terms.length) return [];
  const hits: Hit[] = [];
  for (const e of entries) {
    const title = norm(e.title);
    const desc = norm(e.description);
    const text = norm(e.text);
    let score = 0;
    let matched = 0;
    let bestHeading: Entry['headings'][number] | undefined;
    for (const t of terms) {
      let s = 0;
      if (title.includes(t)) s += title.startsWith(t) ? 14 : 10;
      if (desc.includes(t)) s += 4;
      const h = e.headings.find((x) => norm(x.text).includes(t));
      if (h) { s += 6; bestHeading = bestHeading ?? h; }
      if (text.includes(t)) s += 1;
      if (s > 0) matched += 1;
      score += s;
    }
    if (matched < terms.length) continue; // every word has to be somewhere on the page
    const at = text.indexOf(terms[0]);
    const snippet = at >= 0 ? e.text.slice(Math.max(0, at - 40), at + 120).trim() : e.description;
    hits.push({ entry: e, score, heading: bestHeading, snippet });
  }
  return hits.sort((a, b) => b.score - a.score).slice(0, 8);
}

/**
 * Search the docs, from the header or with Ctrl/Cmd+K. The index is one small
 * JSON file (/docs/search-index.json) fetched the first time the box opens and
 * searched in the browser: no query is sent anywhere, and nothing is stored.
 */
export const DocsSearch: React.FC<{ variant?: 'bar' | 'hero' }> = ({ variant = 'bar' }) => {
  const [open, setOpen] = useState(false);
  const [q, setQ] = useState('');
  const [index, setIndex] = useState<Entry[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [active, setActive] = useState(0);
  const input = useRef<HTMLInputElement>(null);

  const load = useCallback(async () => {
    if (index || failed) return;
    try {
      const res = await fetch('/docs/search-index.json');
      if (!res.ok) throw new Error('index');
      setIndex(await res.json());
    } catch {
      setFailed(true);
    }
  }, [index, failed]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setOpen((o) => !o);
      } else if (e.key === 'Escape') setOpen(false);
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, []);

  useEffect(() => {
    if (open) {
      void load();
      window.setTimeout(() => input.current?.focus(), 30);
      document.documentElement.style.overflow = 'hidden';
    } else {
      document.documentElement.style.overflow = '';
      setQ('');
      setActive(0);
    }
    return () => { document.documentElement.style.overflow = ''; };
  }, [open, load]);

  const hits = useMemo(() => (index ? search(index, q) : []), [index, q]);
  const go = (h: Hit) => { window.location.href = `/docs/${h.entry.slug}${h.heading ? `#${h.heading.id}` : ''}`; };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') { e.preventDefault(); setActive((a) => Math.min(a + 1, hits.length - 1)); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setActive((a) => Math.max(a - 1, 0)); }
    else if (e.key === 'Enter' && hits[active]) go(hits[active]);
  };

  return (
    <>
      <button type="button" className={`dx-search-btn dx-search-btn--${variant}`} onClick={() => setOpen(true)} aria-label="Search the documentation">
        <svg viewBox="0 0 16 16" width="15" height="15" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" aria-hidden="true"><circle cx="7" cy="7" r="4.6" /><path d="m10.6 10.6 3.2 3.2" /></svg>
        <span>{variant === 'hero' ? 'Search the documentation' : 'Search'}</span>
        <kbd>Ctrl K</kbd>
      </button>

      {open ? (
        <div className="dx-search" role="dialog" aria-modal="true" aria-label="Search the documentation" onMouseDown={(e) => { if (e.target === e.currentTarget) setOpen(false); }}>
          <div className="dx-search__panel">
            <div className="dx-search__field">
              <svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" aria-hidden="true"><circle cx="7" cy="7" r="4.6" /><path d="m10.6 10.6 3.2 3.2" /></svg>
              <input ref={input} value={q} onChange={(e) => { setQ(e.target.value); setActive(0); }} onKeyDown={onKeyDown} placeholder="Search the documentation" aria-label="Search" autoComplete="off" spellCheck={false} />
              <button type="button" onClick={() => setOpen(false)} aria-label="Close search">Esc</button>
            </div>
            <div className="dx-search__results" role="listbox">
              {failed ? <p className="dx-search__empty">Search could not load. The navigation on the left lists every page.</p> : null}
              {!failed && !index ? <p className="dx-search__empty">Loading…</p> : null}
              {index && !q.trim() ? <p className="dx-search__empty">Type to search {index.length} pages.</p> : null}
              {index && q.trim() && hits.length === 0 ? <p className="dx-search__empty">Nothing matches &ldquo;{q}&rdquo;. Try fewer or different words.</p> : null}
              {hits.map((h, i) => (
                <a key={h.entry.slug} href={`/docs/${h.entry.slug}${h.heading ? `#${h.heading.id}` : ''}`} role="option" aria-selected={i === active} className={i === active ? 'is-active' : ''} onMouseEnter={() => setActive(i)}>
                  <span className="dx-search__crumb">{h.entry.section}</span>
                  <b>{h.entry.title}{h.heading ? <i> / {h.heading.text}</i> : null}</b>
                  <small>{h.snippet}</small>
                </a>
              ))}
            </div>
          </div>
        </div>
      ) : null}
    </>
  );
};
