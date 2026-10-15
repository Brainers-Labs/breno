'use client';

import { useCallback, useEffect, useRef, useState } from 'react';

import SilkCanvas from './SilkCanvas';

export interface Figure {
  value: string;
  label: string;
}

/**
 * The figures band: one big number at a time over the rolling dune.
 *
 * Three slides, advancing by themselves every six seconds and on the arrows or
 * the dashes. The number rises into place and the previous one lifts away; the
 * dashes at the foot fill as a timer, so the wait is visible. It pauses while
 * the pointer is over it, when the tab is hidden, and for reduced motion, where
 * it shows the first figure and moves only when asked.
 */
const EVERY = 6000;

export const Figures: React.FC<{ items: Figure[] }> = ({ items }) => {
  const [i, setI] = useState(0);
  const [paused, setPaused] = useState(false);
  const [calm, setCalm] = useState(false);
  const host = useRef<HTMLDivElement>(null);
  const [inView, setInView] = useState(false);
  const n = items.length;

  useEffect(() => {
    setCalm(window.matchMedia('(prefers-reduced-motion: reduce)').matches);
    const el = host.current;
    if (!el || typeof IntersectionObserver === 'undefined') return;
    const io = new IntersectionObserver(([e]) => setInView(e.isIntersecting), { threshold: 0.35 });
    io.observe(el);
    return () => io.disconnect();
  }, []);

  const go = useCallback((to: number) => setI(((to % n) + n) % n), [n]);

  useEffect(() => {
    if (paused || calm || !inView) return;
    const t = window.setTimeout(() => go(i + 1), EVERY);
    return () => window.clearTimeout(t);
  }, [i, paused, calm, inView, go]);

  const running = !paused && !calm && inView;

  return (
    <div
      className="sl-fig"
      ref={host}
      onPointerEnter={() => setPaused(true)}
      onPointerLeave={() => setPaused(false)}
      onFocus={() => setPaused(true)}
      onBlur={() => setPaused(false)}
    >
      <div className="sl-fig__dune" aria-hidden="true">
        <SilkCanvas mode="dune" />
      </div>

      <div className="sl-wrap sl-fig__top">
        <p className="sl-fig__count" aria-live="polite">
          <b>{String(i + 1).padStart(2, '0')}</b>
          <span>/{String(n).padStart(2, '0')}</span>
        </p>
        <div className="sl-arrows sl-arrows--static">
          <button type="button" className="sl-arrow" aria-label="Previous figure" onClick={() => go(i - 1)}>
            <svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="M10 3 5 8l5 5" /></svg>
          </button>
          <button type="button" className="sl-arrow" aria-label="Next figure" onClick={() => go(i + 1)}>
            <svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="m6 3 5 5-5 5" /></svg>
          </button>
        </div>
      </div>

      <div className="sl-fig__stage">
        {items.map((f, k) => (
          <figure key={f.value} className="sl-fig__slide" data-state={k === i ? 'on' : k === (i - 1 + n) % n ? 'out' : 'off'} aria-hidden={k !== i}>
            <p className="sl-fig__num">{f.value}</p>
            <figcaption>{f.label}</figcaption>
          </figure>
        ))}
      </div>

      <div className="sl-fig__dashes" role="tablist" aria-label="Figures">
        {items.map((f, k) => (
          <button
            key={f.value}
            type="button"
            role="tab"
            aria-selected={k === i}
            aria-label={`Figure ${k + 1}`}
            onClick={() => go(k)}
            className="sl-fig__dash"
          >
            <i style={k === i && running ? { animation: `sl-fill ${EVERY}ms linear forwards` } : k === i ? { transform: 'scaleX(1)' } : undefined} key={k === i ? `on-${i}` : `off-${k}`} />
          </button>
        ))}
      </div>
    </div>
  );
};

export default Figures;
