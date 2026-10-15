'use client';

import { useEffect, useState } from 'react';

/**
 * The pill under the hero: jumps to a section and marks the one in view. It
 * sticks below the site's navigation once the hero has scrolled past.
 */
export const SectionNav: React.FC<{ items: { id: string; label: string }[] }> = ({ items }) => {
  const [active, setActive] = useState(items[0]?.id);

  useEffect(() => {
    if (typeof IntersectionObserver === 'undefined') return;
    const seen = new Map<string, number>();
    const io = new IntersectionObserver(
      (entries) => {
        entries.forEach((e) => seen.set(e.target.id, e.isIntersecting ? e.intersectionRatio : 0));
        const top = [...seen.entries()].sort((a, b) => b[1] - a[1])[0];
        if (top && top[1] > 0) setActive(top[0]);
      },
      { rootMargin: '-20% 0px -55% 0px', threshold: [0, 0.2, 0.6, 1] },
    );
    items.forEach((i) => {
      const el = document.getElementById(i.id);
      if (el) io.observe(el);
    });
    return () => io.disconnect();
  }, [items]);

  return (
    <nav className="pr-pill" aria-label="On this page">
      {items.map((i) => (
        <a key={i.id} href={`#${i.id}`} aria-current={active === i.id ? 'true' : undefined}>
          {i.label}
        </a>
      ))}
    </nav>
  );
};

export default SectionNav;
