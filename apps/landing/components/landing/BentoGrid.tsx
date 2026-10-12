'use client';

import React, { useRef } from 'react';
import { FlowCanvas } from './FlowCanvas';
import { BrandMark } from './BrandMark';

export const BentoGrid: React.FC = () => {
  const bentoFlowRef = useRef<HTMLDivElement>(null);

  const bentoPairs: [string, string][] = [
    ['bInput', 'bSp'],
    ['bInput', 'bBlob'],
    ['bInput', 'bAir'],
    ['bSp', 'bAgent'],
    ['bBlob', 'bAgent'],
    ['bAir', 'bAgent'],
    ['bAgent', 'bOut'],
  ];

  return (
    <section className="section" id="platform">
      <div className="container">
        <p className="eyebrow eyebrow-line reveal">PERSISTENT MEMORY &amp; INTELLIGENCE</p>
        <h2 className="h2 reveal">
          The Organizational Intelligence
          <br />
          Layer
        </h2>
        <p className="section-sub reveal">
          Institutional context captured across your tools, retained without rewriting, and queryable with complete provenance.
        </p>

        <div className="bento-grid">
          {/* 1. Continuous Context Ingestion */}
          <article className="bento-card b-12 reveal">
            <div className="bento-head">
              <h3>Continuous Context Ingestion</h3>
              <p>Go from fragmented SaaS silos to unified, verifiable institutional memory.</p>
            </div>
            <div className="bento-viz bviz-flow" ref={bentoFlowRef}>
              <FlowCanvas
                id="bentoLinks"
                containerRef={bentoFlowRef}
                pairs={bentoPairs}
              />
              <div
                className="node node-lg"
                id="bInput"
                style={{ '--x': '2%', '--y': '118px' } as React.CSSProperties}
              >
                <div className="node-head">
                  <span className="node-ico ico-blue">✎</span> Natural Language Query
                </div>
                <div className="node-body">Query institutional memory across time and tools</div>
                <div className="node-quote">
                  Query: “Why did we choose Postgres over Mongo for the ledger in Q2, and what compliance constraints were raised during the architecture review?”
                </div>
                <div className="node-meta">
                  <span>⌄ View Sources</span>
                  <span>42 tokens · 0.0 sec</span>
                </div>
              </div>
              <div
                className="node"
                id="bSp"
                style={{ '--x': '27%', '--y': '14px' } as React.CSSProperties}
              >
                <div className="node-head">
                  <span className="node-ico ico-blue">⌕</span> Slack &amp; Teams Ingestion
                </div>
                <div className="node-body">Indexes #eng-arch debates and executive decisions</div>
                <div className="node-meta">
                  <span>⌄ View Results</span>
                  <span>0.1 sec</span>
                </div>
              </div>
              <div
                className="node"
                id="bBlob"
                style={{ '--x': '27%', '--y': '168px' } as React.CSSProperties}
              >
                <div className="node-head">
                  <span className="node-ico ico-blue">☁</span> Drive &amp; Notion Ingestion
                </div>
                <div className="node-body">Parses ADR-042 and cloud migration risk matrix</div>
                <div className="node-meta">
                  <span>⌄ View Results</span>
                  <span>0.1 sec</span>
                </div>
              </div>
              <div
                className="node"
                id="bAir"
                style={{ '--x': '27%', '--y': '318px' } as React.CSSProperties}
              >
                <div className="node-head">
                  <span className="node-ico ico-blue">⛁</span> GitHub &amp; Jira Ingestion
                </div>
                <div className="node-body">
                  Extracts PR reviews, merged diffs, and compliance tickets
                </div>
                <div className="node-meta">
                  <span>⌄ View Results</span>
                  <span>0.2 sec</span>
                </div>
              </div>
              <div
                className="node node-lg node-agent"
                id="bAgent"
                style={{ '--x': '50%', '--y': '56px' } as React.CSSProperties}
              >
                <div className="node-head">
                  <span className="node-ico ico-violet">✦</span> Breno Knowledge Engine
                </div>
                <div className="node-body">Entity resolution &amp; lineage synthesis</div>
                <div className="agent-pill">◈ Multi-LLM / Claude 3.5 Sonnet</div>
                <div className="agent-label">KNOWLEDGE SOURCES</div>
                <div className="agent-btn">⛁ 14 Connected Repos &amp; Drives</div>
                <div className="agent-label">EVIDENCE LEDGER</div>
                <div className="agent-tools">
                  <i style={{ '--c': '#3B4FFF' } as React.CSSProperties}></i>
                  <i style={{ '--c': '#1FA971' } as React.CSSProperties}></i>
                  <i style={{ '--c': '#F6821F' } as React.CSSProperties}></i>
                  <i style={{ '--c': '#7C5CFF' } as React.CSSProperties}></i>
                  <span>＋</span>
                </div>
                <div className="agent-btn">⚲ Open Graph &amp; MCP</div>
                <div className="node-meta">
                  <span>⌄ View Lineage</span>
                  <span>0 tokens · 0.0 sec</span>
                </div>
              </div>
              <div
                className="node node-lg node-out"
                id="bOut"
                style={{ '--x': '77%', '--y': '96px' } as React.CSSProperties}
              >
                <div className="node-head">
                  <span className="node-ico ico-green">↦</span> Cited Intelligence
                </div>
                <div className="node-body">Synthesized answer with immutable provenance</div>
                <div className="out-tabs">
                  <span className="active">Text</span>
                  <span>Evidence Citations</span>
                  <span className="out-clear">⌫ Clear</span>
                </div>
                <div className="node-quote">
                  Confirmed in ADR-042 (2024-05-14) by @lead-architect for ACID compliance. Infosec approved in Jira SEC-881 subject to TLS 1.3 and tenant KMS encryption (100% confidence).
                </div>
                <div className="node-meta">
                  <span>⌄ View Results</span>
                  <span>3 Sources · 0.4 sec</span>
                </div>
              </div>
            </div>
          </article>

          {/* 2. Deploy Anywhere */}
          <article className="bento-card b-5 reveal">
            <div className="bento-head">
              <h3>Deploy Anywhere</h3>
              <p>Multi-tenant cloud, dedicated VPC, or fully on-premise.</p>
            </div>
            <div className="bento-viz bviz-deploy">
              <div className="dep-mountain" aria-hidden="true"></div>
              <div
                className="dep-chip"
                style={{ '--dx': '-120px', '--dy': '44px' } as React.CSSProperties}
              >
                ☁&ensp;Multi-tenant Cloud
              </div>
              <div
                className="dep-chip"
                style={{ '--dx': '46px', '--dy': '104px' } as React.CSSProperties}
              >
                ▣&ensp;Private VPC
              </div>
              <div
                className="dep-chip"
                style={{ '--dx': '-60px', '--dy': '176px' } as React.CSSProperties}
              >
                ⌂&ensp;Air-gapped On-Prem
              </div>
            </div>
          </article>

          {/* 3. Security & Provenance */}
          <article className="bento-card b-7 reveal">
            <div className="bento-head">
              <h3>Security &amp; Provenance</h3>
              <p>Role-based controls, immutable audit logs, and zero model training.</p>
            </div>
            <div className="bento-viz bviz-gov">
              <div className="gov-stats" aria-hidden="true">
                <div
                  className="stat"
                  style={{ '--sx': '0px', '--sy': '30px', zIndex: 1 } as React.CSSProperties}
                >
                  <span className="stat-label">Queries ⓘ</span>
                  <span className="stat-num">1,082</span>
                  <span className="stat-base">490</span>
                  <svg className="spark" viewBox="0 0 60 16">
                    <path d="M0 13 C 12 13, 18 5, 30 7 S 50 3, 60 9 L 60 16 L 0 16 Z" />
                  </svg>
                </div>
                <div
                  className="stat"
                  style={{ '--sx': '148px', '--sy': '16px', zIndex: 2 } as React.CSSProperties}
                >
                  <span className="stat-label">Sources ⓘ</span>
                  <span className="stat-num">214</span>
                  <span className="stat-base">45</span>
                  <svg className="spark" viewBox="0 0 60 16">
                    <path d="M0 12 C 10 12, 16 4, 26 9 S 48 12, 60 6 L 60 16 L 0 16 Z" />
                  </svg>
                </div>
                <div
                  className="stat"
                  style={{ '--sx': '296px', '--sy': '34px', zIndex: 3 } as React.CSSProperties}
                >
                  <span className="stat-label">Flags ⓘ</span>
                  <span className="stat-num">3</span>
                  <span className="stat-base">0</span>
                  <svg className="spark" viewBox="0 0 60 16">
                    <path d="M0 14 C 14 14, 22 10, 34 12 S 52 8, 60 12 L 60 16 L 0 16 Z" />
                  </svg>
                </div>
                <div
                  className="stat stat-tokens"
                  style={{ '--sx': '444px', '--sy': '0px', zIndex: 4 } as React.CSSProperties}
                >
                  <span className="stat-label">Indexed ⓘ</span>
                  <span className="stat-num">2.4M</span>
                  <span className="stat-base">30k</span>
                  <span className="bars">
                    <i style={{ '--h': '20%' } as React.CSSProperties}></i>
                    <i style={{ '--h': '62%' } as React.CSSProperties}></i>
                    <i style={{ '--h': '34%' } as React.CSSProperties}></i>
                    <i style={{ '--h': '88%' } as React.CSSProperties}></i>
                  </span>
                </div>
              </div>
              <table className="gov-table">
                <thead>
                  <tr>
                    <th>Domain</th>
                    <th>Owner</th>
                    <th>Interface</th>
                    <th>Queries ↓</th>
                    <th>Flags ⇅</th>
                    <th>Context ⇅</th>
                  </tr>
                </thead>
                <tbody>
                  <tr>
                    <td>Architecture ADRs</td>
                    <td>
                      <i className="av" style={{ '--c': '#3B4FFF' } as React.CSSProperties}>
                        A
                      </i>
                      a.osei
                    </td>
                    <td>Graph API</td>
                    <td>412</td>
                    <td>0</td>
                    <td>812k</td>
                  </tr>
                  <tr>
                    <td>Customer Ops Context</td>
                    <td>
                      <i className="av" style={{ '--c': '#1FA971' } as React.CSSProperties}>
                        K
                      </i>
                      k.ivanov
                    </td>
                    <td>Real-time</td>
                    <td>287</td>
                    <td>1</td>
                    <td>1,152k</td>
                  </tr>
                  <tr>
                    <td>Legal &amp; Compliance</td>
                    <td>
                      <i className="av" style={{ '--c': '#F6821F' } as React.CSSProperties}>
                        D
                      </i>
                      d.whitfield
                    </td>
                    <td>Search</td>
                    <td>146</td>
                    <td>2</td>
                    <td>298k</td>
                  </tr>
                  <tr>
                    <td>Executive Decisions</td>
                    <td>
                      <i className="av" style={{ '--c': '#7C5CFF' } as React.CSSProperties}>
                        M
                      </i>
                      m.deitrich
                    </td>
                    <td>Portal</td>
                    <td>98</td>
                    <td>0</td>
                    <td>84k</td>
                  </tr>
                </tbody>
              </table>
            </div>
          </article>

          {/* 4. Human in the Loop */}
          <article className="bento-card b-6 reveal">
            <div className="bento-head">
              <h3>Human in the Loop</h3>
              <p>Active human verification before critical context is altered or codified.</p>
            </div>
            <div className="bento-viz bviz-hitl">
              <span className="wait-tag">❚❚&ensp;Waiting Review</span>
              <div className="hitl-node">
                <div className="node-head">
                  <span className="node-ico ico-blue">✉</span> Request Verification{' '}
                  <span className="node-dots">⋮</span>
                </div>
                <div className="node-body">
                  Surface knowledge contradictions for human review and approval.
                </div>
                <div className="node-meta">
                  <span>⌄ View Details</span>
                  <span>0 tokens · 0.0 sec</span>
                </div>
              </div>
              <div className="hitl-msg">
                <div className="hm-head">
                  <BrandMark className="hm-mark" dark />
                  <strong>Breno</strong>
                  <span className="hm-app">INTELLIGENCE</span>
                  <span className="hm-time">9:41 AM</span>
                </div>
                <div className="hm-sub">Verification needed</div>
                <p className="hm-body">
                  <strong>Decision Contradiction</strong>. Confluence spec lists v2.1 API retention at 90 days, while Slack #legal thread specifies 365 days. Confirm authoritative retention policy.
                </p>
                <div className="hm-actions">
                  <span className="hm-approve">Confirm 365 Days</span>
                  <span className="hm-reject">Keep 90 Days</span>
                </div>
              </div>
            </div>
          </article>

          {/* 5. Model Agnostic Honeycomb */}
          <article className="bento-card b-6 reveal">
            <div className="bento-head">
              <h3>Model Agnostic</h3>
              <p>Ground any frontier LLM or private model in your true institutional memory.</p>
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
              <h3>Living Knowledge Lineage</h3>
              <p>Complete revision history for organizational context. Versioned, diffable, auditable.</p>
            </div>
            <div className="bento-viz bviz-adlc">
              <div className="adlc-bar">
                <span className="adlc-ver">● v7 (Live Graph)</span>
                <span className="adlc-spacer"></span>
                <span className="mockup-chip">▶ Re-index</span>
                <span className="mockup-chip chip-dark">Export Snapshot ⌄</span>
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
                    Latest context changes{' '}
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
                  <div className="adlc-pr-label">Verification review:</div>
                  <div className="adlc-radio">
                    <i></i> v6 previous snapshot
                  </div>
                  <div className="adlc-radio checked">
                    <i></i> v7 verified update
                  </div>
                  <div className="adlc-btn">Merge into Primary Graph</div>
                </div>
              </div>
            </div>
          </article>

          {/* 7. Seamless Tool Ingestion */}
          <article className="bento-card b-5 reveal">
            <div className="bento-head">
              <h3>Seamless Tool Ingestion</h3>
              <p>Turnkey connectors for your entire enterprise stack with zero workflow disruption.</p>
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
                    Yes. Connectors operate passively with granular read-only scopes. We preserve existing access controls so only authorized team members see corresponding context.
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
                    100% open portability. Everything exports cleanly to standard Markdown, JSONL, and open graph formats whenever you choose.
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
