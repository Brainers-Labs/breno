import React from 'react';
import { BrandMark } from './BrandMark';

export const Integrations: React.FC = () => {
  return (
    <section className="section section-alt" id="integrations">
      <div className="container">
        <p className="eyebrow center reveal">
          <span className="eyebrow-line">INTEGRATIONS</span>
        </p>
        <h2 className="h2 center reveal">Intelligence That Works With Your Stack</h2>
        <p className="section-sub center reveal">
          With 100+ native connectors, Breno ingests discussions, documents, and code from the
          tools your teams already use every day—surfacing context right where work happens.
        </p>

        <div className="int-hexes reveal" aria-label="Integrations">
          <div className="hexw">
            <div className="hex" title="Google Drive">
              <div className="hex-in">
                <img
                  src="/assets/logos/googledrive.svg"
                  alt="Google Drive logo"
                  loading="lazy"
                />
              </div>
            </div>
          </div>
          <div className="hexw">
            <div className="hex" title="SharePoint">
              <div className="hex-in">
                <img src="/assets/logos/sharepoint.svg" alt="SharePoint logo" loading="lazy" />
              </div>
            </div>
          </div>
          <div className="hexw">
            <div className="hex" title="Asana">
              <div className="hex-in">
                <img src="/assets/logos/asana.svg" alt="Asana logo" loading="lazy" />
              </div>
            </div>
          </div>
          <div className="hexw">
            <div className="hex hex-brand hex-xl">
              <div className="hex-in">
                <BrandMark dark />
              </div>
            </div>
          </div>
          <div className="hexw">
            <div className="hex" title="Slack">
              <div className="hex-in">
                <img src="/assets/logos/slack.svg" alt="Slack logo" loading="lazy" />
              </div>
            </div>
          </div>
          <div className="hexw">
            <div className="hex" title="Salesforce">
              <div className="hex-in">
                <img src="/assets/logos/salesforce.svg" alt="Salesforce logo" loading="lazy" />
              </div>
            </div>
          </div>
          <div className="hexw">
            <div className="hex" title="Snowflake">
              <div className="hex-in">
                <img src="/assets/logos/snowflake.svg" alt="Snowflake logo" loading="lazy" />
              </div>
            </div>
          </div>
        </div>
      </div>
    </section>
  );
};
