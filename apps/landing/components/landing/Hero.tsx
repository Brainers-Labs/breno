import React from 'react';
import { DashboardPreview } from './dashboard/DashboardPreview';
import { TypewriterTitle } from './TypewriterTitle';
import { APP_URL } from '@/lib/site';

export const Hero: React.FC = () => {
  return (
    <section className="hero">
      <div className="hero-bg" aria-hidden="true"></div>
      <div className="container hero-inner" data-typing="">
        <TypewriterTitle />
        <p className="hero-sub reveal d1">
          Breno connects across your tools to preserve institutional context, resolve decisions, and power autonomous reasoning with zero data lock-in.
        </p>
        <div className="hero-cta reveal d2">
          <a href={`${APP_URL}/register`} className="hero-btn hero-btn--primary">
            <span>Start Free</span>
            <span className="hero-btn__icon" aria-hidden="true">
              <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <path d="M5 12h14M13 6l6 6-6 6" />
              </svg>
            </span>
          </a>
          <a href="#platform" className="hero-btn hero-btn--ghost">
            <span>Explore the Platform</span>
            <span className="hero-btn__icon" aria-hidden="true">
              <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                <path d="M12 5v14M6 13l6 6 6-6" />
              </svg>
            </span>
          </a>
        </div>
      </div>

      {/* A faithful, interactive copy of the app's Home screen */}
      <DashboardPreview />
    </section>
  );
};
