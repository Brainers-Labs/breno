'use client';

import React, { useEffect, useState } from 'react';

/**
 * "On this page": the developer hub's contents rail. The current section is
 * marked as the reader scrolls (with aria-current), and every entry is a real
 * link to a real heading, so it works with no script at all.
 */
export const DevRail: React.FC<{ items: { id: string; title: string }[] }> = ({ items }) => {
  const [active, setActive] = useState(items[0]?.id ?? '');
  useEffect(() => {
    const els = items.map((s) => document.getElementById(s.id)).filter(Boolean) as HTMLElement[];
    if (!els.length) return;
    // the current section is the last one whose top has passed the header
    const update = () => {
      let cur = els[0].id;
      for (const el of els) if (el.getBoundingClientRect().top <= 140) cur = el.id;
      setActive(cur);
    };
    update();
    window.addEventListener('scroll', update, { passive: true });
    window.addEventListener('resize', update);
    return () => {
      window.removeEventListener('scroll', update);
      window.removeEventListener('resize', update);
    };
  }, [items]);
  return (
    <nav className="dev-rail" aria-label="On this page">
      <p>On this page</p>
      <ul>
        {items.map((s) => (
          <li key={s.id}>
            <a href={`#${s.id}`} aria-current={active === s.id ? 'true' : undefined}>{s.title}</a>
          </li>
        ))}
      </ul>
    </nav>
  );
};

export default DevRail;
