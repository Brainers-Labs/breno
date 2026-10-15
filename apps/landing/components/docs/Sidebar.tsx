'use client';

import { usePathname } from 'next/navigation';
import React from 'react';

type Section = { id: string; title: string; items: { slug: string; title: string }[] };

/**
 * The documentation's navigation: every section, every page, always in the page
 * source (so it works without script and a crawler sees all of it). Each section
 * is a native <details>; the one holding the page you are on is open and its
 * link is marked, the rest stay as the reader leaves them.
 */
export const Sidebar: React.FC<{ sections: Section[] }> = ({ sections }) => {
  const path = usePathname() ?? '';
  const current = path.replace(/^\/docs\/?/, '').replace(/\/$/, '');
  return (
    <nav id="dx-side" className="dx-side" aria-label="Documentation">
      <a className={`dx-side__home${current === '' ? ' is-current' : ''}`} href="/docs">Overview</a>
      {sections.map((s) => {
        const holds = s.items.some((i) => i.slug === current);
        return (
          <details key={s.id} open={holds || undefined} className="dx-side__group">
            <summary>{s.title}</summary>
            <ul>
              {s.items.map((i) => (
                <li key={i.slug}>
                  <a href={`/docs/${i.slug}`} aria-current={i.slug === current ? 'page' : undefined} className={i.slug === current ? 'is-current' : ''}>{i.title}</a>
                </li>
              ))}
            </ul>
          </details>
        );
      })}
    </nav>
  );
};
