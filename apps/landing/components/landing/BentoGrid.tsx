'use client';

import React from 'react';
import { BrandMark } from './BrandMark';
import { IngestionPreview } from './ingestion/IngestionPreview';
import { WorkspacePreview } from './workspace/WorkspacePreview';
import { SecurityPreview } from './security/SecurityPreview';
import { ReviewPreview } from './review/ReviewPreview';
import { VersionPreview } from './versions/VersionPreview';
import { PortabilityPreview } from './portability/PortabilityPreview';

export const BentoGrid: React.FC = () => {
  return (
    <section className="section" id="platform">
      <div className="container">
        <p className="eyebrow eyebrow-line reveal">ORGANIZATIONAL MEMORY</p>
        <h2 className="h2 reveal">
          One memory for everything
          <br />
          your team knows
        </h2>
        <p className="section-sub reveal">
          Breno captures knowledge from your tools as it changes, keeps every version and where it came from, and answers with citations you can check.
        </p>

        <div className="bento-grid">
          {/* 1. Capture from every tool: the product's own Sources, Knowledge and Ask screens */}
          <article className="bento-card b-12 reveal">
            <div className="bento-head">
              <h3>Capture from every tool, continuously</h3>
              <p>Connect the tools where your knowledge lives. Breno keeps what changes and shows where every piece came from.</p>
            </div>
            <div className="bento-viz bviz-ip">
              <IngestionPreview />
            </div>
          </article>

          {/* 2. Cloud today, private next: the app's workspace switcher */}
          <article className="bento-card b-5 reveal bento-pat-rings">
            <div className="bento-head">
              <h3>Cloud today, private next</h3>
              <p>Breno runs in the cloud with each workspace isolated. Private deployments are on the roadmap.</p>
            </div>
            <div className="bento-viz bviz-wp">
              <WorkspacePreview />
            </div>
          </article>

          {/* 3. Access and audit: the app's Access panel and Audit list */}
          <article className="bento-card b-7 reveal bento-pat-hatch">
            <div className="bento-head">
              <h3>Who sees what, and what happened</h3>
              <p>Choose who can find each item. Every change is recorded in an audit trail that is only ever added to.</p>
            </div>
            <div className="bento-viz bviz-sp">
              <SecurityPreview />
            </div>
          </article>

          {/* 4. You stay in control: the app's Memory → Review screen */}
          <article className="bento-card b-6 reveal">
            <div className="bento-head">
              <h3>You stay in control</h3>
              <p>Breno proposes connections and possible duplicates between people, projects and other entities. Nothing changes in your knowledge graph until you approve it.</p>
            </div>
            <div className="bento-viz bviz-xs">
              <ReviewPreview />
            </div>
          </article>

          {/* 5. Model Agnostic Honeycomb */}
          <article className="bento-card b-6 reveal">
            <div className="bento-head">
              <h3>Model Agnostic</h3>
              <p>Use your knowledge in Claude, ChatGPT and Cursor over MCP. Answer with your own Claude, ChatGPT or any OpenAI-compatible model.</p>
            </div>
            <div className="bento-viz bviz-hex">
              <div className="hex-rows" aria-hidden="true">
                <div className="hex-row">
                  <div className="hex" style={{ '--i': 0 } as React.CSSProperties}>
                    <div className="hex-in" title="Anthropic">
                      <img
                        src="/assets/logos/anthropic.svg"
                        alt="Anthropic logo"
                        loading="lazy"
                      />
                    </div>
                  </div>
                  <div className="hex" style={{ '--i': 1 } as React.CSSProperties}>
                    <div className="hex-in" title="Meta">
                      <img src="/assets/logos/meta.svg" alt="Meta logo" loading="lazy" />
                    </div>
                  </div>
                </div>
                <div className="hex-row">
                  <div className="hex" style={{ '--i': 5 } as React.CSSProperties}>
                    <div className="hex-in" title="OpenAI">
                      <img src="/assets/logos/openai.svg" alt="OpenAI logo" loading="lazy" />
                    </div>
                  </div>
                  <div className="hex hex-brand">
                    <div className="hex-in">
                      <BrandMark dark />
                    </div>
                  </div>
                  <div className="hex" style={{ '--i': 2 } as React.CSSProperties}>
                    <div className="hex-in" title="Mistral AI">
                      <img
                        src="/assets/logos/mistralai.svg"
                        alt="Mistral AI logo"
                        loading="lazy"
                      />
                    </div>
                  </div>
                </div>
                <div className="hex-row">
                  <div className="hex" style={{ '--i': 4 } as React.CSSProperties}>
                    <div className="hex-in" title="Google Gemini">
                      <img
                        src="/assets/logos/googlegemini.svg"
                        alt="Google Gemini logo"
                        loading="lazy"
                      />
                    </div>
                  </div>
                  <div className="hex" style={{ '--i': 3 } as React.CSSProperties}>
                    <div className="hex-in" title="Qwen">
                      <img src="/assets/logos/qwen.svg" alt="Qwen logo" loading="lazy" />
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </article>

          {/* 6. Version history: the app's Versions tab on a note */}
          <article className="bento-card b-7 reveal">
            <div className="bento-head">
              <h3>Version history</h3>
              <p>Every edit to a note keeps the version before it, with who changed it and when. Restore any version; the text it replaces is kept too.</p>
            </div>
            <div className="bento-viz bviz-xs bviz-xs--center">
              <VersionPreview />
            </div>
          </article>

          {/* 7. Yours to take with you: the app's Export screen */}
          <article className="bento-card b-5 reveal">
            <div className="bento-head">
              <h3>Yours to take with you</h3>
              <p>Export everything as Markdown with its original files, or as a bundle you can import into another Breno workspace. Bring knowledge in from Obsidian, Notion and Markdown.</p>
            </div>
            <div className="bento-viz bviz-xs">
              <PortabilityPreview />
            </div>
          </article>
        </div>
      </div>
    </section>
  );
};
