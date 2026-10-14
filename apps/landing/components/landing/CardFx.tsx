'use client';

import { useEffect } from 'react';

/**
 * Pointer effects for cards, shared by the pages that have them.
 *
 * Every card matching SPOT gets a soft light that follows the pointer across it
 * (a child `.fx-spot` positioned by --mx / --my), and the ones matching TILT
 * also lean a few degrees toward it (--rx / --ry). Both are set on one
 * delegated listener, so adding a card to a page is only adding the class.
 *
 * Fine pointers only: on touch there is no hover to follow, and a tilt that
 * fights a scroll gesture is worse than none. Reduced motion gets neither.
 */
const SPOT = '.sl-card, .sl-feat, .bento-card, .sec-card, .ab-card';
const TILT = '.sl-card';
const MAX_TILT = 4; // degrees

export const CardFx: React.FC = () => {
  useEffect(() => {
    const fine = window.matchMedia('(hover: hover) and (pointer: fine)');
    const calm = window.matchMedia('(prefers-reduced-motion: reduce)');
    if (!fine.matches || calm.matches) return;

    const prepared = new WeakSet<Element>();
    const prepare = (card: Element) => {
      if (prepared.has(card)) return;
      prepared.add(card);
      const spot = document.createElement('span');
      spot.className = 'fx-spot';
      spot.setAttribute('aria-hidden', 'true');
      card.appendChild(spot);
      card.setAttribute('data-fx', '');
    };
    document.querySelectorAll(SPOT).forEach(prepare);

    let frame = 0;
    const onMove = (e: PointerEvent) => {
      const card = (e.target as Element | null)?.closest?.(SPOT) as HTMLElement | null;
      if (!card) return;
      prepare(card);
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const r = card.getBoundingClientRect();
        const x = e.clientX - r.left;
        const y = e.clientY - r.top;
        card.style.setProperty('--mx', `${x}px`);
        card.style.setProperty('--my', `${y}px`);
        if (card.matches(TILT)) {
          card.style.setProperty('--ry', `${((x / r.width - 0.5) * 2 * MAX_TILT).toFixed(2)}deg`);
          card.style.setProperty('--rx', `${(-(y / r.height - 0.5) * 2 * MAX_TILT).toFixed(2)}deg`);
        }
      });
    };
    const onLeave = (e: PointerEvent) => {
      const card = (e.target as Element | null)?.closest?.(SPOT) as HTMLElement | null;
      if (!card || card.contains(e.relatedTarget as Node | null)) return;
      card.style.removeProperty('--rx');
      card.style.removeProperty('--ry');
    };

    document.addEventListener('pointermove', onMove, { passive: true });
    document.addEventListener('pointerout', onLeave, { passive: true });
    return () => {
      cancelAnimationFrame(frame);
      document.removeEventListener('pointermove', onMove);
      document.removeEventListener('pointerout', onLeave);
    };
  }, []);

  return null;
};
