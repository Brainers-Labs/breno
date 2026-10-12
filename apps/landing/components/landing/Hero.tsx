import React from 'react';
import { StudioMockup } from './StudioMockup';
import { APP_URL } from '@/lib/site';

export const Hero: React.FC = () => {
  return (
    <section className="hero">
      <div className="hero-bg" aria-hidden="true"></div>
      <div className="container hero-inner">
        <h1 className="hero-title reveal">
          <span className="hl-accent">Organizational Intelligence,</span> <br />
          that stays with you.
        </h1>
        <p className="hero-sub reveal d1">
          Breno connects across your tools to preserve institutional context, resolve decisions,
          <br className="hide-mobile" /> and power autonomous reasoning with zero data lock-in.
        </p>
        <div className="hero-cta reveal d2">
          <a href={`${APP_URL}/register`} className="btn btn-dark btn-lg">
            Start Free
          </a>
          <a href="#platform" className="btn btn-light btn-lg">
            Explore the Platform
          </a>
        </div>
      </div>

      {/* Interactive Mockup */}
      <StudioMockup />
    </section>
  );
};
