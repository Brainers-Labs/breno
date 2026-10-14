'use client';

import React, { useEffect, useState } from 'react';
import { Icon } from '../dashboard/icons';
import { CONFIDENCE, ITEMS, PROVIDER_NAME, QUESTION, SOURCES, type Item, type Source, type SourceId } from './data';
import '../dashboard/tokens.css';
import './ingestion-preview.css';

// "Capture from every tool, continuously", shown with the product's own
// screens instead of a diagram: Sources (connections and their sync status),
// Knowledge (items that keep where they came from) and an answer whose
// citations point back to those items. Hovering anything lights the chain
// from tool to item to citation. Self-contained, fixed demo data, no API.

type Focus = { kind: 'source'; id: SourceId } | { kind: 'item'; id: string } | null;

const bySource = (id: SourceId) => ITEMS.filter((i) => i.source === id);
const sourceOf = (id: SourceId) => SOURCES.find((s) => s.id === id) as Source;
const sourceLine = (i: Item) => `${PROVIDER_NAME[i.source]} · ${i.author} · updated ${i.updated}`;

export function IngestionPreview() {
  const [focus, setFocus] = useState<Focus>(null);
  const [selected, setSelected] = useState('a');
  const [open, setOpen] = useState(false);
  const [mode, setMode] = useState<'light' | 'dark'>('light');

  // Follow the page's theme when it declares one.
  useEffect(() => {
    const root = document.documentElement;
    const sync = () => {
      const t = root.getAttribute('data-theme');
      if (t === 'dark' || t === 'light') setMode(t);
    };
    sync();
    const mo = new MutationObserver(sync);
    mo.observe(root, { attributes: true, attributeFilter: ['data-theme'] });
    return () => mo.disconnect();
  }, []);

  // What the current focus lights up.
  const litItems = new Set<string>();
  const litSources = new Set<SourceId>();
  if (focus?.kind === 'source') {
    litSources.add(focus.id);
    bySource(focus.id).forEach((i) => litItems.add(i.id));
  } else if (focus?.kind === 'item') {
    const it = ITEMS.find((i) => i.id === focus.id);
    if (it) {
      litItems.add(it.id);
      litSources.add(it.source);
    }
  }
  const dim = focus !== null;
  const shown = ITEMS.find((i) => i.id === (focus?.kind === 'item' ? focus.id : selected)) as Item;

  const cites = ITEMS.filter((i) => i.cite).sort((a, b) => (a.cite as number) - (b.cite as number));
  const itemFocus = (id: string) => ({
    onPointerEnter: () => setFocus({ kind: 'item', id }),
    onPointerLeave: () => setFocus(null),
    onFocus: () => setFocus({ kind: 'item', id }),
    onBlur: () => setFocus(null),
  });

  return (
    <div className="ip" data-mode={mode} data-theme={mode}>
      <div className="ip-grid">
        {/* ------------------------------------------------------------ sources */}
        <section className="ip-pane" aria-label="Sources">
          <header className="ip-head">
            <h4><Icon name="hash" size={14} /> Sources</h4>
            <span className="ip-count">{SOURCES.length} connected</span>
          </header>
          <ul className="ip-list">
            {SOURCES.map((s) => (
              <li key={s.id}>
                <button
                  type="button"
                  className={`ip-src${litSources.has(s.id) ? ' is-lit' : ''}${dim && !litSources.has(s.id) ? ' is-dim' : ''}`}
                  onPointerEnter={() => setFocus({ kind: 'source', id: s.id })}
                  onPointerLeave={() => setFocus(null)}
                  onFocus={() => setFocus({ kind: 'source', id: s.id })}
                  onBlur={() => setFocus(null)}
                >
                  <Logo s={s} />
                  <span className="ip-src-main">
                    <b>{s.name}</b>
                    <small>{s.note} · {s.items} items</small>
                  </span>
                  <span className="ip-status">
                    <Icon name={s.state === 'Syncing' ? 'refresh-cw' : 'circle-check'} size={12} className={s.state === 'Syncing' ? 'is-spin' : ''} />
                    {s.state}
                  </span>
                </button>
              </li>
            ))}
          </ul>
          <p className="ip-foot"><Icon name="plus" size={12} /> Browse sources</p>
        </section>

        <span className="ip-link ip-link--a" aria-hidden="true"><Icon name="arrow-right" size={14} /></span>

        {/* ---------------------------------------------------------- knowledge */}
        <section className="ip-pane" aria-label="Knowledge">
          <header className="ip-head">
            <h4><Icon name="library" size={14} /> Knowledge</h4>
            <span className="ip-count">Kept with its source</span>
          </header>
          <ul className="ip-list">
            {ITEMS.map((i) => (
              <li key={i.id}>
                <button
                  type="button"
                  className={`ip-item${litItems.has(i.id) ? ' is-lit' : ''}${dim && !litItems.has(i.id) ? ' is-dim' : ''}${shown.id === i.id ? ' is-shown' : ''}`}
                  onClick={() => setSelected(i.id)}
                  {...itemFocus(i.id)}
                >
                  <span className="ip-item-main">
                    <b>{i.title}</b>
                    <small>{sourceOf(i.source).name} · {i.author} · {i.updated.replace(', 2026', '')}</small>
                  </span>
                  {i.cite && <em className="ip-cited">Cited</em>}
                </button>
              </li>
            ))}
          </ul>
          <div className="ip-prov">
            <p className="ip-prov-title">Where it came from</p>
            <dl>
              <div><dt>From</dt><dd>{PROVIDER_NAME[shown.source]} <span>· {shown.connection}</span></dd></div>
              <div><dt>Original</dt><dd><u>Open in {PROVIDER_NAME[shown.source]}</u></dd></div>
              <div><dt>Author</dt><dd>{shown.author}</dd></div>
              <div><dt>Last updated</dt><dd>{shown.updated}</dd></div>
              <div><dt>Sync</dt><dd>Kept in sync with the original</dd></div>
            </dl>
          </div>
        </section>

        <span className="ip-link ip-link--b" aria-hidden="true"><Icon name="arrow-right" size={14} /></span>

        {/* ---------------------------------------------------------------- ask */}
        <section className="ip-pane ip-ask" aria-label="Ask">
          <header className="ip-head">
            <h4><Icon name="pencil-line" size={14} /> Ask</h4>
            <span className="ip-count">Answers cite their sources</span>
          </header>
          <div className="ip-chat">
            <p className="ip-q">{QUESTION}</p>
            <p className="ip-a">
              Pro moved from $29 to $39 in Q3. The pricing thread concluded the old tier was costing more in support than it earned
              <Cite item={cites[0]} focus={focus} setFocus={setFocus} />, finance confirmed the margin target needed it
              <Cite item={cites[1]} focus={focus} setFocus={setFocus} />, and customers were told on 9 October
              <Cite item={cites[2]} focus={focus} setFocus={setFocus} />.
            </p>
            <div className="ip-meta">
              <button type="button" className="ip-toggle" aria-expanded={open} onClick={() => setOpen((v) => !v)}>
                <Icon name={open ? 'chevron-up' : 'chevron-down'} size={13} /> {cites.length} sources
              </button>
              <span>{CONFIDENCE}% confidence</span>
              <span className="ip-why">Why this answer?</span>
            </div>
            {open && (
              <ol className="ip-ev">
                {cites.map((i) => (
                  <li
                    key={i.id}
                    className={focus?.kind === 'item' && focus.id === i.id ? 'is-lit' : ''}
                    {...itemFocus(i.id)}
                    tabIndex={0}
                  >
                    <div className="ip-ev-head">
                      <b>{i.title}</b>
                      <span>{Math.round((i.match as number) * 100)}% match</span>
                    </div>
                    <p className="ip-ev-src">{sourceLine(i)}</p>
                    <p className="ip-ev-quote">“{i.quote}”</p>
                    <p className="ip-ev-links"><u>Open source</u> <u>Open in {PROVIDER_NAME[i.source]}</u></p>
                  </li>
                ))}
              </ol>
            )}
          </div>
        </section>
      </div>
    </div>
  );
}

function Logo({ s }: { s: Source }) {
  return (
    <span className="ip-logo" aria-hidden="true">
      {s.logo ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={s.logo} alt="" width={18} height={18} draggable={false} />
      ) : (
        <i>{s.letter}</i>
      )}
    </span>
  );
}

// A footnote badge in the answer. Hover or focus shows what the app's own
// tooltip shows (title, quote, where it came from, match) and lights the chain.
function Cite({ item, focus, setFocus }: { item: Item; focus: Focus; setFocus: (f: Focus) => void }) {
  const on = focus?.kind === 'item' && focus.id === item.id;
  return (
    <span className="ip-cite-wrap">
      <button
        type="button"
        className={`ip-cite${on ? ' is-on' : ''}`}
        aria-label={`Source ${item.cite}: ${item.title}`}
        onPointerEnter={() => setFocus({ kind: 'item', id: item.id })}
        onPointerLeave={() => setFocus(null)}
        onFocus={() => setFocus({ kind: 'item', id: item.id })}
        onBlur={() => setFocus(null)}
      >
        {item.cite}
      </button>
      {on && (
        <span className="ip-cite-tip" role="tooltip">
          <b>{item.title}</b>
          <i>“{item.quote}”</i>
          <span>{sourceLine(item)}</span>
          <em>{Math.round((item.match as number) * 100)}% match</em>
        </span>
      )}
    </span>
  );
}
