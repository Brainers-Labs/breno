'use client';

import { useEffect } from 'react';

/**
 * The motion for /pricing.
 *
 * Arrival: everything marked [data-rv] starts a little low and blurred and is
 * let in as it scrolls into view, siblings inside one [data-rv-group] staggered
 * by position (--i), so a row of packs or features arrives as a wave.
 *
 * Depth: one frame-throttled scroll handler writes the page's scroll into --sc
 * and, for each [data-scrub] element, how far it has travelled through the
 * window into --p. CSS turns those into small counter-movements (the hero's
 * cards float up against the page, the ribbon drifts down, feature groups
 * settle), so nothing here touches layout.
 *
 * Reduced motion, no IntersectionObserver, or no script: everything visible and
 * still. (The page renders data-motion="pre"; a <noscript> rule covers the last.)
 */
export const PricingMotion: React.FC = () => {
  useEffect(() => {
    const root = document.querySelector<HTMLElement>('.pr');
    if (!root) return;
    const calm = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const items = Array.from(root.querySelectorAll<HTMLElement>('[data-rv]'));

    root.querySelectorAll<HTMLElement>('[data-rv-group]').forEach((g) => {
      Array.from(g.querySelectorAll<HTMLElement>(':scope > [data-rv]')).forEach((el, i) => el.style.setProperty('--i', String(i)));
    });

    if (calm || typeof IntersectionObserver === 'undefined') {
      items.forEach((el) => el.classList.add('is-in'));
      root.dataset.motion = 'off';
      return;
    }
    root.dataset.motion = 'on';

    const io = new IntersectionObserver(
      (entries) =>
        entries.forEach((e) => {
          if (!e.isIntersecting) return;
          e.target.classList.add('is-in');
          io.unobserve(e.target);
        }),
      { threshold: 0.12, rootMargin: '0px 0px -6% 0px' },
    );
    items.forEach((el) => io.observe(el));

    const scrub = Array.from(root.querySelectorAll<HTMLElement>('[data-scrub]'));
    let raf = 0;
    const paint = () => {
      raf = 0;
      const vh = window.innerHeight;
      root.style.setProperty('--sc', String(Math.min(window.scrollY, vh * 1.2).toFixed(0)));
      scrub.forEach((el) => {
        const r = el.getBoundingClientRect();
        if (r.bottom < -80 || r.top > vh + 80) return;
        el.style.setProperty('--p', Math.min(1, Math.max(0, 1 - (r.top + r.height) / (vh + r.height))).toFixed(3));
      });
    };
    const onScroll = () => {
      if (!raf) raf = requestAnimationFrame(paint);
    };
    paint();
    window.addEventListener('scroll', onScroll, { passive: true });
    window.addEventListener('resize', onScroll);
    return () => {
      io.disconnect();
      window.removeEventListener('scroll', onScroll);
      window.removeEventListener('resize', onScroll);
      if (raf) cancelAnimationFrame(raf);
    };
  }, []);
  return null;
};

export default PricingMotion;
