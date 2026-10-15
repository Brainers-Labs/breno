'use client';

import { useEffect, useRef } from 'react';

/**
 * Round tiles for the tools Breno works with, drifting at different speeds as
 * the page is scrolled: nearer ones (larger) move more, farther ones less, so
 * the field has depth. Each also bobs on its own slow cycle. The scroll motion
 * is written straight to the elements' --sy so scrolling never re-renders, and
 * is dropped for reduced motion.
 */
export interface Bubble {
  src: string;
  name: string;
  x: number; // % from the left
  y: number; // % from the top
  size: number; // px at desktop
  speed: number; // px of travel per viewport of scroll
}

export const Bubbles: React.FC<{ items: Bubble[] }> = ({ items }) => {
  const host = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const el = host.current;
    if (!el || window.matchMedia('(prefers-reduced-motion: reduce)').matches) return;
    const nodes = Array.from(el.querySelectorAll<HTMLElement>('[data-speed]'));
    let raf = 0;
    const paint = () => {
      raf = 0;
      const r = el.getBoundingClientRect();
      const vh = window.innerHeight;
      // -1 when the field is entering at the bottom of the window, +1 when it has left at the top
      const p = (vh / 2 - (r.top + r.height / 2)) / vh;
      nodes.forEach((n) => n.style.setProperty('--sy', `${(p * Number(n.dataset.speed)).toFixed(1)}px`));
    };
    const onScroll = () => {
      if (!raf) raf = requestAnimationFrame(paint);
    };
    paint();
    window.addEventListener('scroll', onScroll, { passive: true });
    window.addEventListener('resize', onScroll);
    return () => {
      window.removeEventListener('scroll', onScroll);
      window.removeEventListener('resize', onScroll);
      if (raf) cancelAnimationFrame(raf);
    };
  }, []);

  return (
    <div className="sl-bub" ref={host} aria-hidden="true">
      {items.map((b, i) => (
        <span
          key={b.name}
          className="sl-bub__b"
          data-speed={b.speed}
          style={{ left: `${b.x}%`, top: `${b.y}%`, '--s': `${b.size}px`, '--bob': `${6 + (i % 4)}s`, '--del': `${-i * 0.9}s` } as React.CSSProperties}
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src={b.src} alt="" width={b.size * 0.5} height={b.size * 0.5} loading="lazy" />
        </span>
      ))}
    </div>
  );
};

export default Bubbles;
