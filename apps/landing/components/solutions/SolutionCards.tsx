'use client';

import React, { useCallback, useEffect, useRef, useState } from 'react';

export interface SolutionCard {
  title: string;
  text: string;
  href: string;
  /** Source apps the card's use case draws on: only the ones that bring knowledge in today. */
  logos: { src: string; name: string }[];
}

/**
 * The row of "built around how your team works" cards.
 *
 * It is the browser's own scroll-snap track, so touch, trackpad and keyboard
 * scrolling are the browser's. On top of that:
 *  - arrows that step one card, disabled at the ends;
 *  - drag to scroll with a mouse (a trackpad and a finger already can), with a
 *    click after a drag swallowed so letting go over a link does not follow it;
 *  - left / right arrow keys when the row has focus;
 *  - a progress bar whose thumb is the visible share of the row and moves with
 *    it, and which can be clicked to jump.
 * Nothing here is a carousel library.
 */
export const SolutionCards: React.FC<{ cards: SolutionCard[] }> = ({ cards }) => {
  const track = useRef<HTMLDivElement>(null);
  const bar = useRef<HTMLDivElement>(null);
  const [edge, setEdge] = useState({ start: true, end: false });
  const [thumb, setThumb] = useState({ left: 0, width: 30 });
  const [dragging, setDragging] = useState(false);

  const sync = useCallback(() => {
    const el = track.current;
    if (!el) return;
    const max = el.scrollWidth - el.clientWidth;
    setEdge({ start: el.scrollLeft <= 4, end: el.scrollLeft >= max - 4 });
    const width = Math.min(100, (el.clientWidth / el.scrollWidth) * 100);
    const left = max > 0 ? (el.scrollLeft / max) * (100 - width) : 0;
    setThumb({ left, width });
  }, []);

  useEffect(() => {
    sync();
    const el = track.current;
    if (!el) return;
    el.addEventListener('scroll', sync, { passive: true });
    window.addEventListener('resize', sync);
    return () => {
      el.removeEventListener('scroll', sync);
      window.removeEventListener('resize', sync);
    };
  }, [sync]);

  const step = () => {
    const card = track.current?.querySelector<HTMLElement>('.sl-card');
    return (card?.offsetWidth ?? 360) + 20;
  };
  const nudge = (dir: 1 | -1) => track.current?.scrollBy({ left: dir * step(), behavior: 'smooth' });

  // mouse drag: touch and pens already scroll natively
  const drag = useRef({ x: 0, left: 0, moved: 0, active: false });
  const onDown = (e: React.PointerEvent) => {
    if (e.pointerType !== 'mouse' || e.button !== 0) return;
    const el = track.current;
    if (!el) return;
    drag.current = { x: e.clientX, left: el.scrollLeft, moved: 0, active: true };
  };
  const onMove = (e: React.PointerEvent) => {
    const d = drag.current;
    const el = track.current;
    if (!d.active || !el) return;
    d.moved = Math.max(d.moved, Math.abs(e.clientX - d.x));
    if (d.moved > 5) {
      if (!dragging) setDragging(true);
      el.scrollLeft = d.left - (e.clientX - d.x);
    }
  };
  const onUp = () => {
    const d = drag.current;
    if (!d.active) return;
    d.active = false;
    if (dragging) {
      setDragging(false);
      // let the snap settle on the nearest card
      track.current?.scrollBy({ left: 0.1, behavior: 'smooth' });
    }
  };
  const onClickCapture = (e: React.MouseEvent) => {
    if (drag.current.moved > 5) {
      e.preventDefault();
      e.stopPropagation();
      drag.current.moved = 0;
    }
  };
  const onKey = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowRight') { e.preventDefault(); nudge(1); }
    if (e.key === 'ArrowLeft') { e.preventDefault(); nudge(-1); }
  };
  const onBar = (e: React.MouseEvent) => {
    const el = track.current;
    const b = bar.current;
    if (!el || !b) return;
    const r = b.getBoundingClientRect();
    const t = (e.clientX - r.left) / r.width;
    el.scrollTo({ left: t * (el.scrollWidth - el.clientWidth), behavior: 'smooth' });
  };

  return (
    <>
      <div className="sl-arrows">
        <button type="button" className="sl-arrow" onClick={() => nudge(-1)} disabled={edge.start} aria-label="Previous">
          <svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="M10 3 5 8l5 5" /></svg>
        </button>
        <button type="button" className="sl-arrow" onClick={() => nudge(1)} disabled={edge.end} aria-label="Next">
          <svg viewBox="0 0 16 16" width="14" height="14" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d="m6 3 5 5-5 5" /></svg>
        </button>
      </div>
      <div
        className={`sl-track${dragging ? ' is-dragging' : ''}`}
        ref={track}
        role="list"
        tabIndex={0}
        aria-label="Solutions by team. Use the left and right arrow keys to move."
        onPointerDown={onDown}
        onPointerMove={onMove}
        onPointerUp={onUp}
        onPointerLeave={onUp}
        onClickCapture={onClickCapture}
        onKeyDown={onKey}
        data-rv-group
      >
        {cards.map((c) => (
          <article className="sl-card" role="listitem" key={c.title} data-rv="up" data-rv-item>
            <h3>{c.title}</h3>
            <p>{c.text}</p>
            <a className="sl-more" href={c.href} draggable={false}>
              Learn more
              <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true"><path d="m6 3 5 5-5 5" /></svg>
            </a>
            <div className="sl-logos" aria-label="Works with">
              {c.logos.map((l, i) => (
                // eslint-disable-next-line @next/next/no-img-element
                <img key={l.name} src={l.src} alt={l.name} loading="lazy" draggable={false} style={{ '--n': i } as React.CSSProperties} />
              ))}
            </div>
          </article>
        ))}
      </div>
      <div className="sl-progress" ref={bar} onClick={onBar} aria-hidden="true">
        <i style={{ left: `${thumb.left}%`, width: `${thumb.width}%` }} />
      </div>
    </>
  );
};
