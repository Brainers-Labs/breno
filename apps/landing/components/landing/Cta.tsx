import React from 'react';
import { APP_URL } from '@/lib/site';

export const Cta: React.FC = () => {
  return (
    <section className="cta" id="cta">
      <div className="cta-glow" aria-hidden="true"></div>
      <div className="container cta-inner">
        <p className="eyebrow eyebrow-light center reveal">GET STARTED</p>
        <h2 className="h2 h2-light center reveal">
          Start Keeping What You
          <br />
          Already Know
        </h2>
        <p className="section-sub sub-light center reveal">
          Connect your tools in minutes and see how Breno builds a persistent intelligence layer for your organization.
        </p>
        <div className="hero-cta reveal">
          <a href={`${APP_URL}/register`} className="btn btn-white btn-lg">
            Start Free
          </a>
          <a href="/contact" className="btn btn-outline btn-lg">
            Schedule Architecture Demo
          </a>
        </div>
      </div>
    </section>
  );
};
