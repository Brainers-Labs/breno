'use client';

import React from 'react';
import Link from 'next/link';
import { APP_URL } from '@/lib/site';

interface SolutionItem {
  title: string;
  desc: string;
  link: string;
  linkText: string;
  /** The Capabilities tab this card opens, if it is a pointer into the page. */
  tab?: 'engineering' | 'operations' | 'leadership';
  isDark?: boolean;
  icon: React.ReactNode;
}

const SOLUTIONS: SolutionItem[] = [
  {
    title: 'Technology & Engineering',
    desc: 'Keep architecture decisions (ADRs) and the issues and threads behind them, so the reasoning outlives the people.',
    link: '#usecases',
    linkText: 'See it in action →',
    tab: 'engineering',
    icon: (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M16 18l6-6-6-6M8 6l-6 6 6 6" />
      </svg>
    ),
  },
  {
    title: 'Financial Services',
    desc: 'Keep the reasoning behind investment and compliance decisions, with its sources, as analysts come and go.',
    link: '#usecases',
    linkText: 'See it in action →',
    tab: 'leadership',
    icon: (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M3 20h18" />
        <path d="M6 20v-7" />
        <path d="M12 20V9" />
        <path d="M18 20V4" />
      </svg>
    ),
  },
  {
    title: 'Legal & Compliance',
    desc: 'Ask across contracts, filings and past decisions, and get answers that cite the exact source.',
    link: '#usecases',
    linkText: 'See it in action →',
    tab: 'engineering',
    icon: (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8l-5-5z" />
        <path d="M14 3v5h5" />
        <path d="M9 13h6M9 17h4" />
      </svg>
    ),
  },
  {
    title: 'Healthcare & Life Sciences',
    desc: 'Keep the history of why research protocols and studies changed, with the sources behind each decision.',
    link: '#usecases',
    linkText: 'See it in action →',
    tab: 'leadership',
    icon: (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <rect x="3" y="3" width="18" height="18" rx="5" />
        <path d="M12 8v8M8 12h8" />
      </svg>
    ),
  },
  {
    title: 'Insurance',
    desc: 'Keep underwriting rules and the reasons behind policy exceptions, with the sources behind each one.',
    link: '#usecases',
    linkText: 'See it in action →',
    tab: 'leadership',
    icon: (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M12 3a9 9 0 0 1 9 9H3a9 9 0 0 1 9-9z" />
        <path d="M12 12v5a2 2 0 0 0 4 0" />
        <path d="M12 3v2" />
      </svg>
    ),
  },
  {
    title: 'Government & Public Sector',
    desc: 'Keep policy history and the reasoning behind it, with access set per item.',
    link: '#usecases',
    linkText: 'See it in action →',
    tab: 'leadership',
    icon: (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M12 3l9 6H3l9-6z" />
        <path d="M5 9v9M9.7 9v9M14.3 9v9M19 9v9" />
        <path d="M3 21h18" />
      </svg>
    ),
  },
  {
    title: 'Enterprise Operations',
    desc: 'Keep vendor contracts, negotiations and playbooks when the people who ran them move on.',
    link: '#usecases',
    linkText: 'See it in action →',
    tab: 'operations',
    icon: (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M3 21V9l6 4V9l6 4V9l6 4v8z" />
        <path d="M3 21h18" />
        <path d="M17 6V3h3v6" />
      </svg>
    ),
  },
  {
    title: 'Private deployment',
    desc: 'Breno runs in the cloud today, with each workspace isolated. Private deployments are on the roadmap, and we would like to hear what you need.',
    link: '/contact',
    linkText: 'Tell us what you need →',
    isDark: true,
    icon: (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M5 12h14" />
        <path d="M13 6l6 6-6 6" />
      </svg>
    ),
  },
];

export const Solutions: React.FC = () => {
  return (
    <section className="section" id="solutions">
      <div className="container">
        <p className="eyebrow reveal">SOLUTIONS</p>
        <h2 className="h2 reveal">Grounded in Your Industry&apos;s Reality</h2>
        <p className="section-sub reveal">
          Wherever decisions and context are lost when people move on, Breno keeps them with their sources.
        </p>

        <div className="sol-grid">
          {SOLUTIONS.map((sol, index) => (
            <article
              key={index}
              className={`sol-card ${sol.isDark ? 'sol-dark' : ''} reveal`}
              data-theme={sol.isDark ? 'dark' : undefined}
            >
              <span className="sol-ico" aria-hidden="true">
                {sol.icon}
              </span>
              <h3>{sol.title}</h3>
              <p>{sol.desc}</p>
              {sol.link.startsWith('#') ? (
                <a
                  href={sol.link}
                  className="sol-link"
                  onClick={() => {
                    if (sol.tab) window.dispatchEvent(new CustomEvent('breno:usecase', { detail: sol.tab }));
                  }}
                >
                  {sol.linkText}
                </a>
              ) : (
                <Link href={sol.link} className="sol-link">
                  {sol.linkText}
                </Link>
              )}
            </article>
          ))}
        </div>
      </div>
    </section>
  );
};
