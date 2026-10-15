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
 * 2. Depth on scroll, never on the pointer: see the scroll block below.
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

    // scroll depth: one frame-throttled handler writes the page's scroll into --sc (for the hero's
    // layers, which rise faster than the page, the nearer ones more) and, for every element that
    // wants it, how far through the window that element is (--p, 0 entering at the bottom, 1
    // leaving at the top). CSS does the moving; nothing here touches layout.
    const scrub = Array.from(root.querySelectorAll<HTMLElement>('[data-scrub]'));
    let sf = 0;
    const paint = () => {
      sf = 0;
      const vh = window.innerHeight;
      root.style.setProperty('--sc', String(Math.min(window.scrollY, vh * 1.2).toFixed(0)));
      scrub.forEach((el) => {
        const r = el.getBoundingClientRect();
        if (r.bottom < -80 || r.top > vh + 80) return;
        const p = 1 - (r.top + r.height) / (vh + r.height);
        el.style.setProperty('--p', Math.min(1, Math.max(0, p)).toFixed(3));
      });
    };
    const onScroll = () => {
      if (!sf) sf = requestAnimationFrame(paint);
    };
    if (!calm) {
      paint();
      window.addEventListener('scroll', onScroll, { passive: true });
      window.addEventListener('resize', onScroll);
    }

    return () => {
      io.disconnect();
      window.removeEventListener('scroll', onScroll);
      window.removeEventListener('resize', onScroll);
      cancelAnimationFrame(sf);
    };
  }, []);

  return null;
};
