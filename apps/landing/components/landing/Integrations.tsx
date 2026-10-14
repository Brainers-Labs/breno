import React from 'react';
import { ConnectorSlider } from './connectors/ConnectorSlider';
import { BRINGS_KNOWLEDGE_IN } from './connectors/data';

/**
 * The connectors section. The numbers come from the product's own catalog, not
 * from a wish: the app's catalog lists more than 1,000 apps (Nango's provider
 * list), and seven of them bring knowledge in today (the API's native syncs).
 * Every other app connects only, and can be requested from inside the app.
 * scripts/check-connectors.mjs verifies the slider, the count and the seven.
 */
export const Integrations: React.FC = () => {
  return (
    <section className="section section-alt" id="integrations">
      <div className="container">
        <p className="eyebrow reveal">
          <span className="eyebrow-line">INTEGRATIONS</span>
        </p>
        <h2 className="h2 reveal">Intelligence That Works With Your Stack</h2>
        <p className="section-sub reveal">
          Browse a catalog of more than 1,000 apps. {BRINGS_KNOWLEDGE_IN.slice(0, -1).join(', ')} and{' '}
          {BRINGS_KNOWLEDGE_IN[BRINGS_KNOWLEDGE_IN.length - 1]} bring knowledge in today, and any other app can be
          requested.
        </p>

        <div className="reveal">
          <ConnectorSlider />
        </div>
      </div>
    </section>
  );
};
