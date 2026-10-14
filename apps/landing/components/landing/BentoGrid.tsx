'use client';

import React from 'react';
import { BrandMark } from './BrandMark';
import { IngestionPreview } from './ingestion/IngestionPreview';
import { WorkspacePreview } from './workspace/WorkspacePreview';
import { SecurityPreview } from './security/SecurityPreview';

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
          <article className="bento-card b-5 reveal">
            <div className="bento-head">
              <h3>Cloud today, private next</h3>
              <p>Breno runs in the cloud with each workspace isolated. Private deployments are on the roadmap.</p>
            </div>
            <div className="bento-viz bviz-wp">
              <WorkspacePreview />
            </div>
          </article>

          {/* 3. Access and audit: the app's Access panel and Audit list */}
          <article className="bento-card b-7 reveal">
            <div className="bento-head">
              <h3>Who sees what, and what happened</h3>
              <p>Choose who can find each item. Every change is recorded in an audit trail that is only ever added to.</p>
            </div>
            <div className="bento-viz bviz-sp">
              <SecurityPreview />
            </div>
          </article>

          {/* 4. Human in the Loop */}
          <article className="bento-card b-6 reveal">
            <div className="bento-head">
              <h3>You stay in control</h3>
              <p>Breno proposes links and duplicates. Nothing changes in your memory until you approve it.</p>
            </div>
            <div className="bento-viz bviz-hitl">
              <span className="wait-tag">❚❚&ensp;Waiting for review</span>
              <div className="hitl-node">
                <div className="node-head">
                  <span className="node-ico ico-blue">✉</span> Proposed connection{' '}
                  <span className="node-dots">⋮</span>
                </div>
                <div className="node-body">
                  Links and duplicates Breno found in your knowledge.
                </div>
                <div className="node-meta">
                  <span>⌄ View Details</span>
                </div>
              </div>
              <div className="hitl-msg">
                <div className="hm-head">
                  <BrandMark className="hm-mark" dark />
                  <strong>Breno</strong>
                  <span className="hm-app">MEMORY</span>
                  <span className="hm-time">9:41 AM</span>
                </div>
                <div className="hm-sub">Review needed</div>
                <p className="hm-body">
                  <strong>Possible duplicate</strong>. “Onboarding checklist” in Notion and “New-hire checklist” in Google Drive look like the same document. Approve to link them in memory.
                </p>
                <div className="hm-actions">
                  <span className="hm-approve">Approve</span>
                  <span className="hm-reject">Reject</span>
                </div>
              </div>
            </div>
          </article>

          {/* 5. Model Agnostic Honeycomb */}
          <article className="bento-card b-6 reveal">
            <div className="bento-head">
              <h3>Model Agnostic</h3>
              <p>Use your knowledge in Claude, ChatGPT and Cursor over MCP, or bring any OpenAI-compatible model.</p>
            </div>
            <div className="bento-viz bviz-hex">
              <div className="hex-rows" aria-hidden="true">
                <div className="hex-row">
                  <div className="hex">
                    <div className="hex-in" title="Anthropic">
                      <img
                        src="/assets/logos/anthropic.svg"
                        alt="Anthropic logo"
                        loading="lazy"
                      />
                    </div>
                  </div>
                  <div className="hex">
                    <div className="hex-in" title="Meta">
                      <img src="/assets/logos/meta.svg" alt="Meta logo" loading="lazy" />
                    </div>
                  </div>
                </div>
                <div className="hex-row">
                  <div className="hex">
                    <div className="hex-in" title="OpenAI">
                      <img src="/assets/logos/openai.svg" alt="OpenAI logo" loading="lazy" />
                    </div>
                  </div>
                  <div className="hex hex-brand">
                    <div className="hex-in">
                      <BrandMark dark />
                    </div>
                  </div>
                  <div className="hex">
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
                  <div className="hex">
                    <div className="hex-in" title="Google Gemini">
                      <img
                        src="/assets/logos/googlegemini.svg"
                        alt="Google Gemini logo"
                        loading="lazy"
                      />
                    </div>
                  </div>
                  <div className="hex">
                    <div className="hex-in" title="Qwen">
                      <img src="/assets/logos/qwen.svg" alt="Qwen logo" loading="lazy" />
                    </div>
                  </div>
                </div>
              </div>
            </div>
          </article>

          {/* 6. Living Knowledge Lineage */}
          <article className="bento-card b-7 reveal">
            <div className="bento-head">
              <h3>Version history</h3>
              <p>Every edit keeps the version before it, who changed it and when. Restore any version.</p>
            </div>
            <div className="bento-viz bviz-adlc">
              <div className="adlc-bar">
                <span className="adlc-ver">● Version 7</span>
                <span className="adlc-spacer"></span>
                <span className="mockup-chip">↺ Restore</span>
                <span className="mockup-chip chip-dark">Export ⌄</span>
              </div>
              <div className="adlc-body">
                <div className="adlc-canvas">
                  <div className="node">
                    <div className="node-head">
                      <span className="node-ico ico-violet">✦</span> Breno Knowledge Entity
                    </div>
                    <div className="node-body">Context graph node with semantic links</div>
                    <div className="agent-pill">◈ Tenant Isolation Active</div>
                    <div className="node-meta">
                      <span>⌄ View Lineage</span>
                      <span>14 Relations</span>
                    </div>
                  </div>
                </div>
                <div className="adlc-panel">
                  <div className="adlc-panel-head">
                    Latest changes{' '}
                    <span className="adlc-toggle">
                      <b className="on">Nodes</b>
                      <b>Edges</b>
                    </span>
                  </div>
                  <div className="adlc-diff">
                    <div className="diff-meta">
                      ✦ Entity: Enterprise License Policy <span className="tag-draft">node-88</span>
                      <span className="diff-upd">Updated ⇅</span>
                    </div>
                    <div className="diff-line diff-del">
                      −&ensp;&quot;retention&quot;: &quot;30 days default in cold storage&quot;
                    </div>
                    <div className="diff-line diff-add">
                      +&ensp;&quot;retention&quot;: &quot;365 days with customer-managed KMS keys&quot;
                    </div>
                  </div>
                  <div className="adlc-pr-label">Compare versions:</div>
                  <div className="adlc-radio">
                    <i></i> Version 6
                  </div>
                  <div className="adlc-radio checked">
                    <i></i> Version 7 (current)
                  </div>
                  <div className="adlc-btn">Restore this version</div>
                </div>
              </div>
            </div>
          </article>

          {/* 7. Seamless Tool Ingestion */}
          <article className="bento-card b-5 reveal">
            <div className="bento-head">
              <h3>Yours to take with you</h3>
              <p>Export everything, or import from Obsidian and Notion, whenever you choose.</p>
            </div>
            <div className="bento-viz bviz-chat">
              <div className="chat-row you">
                <i className="chat-av av-you">Y</i>
                <div className="chat-col">
                  <span className="chat-name">You</span>
                  <div className="chat-bubble">
                    We have 4 years of product decisions buried in Slack threads and Jira tickets. Can Breno ingest without disrupting our teams?
                  </div>
                </div>
              </div>
              <div className="chat-row team">
                <div className="chat-col">
                  <span className="chat-name">Breno Team</span>
                  <div className="chat-bubble">
                    Yes. Connectors read from your tools and keep what changes. Access rules carry over, so people only see what they are allowed to.
                  </div>
                </div>
                <i className="chat-av av-team">B</i>
              </div>
              <div className="chat-row you">
                <i className="chat-av av-you">Y</i>
                <div className="chat-col">
                  <span className="chat-name">You</span>
                  <div className="chat-bubble">
                    And if we ever want to export our data?
                  </div>
                </div>
              </div>
              <div className="chat-row team">
                <div className="chat-col">
                  <span className="chat-name">Breno Team</span>
                  <div className="chat-bubble">
                    Yes. Export everything as Markdown with your original files, or as a JSON bundle you can import into another workspace, whenever you choose.
                  </div>
                </div>
                <i className="chat-av av-team">B</i>
              </div>
            </div>
          </article>
        </div>
      </div>
    </section>
  );
};
