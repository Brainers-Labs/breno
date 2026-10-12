import React from 'react';
import Link from 'next/link';
import { APP_URL } from '@/lib/site';

interface SolutionItem {
  title: string;
  desc: string;
  link: string;
  linkText: string;
  isDark?: boolean;
  icon: React.ReactNode;
}

const SOLUTIONS: SolutionItem[] = [
  {
    title: 'Technology & Engineering',
    desc: 'Preserve architecture decisions (ADRs), link PR debates to system specs, and eliminate knowledge loss.',
    link: '#usecases',
    linkText: 'Explore engineering context →',
    icon: (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M16 18l6-6-6-6M8 6l-6 6 6 6" />
      </svg>
    ),
  },
  {
    title: 'Financial Services',
    desc: 'Audit trails for financial models, track compliance rationales, and preserve thesis context across analysts.',
    link: '#usecases',
    linkText: 'Explore finance solutions →',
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
    desc: 'Cross-reference regulatory filings, contract variations, and historical precedents with source citations.',
    link: '#usecases',
    linkText: 'Explore legal intelligence →',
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
    desc: 'Document clinical protocol decisions and maintain institutional memory across research trials.',
    link: '#usecases',
    linkText: 'Explore healthcare memory →',
    icon: (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <rect x="3" y="3" width="18" height="18" rx="5" />
        <path d="M12 8v8M8 12h8" />
      </svg>
    ),
  },
  {
    title: 'Insurance',
    desc: 'Reconstruct claims decisions, underwriting policies, and policy exception records with complete audit lineage.',
    link: '#usecases',
    linkText: 'Explore insurance memory →',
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
    desc: 'Maintain public record continuity, policy development history, and strict multi-classification security.',
    link: '#usecases',
    linkText: 'Explore public sector →',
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
    desc: 'Retain vendor negotiations, operational playbooks, and key vendor contracts through personnel turnover.',
    link: '#usecases',
    linkText: 'Explore operations →',
    icon: (
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M3 21V9l6 4V9l6 4V9l6 4v8z" />
        <path d="M3 21h18" />
        <path d="M17 6V3h3v6" />
      </svg>
    ),
  },
  {
    title: 'Custom Enterprise Deployment',
    desc: 'Deploy on dedicated VPC or fully air-gapped infrastructure with customer-managed keys.',
    link: '#cta',
    linkText: 'Talk to an Architect →',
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
        <p className="eyebrow center reveal">SOLUTIONS</p>
        <h2 className="h2 center reveal">Grounded in Your Industry&apos;s Reality</h2>
        <p className="section-sub center reveal">
          Breno protects organizations from institutional amnesia and powers governed intelligence across every complex discipline.
        </p>

        <div className="sol-grid">
          {SOLUTIONS.map((sol, index) => (
            <article
              key={index}
              className={`sol-card ${sol.isDark ? 'sol-dark' : ''} reveal`}
            >
              <span className="sol-ico" aria-hidden="true">
                {sol.icon}
              </span>
              <h3>{sol.title}</h3>
              <p>{sol.desc}</p>
              {sol.link.startsWith('#') ? (
                <a href={sol.link} className="sol-link">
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
