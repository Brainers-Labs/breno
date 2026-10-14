'use client';

import { useEffect } from 'react';

/**
 * The motion for /solutions, in one place.
 *
 * 1. Arrival. Everything marked [data-rv] starts hidden (the page renders with
 *    data-motion="pre") and is let in, one element at a time, as it scrolls into
 *    view. Siblings inside one [data-rv-group] are staggered by their position
 *    (--i), so a row of cards arrives as a wave and a feature row arrives as its
 *    parts. Elements already on screen when the page loads go first, which is the
 *    hero's sequence.
 * 2. Depth in the hero. The floating cards sit in layers; the pointer moves each
 *    layer by its own depth (--depth), so they separate the way real objects do.
 *
 * Reduced motion, a missing IntersectionObserver or a script that never runs all
 * end in the same place: everything visible, nothing moving. (<noscript> in the
 * page covers the last one.)
 */
export const SolutionsMotion: React.FC = () => {
  useEffect(() => {
    const root = document.querySelector<HTMLElement>('.sl');
    if (!root) return;

    const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const items = Array.from(root.querySelectorAll<HTMLElement>('[data-rv]'));

    // position within its group, for the stagger
    root.querySelectorAll<HTMLElement>('[data-rv-group]').forEach((g) => {
      Array.from(g.querySelectorAll<HTMLElement>(':scope > [data-rv], :scope [data-rv-item]')).forEach((el, i) => {
        el.style.setProperty('--i', String(i));
      });
    });

    // .is-in starts an arrival; .is-done, once it has played, drops the stagger
    // delay so hover and tilt on the same element respond at once.
    const reveal = (el: Element) => {
      el.classList.add('is-in');
      window.setTimeout(() => el.classList.add('is-done'), 2400);
    };

    if (calm || typeof IntersectionObserver === 'undefined') {
      items.forEach((el) => el.classList.add('is-in', 'is-done'));
      root.dataset.motion = 'off';
      return;
    }

    root.dataset.motion = 'on';
    const io = new IntersectionObserver(
      (entries) => {
        entries.forEach((e) => {
          if (!e.isIntersecting) return;
          (byTarget.get(e.target) ?? [e.target]).forEach(reveal);
          io.unobserve(e.target);
        });
      },
      { threshold: 0.14, rootMargin: '0px 0px -6% 0px' },
    );
    // An element that is clipped away until it arrives (the ribbon) has no
    // visible area, so the observer would never see it: it arrives with its
    // parent instead.
    const byTarget = new Map<Element, Element[]>();
    items.forEach((el) => {
      const target = el.dataset.rv === 'ribbon' && el.parentElement ? el.parentElement : el;
      byTarget.set(target, [...(byTarget.get(target) ?? []), el]);
      io.observe(target);
    });

    // hero parallax, fine pointers only
    const fine = window.matchMedia('(hover: hover) and (pointer: fine)').matches;
    const stage = root.querySelector<HTMLElement>('.sl-stage');
    let frame = 0;
    const onMove = (e: PointerEvent) => {
      if (!stage) return;
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => {
        const r = stage.getBoundingClientRect();
        if (r.bottom < 0 || r.top > window.innerHeight) return;
        const px = (e.clientX - (r.left + r.width / 2)) / window.innerWidth;
        const py = (e.clientY - (r.top + r.height / 2)) / window.innerHeight;
        stage.style.setProperty('--px', px.toFixed(3));
        stage.style.setProperty('--py', py.toFixed(3));
      });
    };
    if (fine && stage) window.addEventListener('pointermove', onMove, { passive: true });

    return () => {
      io.disconnect();
      cancelAnimationFrame(frame);
      window.removeEventListener('pointermove', onMove);
    };
  }, []);

  return null;
};
