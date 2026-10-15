// GENERATED from packages/ask-breno by scripts/sync-ask-breno.mjs. Do not edit here.
'use client';

import React, { useCallback, useEffect, useId, useRef, useState } from 'react';

import './ask-breno.css';

/**
 * "Ask Breno": the floating guide at the bottom right of every surface (website,
 * documentation, app, admin portal). It asks the API's Ask Breno endpoint, which
 * answers from Breno's own documentation and sees no workspace data.
 *
 * Source of truth: packages/ask-breno. Each app has a copy made by
 * scripts/sync-ask-breno.mjs (like the design tokens), so edit it here.
 *
 * Nothing is simulated: the answer is whatever the endpoint returned, and when it
 * cannot answer (no model configured, a daily limit, the network) the panel says
 * so in words instead of producing a plausible reply.
 */

type Source = { title: string; url: string };
type Msg = { role: 'user' | 'assistant'; content: string; sources?: Source[]; failed?: boolean };

export type AskBrenoProps = {
  /** where to POST the conversation, on this app's own origin */
  endpoint: string;
  /** a different set of starter questions for a different audience */
  suggestions?: string[];
  /** where documentation links point; relative links in answers are resolved against it */
  docsBase?: string;
  /** one sessionStorage key per surface, so a conversation survives a page change */
  storageKey?: string;
};

const DEFAULT_SUGGESTIONS = [
  'What is Breno?',
  'How do I add my first document?',
  'How much does it cost?',
  'How do I connect Claude or Cursor?',
];

const KEEP = 12; // turns sent to the API

/* ----------------------------------------------------------------------------
   A small, safe Markdown renderer: paragraphs, lists, fenced code, `code`,
   **bold** and links. It builds React elements (never raw HTML), and only
   http(s) and site-relative links become anchors.
---------------------------------------------------------------------------- */

const safeHref = (href: string, base: string): string | null => {
  if (href.startsWith('/') && !href.startsWith('//')) return base + href;
  if (/^https:\/\//i.test(href)) return href;
  if (/^mailto:/i.test(href)) return href;
  return null;
};

const inline = (text: string, base: string, keyPrefix: string): React.ReactNode[] => {
  const out: React.ReactNode[] = [];
  const re = /(`[^`\n]+`|\*\*[^*\n]+\*\*|\[[^\]\n]+\]\([^)\s]+\)|(?:https:\/\/|\/docs\/|\/pricing|\/developers|\/contact)[^\s)<]*[^\s).,;:!?<])/g;
  let last = 0;
  let m: RegExpExecArray | null;
  let i = 0;
  while ((m = re.exec(text))) {
    if (m.index > last) out.push(text.slice(last, m.index));
    const tok = m[0];
    const key = `${keyPrefix}-${i++}`;
    if (tok.startsWith('`')) out.push(<code key={key}>{tok.slice(1, -1)}</code>);
    else if (tok.startsWith('**')) out.push(<strong key={key}>{tok.slice(2, -2)}</strong>);
    else if (tok.startsWith('[')) {
      const mm = /^\[([^\]]+)\]\(([^)]+)\)$/.exec(tok)!;
      const href = safeHref(mm[2], base);
      out.push(href ? <a key={key} href={href} target={href.startsWith('http') && !href.startsWith(base) ? '_blank' : undefined} rel="noopener noreferrer">{mm[1]}</a> : mm[1]);
    } else {
      const href = safeHref(tok, base);
      out.push(href ? <a key={key} href={href} rel="noopener noreferrer">{tok}</a> : tok);
    }
    last = m.index + tok.length;
  }
  if (last < text.length) out.push(text.slice(last));
  return out;
};

const CodeBlock: React.FC<{ code: string; lang: string }> = ({ code, lang }) => {
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle');
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(code);
      setState('copied');
    } catch {
      setState('failed');
    }
    window.setTimeout(() => setState('idle'), 1600);
  };
  return (
    <figure className="askb-code">
      <figcaption>
        <span>{lang || 'code'}</span>
        <button type="button" onClick={copy}>{state === 'copied' ? 'Copied' : state === 'failed' ? 'Copy failed' : 'Copy'}</button>
      </figcaption>
      <pre tabIndex={0}><code>{code}</code></pre>
    </figure>
  );
};

const Markdown: React.FC<{ text: string; base: string }> = ({ text, base }) => {
  const blocks: React.ReactNode[] = [];
  const lines = text.replace(/\r/g, '').split('\n');
  let i = 0;
  let k = 0;
  while (i < lines.length) {
    const line = lines[i];
    if (line.startsWith('```')) {
      const lang = line.slice(3).trim().split(/\s/)[0];
      const body: string[] = [];
      i++;
      while (i < lines.length && !lines[i].startsWith('```')) body.push(lines[i++]);
      i++;
      blocks.push(<CodeBlock key={k++} code={body.join('\n')} lang={lang} />);
    } else if (/^\s*([-*•]|\d+[.)])\s+/.test(line)) {
      const ordered = /^\s*\d+[.)]\s+/.test(line);
      const items: string[] = [];
      while (i < lines.length && /^\s*([-*•]|\d+[.)])\s+/.test(lines[i])) items.push(lines[i++].replace(/^\s*([-*•]|\d+[.)])\s+/, ''));
      const Tag = ordered ? 'ol' : 'ul';
      blocks.push(<Tag key={k++}>{items.map((it, n) => <li key={n}>{inline(it, base, `l${k}-${n}`)}</li>)}</Tag>);
    } else if (line.trim() === '') {
      i++;
    } else {
      const para: string[] = [];
      while (i < lines.length && lines[i].trim() !== '' && !lines[i].startsWith('```') && !/^\s*([-*•]|\d+[.)])\s+/.test(lines[i])) para.push(lines[i++]);
      blocks.push(<p key={k++}>{inline(para.join(' ').replace(/^#{1,6}\s+/, ''), base, `p${k}`)}</p>);
    }
  }
  return <>{blocks}</>;
};

/* -------------------------------------------------------------------------- */

/** The guide's face: a small robot whose eyes look around and blink (CSS only, off under reduced motion). */
const BotFace: React.FC<{ size?: number }> = ({ size = 30 }) => (
  <svg className="askb-bot" viewBox="0 0 32 32" width={size} height={size} fill="none" aria-hidden="true">
    <line x1="16" y1="3.5" x2="16" y2="7" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" />
    <circle className="askb-bot__tip" cx="16" cy="3" r="1.9" />
    <rect x="4.5" y="7.5" width="23" height="18" rx="7" stroke="currentColor" strokeWidth="1.7" />
    <path d="M2.2 15v4M29.8 15v4" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" />
    <g className="askb-bot__eyes">
      <ellipse className="askb-bot__eye" cx="11.6" cy="15.2" rx="2.1" ry="2.7" fill="currentColor" />
      <ellipse className="askb-bot__eye" cx="20.4" cy="15.2" rx="2.1" ry="2.7" fill="currentColor" />
    </g>
    <path className="askb-bot__mouth" d="M12.4 21c1.1 1 2.2 1.4 3.6 1.4s2.5-.4 3.6-1.4" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" />
  </svg>
);

export const AskBreno: React.FC<AskBrenoProps> = ({ endpoint, suggestions = DEFAULT_SUGGESTIONS, docsBase = '', storageKey = 'breno-ask' }) => {
  const [open, setOpen] = useState(false);
  const [msgs, setMsgs] = useState<Msg[]>([]);
  const [text, setText] = useState('');
  const [busy, setBusy] = useState(false);
  const panelId = useId();
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const logRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const abort = useRef<AbortController | null>(null);

  // a conversation survives navigation within the tab, and no longer
  useEffect(() => {
    try {
      const raw = sessionStorage.getItem(storageKey);
      if (raw) setMsgs(JSON.parse(raw));
    } catch {
      /* private window or blocked storage: start empty */
    }
  }, [storageKey]);
  useEffect(() => {
    try {
      sessionStorage.setItem(storageKey, JSON.stringify(msgs.slice(-40)));
    } catch {
      /* ignore */
    }
  }, [msgs, storageKey]);

  useEffect(() => {
    if (open) window.setTimeout(() => inputRef.current?.focus(), 30);
  }, [open]);
  useEffect(() => {
    logRef.current?.scrollTo({ top: logRef.current.scrollHeight, behavior: 'smooth' });
  }, [msgs, busy, open]);
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setOpen(false);
        buttonRef.current?.focus();
      }
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [open]);
  useEffect(() => () => abort.current?.abort(), []);

  const send = useCallback(
    async (raw: string) => {
      const q = raw.trim();
      if (!q || busy) return;
      const next: Msg[] = [...msgs.filter((m) => !m.failed), { role: 'user', content: q }];
      setMsgs(next);
      setText('');
      setBusy(true);
      abort.current?.abort();
      const ctl = new AbortController();
      abort.current = ctl;
      try {
        const res = await fetch(endpoint, {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          signal: ctl.signal,
          body: JSON.stringify({ messages: next.slice(-KEEP).map(({ role, content }) => ({ role, content })) }),
        });
        const body = await res.json().catch(() => null);
        if (res.ok && body?.data?.answer) {
          setMsgs([...next, { role: 'assistant', content: body.data.answer, sources: body.data.sources ?? [] }]);
        } else {
          // the endpoint's own words when it refused on purpose (limit, no model); otherwise a plain fallback
          const code: string = body?.error?.code ?? '';
          const why = code.startsWith('ASK_BRENO') && body?.error?.message
            ? body.error.message
            : res.status === 429
              ? 'Too many questions just now. Please try again in a little while.'
              : 'Ask Breno could not answer just now. The documentation is at /docs, or write to contact@breno.ng.';
          setMsgs([...next, { role: 'assistant', content: why, failed: true }]);
        }
      } catch (e) {
        if ((e as Error).name !== 'AbortError') {
          setMsgs([...next, { role: 'assistant', content: 'I could not reach Ask Breno. Check your connection and try again.', failed: true }]);
        }
      } finally {
        setBusy(false);
      }
    },
    [busy, endpoint, msgs],
  );

  const reset = () => {
    abort.current?.abort();
    setMsgs([]);
    setBusy(false);
    inputRef.current?.focus();
  };

  return (
    <div className="askb" data-open={open || undefined}>
      {open && (
        <section id={panelId} className="askb-panel" role="dialog" aria-label="Ask Breno">
          <header className="askb-head">
            <span className="askb-head__mark"><BotFace size={24} /></span>
            <div>
              <h2>Ask Breno</h2>
              <p>Questions about Breno, answered from its documentation.</p>
            </div>
            {msgs.length > 0 && (
              <button type="button" className="askb-link" onClick={reset}>New chat</button>
            )}
            <button type="button" className="askb-x" onClick={() => { setOpen(false); buttonRef.current?.focus(); }} aria-label="Close Ask Breno">
              <svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true"><path d="m3 3 10 10M13 3 3 13" /></svg>
            </button>
          </header>

          <div className="askb-log" ref={logRef} aria-live="polite">
            {msgs.length === 0 && (
              <div className="askb-hello">
                <p><strong>Hi, I&rsquo;m Ask Breno.</strong> Ask me anything about Breno: what it does, how to set something up, what it costs, or how to build on it.</p>
                <div className="askb-chips">
                  {suggestions.map((s) => (
                    <button type="button" key={s} onClick={() => send(s)}>{s}</button>
                  ))}
                </div>
              </div>
            )}
            {msgs.map((m, n) => (
              <div key={n} className={`askb-msg askb-msg--${m.role}${m.failed ? ' askb-msg--failed' : ''}`}>
                {m.role === 'assistant' ? <Markdown text={m.content} base={docsBase} /> : <p>{m.content}</p>}
                {m.sources && m.sources.length > 0 && (
                  <p className="askb-src">
                    <span>Read more</span>
                    {m.sources.map((s) => (
                      <a key={s.url} href={docsBase + s.url}>{s.title}</a>
                    ))}
                  </p>
                )}
              </div>
            ))}
            {busy && (
              <div className="askb-msg askb-msg--assistant askb-typing" role="status" aria-label="Ask Breno is writing">
                <i /><i /><i />
              </div>
            )}
          </div>

          <form
            className="askb-form"
            onSubmit={(e) => {
              e.preventDefault();
              send(text);
            }}
          >
            <textarea
              ref={inputRef}
              value={text}
              rows={1}
              maxLength={1200}
              placeholder="Ask a question…"
              aria-label="Your question"
              onChange={(e) => setText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && !e.shiftKey) {
                  e.preventDefault();
                  send(text);
                }
              }}
            />
            <button type="submit" disabled={busy || !text.trim()} aria-label="Send">
              <svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M8 13V3M3.5 7.5 8 3l4.5 4.5" /></svg>
            </button>
          </form>
          <p className="askb-foot">Answers can be wrong. Check the documentation for anything important.</p>
        </section>
      )}

      <button
        type="button"
        ref={buttonRef}
        className="askb-fab"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        aria-label={open ? 'Close Ask Breno' : 'Ask Breno'}
        onClick={() => setOpen((v) => !v)}
      >
        <span className="askb-fab__icon">{open ? (
          <svg viewBox="0 0 16 16" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" aria-hidden="true"><path d="m3 5 5 5 5-5" /></svg>
        ) : <BotFace size={34} />}</span>
        <span className="askb-fab__tip" aria-hidden="true">Ask Breno</span>
      </button>
    </div>
  );
};

export default AskBreno;
