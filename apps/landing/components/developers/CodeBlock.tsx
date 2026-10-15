'use client';

import React, { useState } from 'react';

import { highlight } from './highlight';

/**
 * Code for the developer pages: coloured, selectable and copyable.
 *
 * The text is in the DOM as plain text inside <pre><code> (coloured with spans,
 * never raw HTML), so it can be selected, searched and read without script; the
 * Copy button only adds convenience, and says what happened (Copied, or that the
 * browser would not let it). `CodeTabs` is the same block with a language switch,
 * and copies the language that is showing.
 */

const Colored: React.FC<{ code: string; lang?: string }> = ({ code, lang }) => (
  <code>
    {highlight(code, lang).map((r, i) => (r.cls ? <span key={i} className={`tk tk-${r.cls}`}>{r.text}</span> : r.text))}
  </code>
);

const useCopy = (code: string) => {
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle');
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code);
      setState('copied');
    } catch {
      setState('failed');
    }
    window.setTimeout(() => setState('idle'), 1800);
  };
  return { copy, label: state === 'copied' ? 'Copied' : state === 'failed' ? 'Copy failed' : 'Copy' };
};

const CopyIcon = () => (
  <svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <rect x="5.5" y="5.5" width="8" height="8" rx="1.6" />
    <path d="M10.5 3.5v-.4A1.6 1.6 0 0 0 8.9 1.5H3.1a1.6 1.6 0 0 0-1.6 1.6v5.8a1.6 1.6 0 0 0 1.6 1.6h.4" />
  </svg>
);

export const CodeBlock: React.FC<{ code: string; lang?: string; label?: string }> = ({ code, lang, label }) => {
  const { copy, label: copyLabel } = useCopy(code);
  return (
    <figure className="dv-code" data-theme="dark">
      <figcaption>
        <span>{label ?? lang ?? ''}</span>
        <button type="button" onClick={copy} aria-live="polite"><CopyIcon />{copyLabel}</button>
      </figcaption>
      <pre tabIndex={0}><Colored code={code} lang={lang} /></pre>
    </figure>
  );
};

export type Tab = { label: string; lang: string; code: string };

export const CodeTabs: React.FC<{ tabs: Tab[]; title?: string }> = ({ tabs, title }) => {
  const [i, setI] = useState(0);
  const cur = tabs[i] ?? tabs[0];
  const { copy, label } = useCopy(cur.code);
  return (
    <figure className="dv-code dv-code--tabs" data-theme="dark">
      <figcaption>
        <div role="tablist" aria-label={title ?? 'Language'}>
          {tabs.map((t, n) => (
            <button
              key={t.label}
              type="button"
              role="tab"
              aria-selected={n === i}
              className="dv-tab"
              onClick={() => setI(n)}
              onKeyDown={(e) => {
                if (e.key === 'ArrowRight') setI((n + 1) % tabs.length);
                if (e.key === 'ArrowLeft') setI((n + tabs.length - 1) % tabs.length);
              }}
            >
              {t.label}
            </button>
          ))}
        </div>
        <button type="button" onClick={copy} aria-live="polite"><CopyIcon />{label}</button>
      </figcaption>
      <pre tabIndex={0} role="tabpanel"><Colored code={cur.code} lang={cur.lang} /></pre>
    </figure>
  );
};
