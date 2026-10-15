import React from 'react';
import { APP_URL, CONTACT_EMAIL } from '@/lib/site';
import { Icon } from './dashboard/icons';
import './cta/cta.css';

/**
 * The closing call to action: one floating, animated panel in the app's dark
 * theme. Every line of copy is something the product does today: cited answers,
 * meetings turned into checklists, decisions with reasons, and export.
 */
export const Cta: React.FC = () => {
  return (
    <section className="cta" id="cta">
      <div className="container">
        <div className="cta-card reveal" data-theme="dark">
          <div className="cta-bg" aria-hidden="true">
            <span className="cta-blob cta-blob--violet" />
            <span className="cta-blob cta-blob--warm" />
            <span className="cta-grid" />
          </div>

          <p className="eyebrow">GET STARTED</p>
          <h2 className="cta-title">
            Stop losing what
            <br />
            your team <span className="cta-title__accent">already knows</span>
          </h2>
          <p className="cta-sub">
            Connect Slack, Drive, GitHub and more, then ask your first question and see the sources behind the answer.
          </p>
          <div className="cta-actions">
            <a href={`${APP_URL}/register`} className="cta-btn">
              Start free
              <Icon name="arrow-right" size={18} />
            </a>
            <a href="/contact" className="cta-btn cta-btn--ghost">Contact us</a>
          </div>
          <p className="cta-mail">Or write to <a href={`mailto:${CONTACT_EMAIL}`}>{CONTACT_EMAIL}</a></p>
          <div className="cta-proof">
            <span><Icon name="check" size={14} /> Free to start</span>
            <span><Icon name="check" size={14} /> Every answer cites its source</span>
            <span><Icon name="check" size={14} /> Export everything, any time</span>
          </div>
        </div>
      </div>
    </section>
  );
};
