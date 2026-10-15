'use client';

import React, { useEffect, useRef, useState } from 'react';

/**
 * The small interactive parts of the docs shell.
 *
 * DocsTheme: the docs follow the system colour scheme, and the toggle changes it
 * for the page you are on. The choice is deliberately not stored anywhere (the
 * privacy notice says this site writes nothing to localStorage or sessionStorage,
 * and a cookie would be a fifth), so it resets when you leave.
 */
export const ThemeToggle: React.FC = () => {
  const [mode, setMode] = useState<'light' | 'dark'>('light');
  useEffect(() => {
    const root = document.querySelector<HTMLElement>('.dx');
    setMode(root?.dataset.theme === 'dark' ? 'dark' : 'light');
  }, []);
  const flip = () => {
    const next = mode === 'dark' ? 'light' : 'dark';
    const root = document.querySelector<HTMLElement>('.dx');
    if (root) root.dataset.theme = next;
    setMode(next);
  };
  return (
    <button type="button" className="dx-icon-btn" onClick={flip} aria-label={mode === 'dark' ? 'Switch to the light theme' : 'Switch to the dark theme'}>
      {mode === 'dark' ? (
        <svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" aria-hidden="true"><circle cx="8" cy="8" r="3" /><path d="M8 1.5v1.6M8 12.9v1.6M1.5 8h1.6M12.9 8h1.6M3.4 3.4l1.1 1.1M11.5 11.5l1.1 1.1M3.4 12.6l1.1-1.1M11.5 4.5l1.1-1.1" /></svg>
      ) : (
        <svg viewBox="0 0 16 16" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M13.2 9.6A5.4 5.4 0 0 1 6.4 2.8a5.4 5.4 0 1 0 6.8 6.8Z" /></svg>
      )}
    </button>
  );
};

/** Opens and closes the sidebar on a phone. The sidebar is a plain <nav>; this only toggles a class on the shell. */
export const MenuToggle: React.FC = () => {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    const root = document.querySelector<HTMLElement>('.dx');
    if (!root) return;
    root.classList.toggle('dx--menu', open);
    document.documentElement.style.overflow = open ? 'hidden' : '';
    const close = (e: KeyboardEvent) => { if (e.key === 'Escape') setOpen(false); };
    const onLink = (e: Event) => { if ((e.target as Element).closest('.dx-side a')) setOpen(false); };
    window.addEventListener('keydown', close);
    document.addEventListener('click', onLink);
    return () => { window.removeEventListener('keydown', close); document.removeEventListener('click', onLink); document.documentElement.style.overflow = ''; };
  }, [open]);
  return (
    <button type="button" className="dx-icon-btn dx-menu-btn" onClick={() => setOpen((o) => !o)} aria-expanded={open} aria-controls="dx-side" aria-label={open ? 'Close the navigation' : 'Open the navigation'}>
      <svg viewBox="0 0 16 16" width="18" height="18" fill="none" stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" aria-hidden="true">
        {open ? <path d="m3.5 3.5 9 9m0-9-9 9" /> : <path d="M2.5 4.5h11M2.5 8h11M2.5 11.5h11" />}
      </svg>
    </button>
  );
};

/** "On this page": highlights the heading being read. */
export const Toc: React.FC<{ headings: { id: string; text: string; level: 2 | 3 }[] }> = ({ headings }) => {
  const [active, setActive] = useState<string>('');
  const ref = useRef<HTMLElement>(null);
  useEffect(() => {
    if (!headings.length || typeof IntersectionObserver === 'undefined') return;
    const els = headings.map((h) => document.getElementById(h.id)).filter((e): e is HTMLElement => !!e);
    const io = new IntersectionObserver(
      (entries) => {
        const visible = entries.filter((e) => e.isIntersecting).sort((a, b) => a.boundingClientRect.top - b.boundingClientRect.top);
        if (visible[0]) setActive(visible[0].target.id);
      },
      { rootMargin: '-72px 0px -70% 0px', threshold: 0 },
    );
    els.forEach((e) => io.observe(e));
    return () => io.disconnect();
  }, [headings]);
  if (headings.length < 2) return null;
  return (
    <nav className="dx-toc" aria-label="On this page" ref={ref}>
      <p>On this page</p>
      <ul>
        {headings.map((h) => (
          <li key={h.id} className={`${h.level === 3 ? 'is-sub ' : ''}${active === h.id ? 'is-active' : ''}`}>
            <a href={`#${h.id}`}>{h.text}</a>
          </li>
        ))}
      </ul>
    </nav>
  );
};

/** Copies the page as Markdown, to paste into an assistant or a note. */
export const CopyPage: React.FC<{ markdown: string; title: string }> = ({ markdown, title }) => {
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle');
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(`# ${title}\n\n${markdown}`);
      setState('copied');
    } catch {
      setState('failed');
    }
    window.setTimeout(() => setState('idle'), 1800);
  };
  return (
    <button type="button" className="dx-pill" onClick={copy} aria-live="polite">
      <svg viewBox="0 0 16 16" width="13" height="13" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><rect x="5.5" y="5.5" width="8" height="8" rx="1.6" /><path d="M10.5 5.5V4a1.5 1.5 0 0 0-1.5-1.5H4A1.5 1.5 0 0 0 2.5 4v5A1.5 1.5 0 0 0 4 10.5h1.5" /></svg>
      {state === 'copied' ? 'Copied as Markdown' : state === 'failed' ? 'Could not copy' : 'Copy page'}
    </button>
  );
};
