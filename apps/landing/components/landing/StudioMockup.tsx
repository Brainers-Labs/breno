'use client';

import React, { useRef } from 'react';
import { FlowCanvas } from './FlowCanvas';

export const StudioMockup: React.FC = () => {
  const canvasRef = useRef<HTMLDivElement>(null);

  const connectorPairs: [string, string][] = [
    ['nodeDocs', 'nodeLlm'],
    ['nodeCrm', 'nodeLlm'],
    ['nodeLlm', 'nodeReview'],
  ];

  return (
    <div className="container mockup-wrap reveal d3">
      <div className="mockup">
        {/* Title bar */}
        <div className="mockup-titlebar">
          <div className="mockup-dots">
            <i></i>
            <i></i>
            <i></i>
          </div>
          <div className="mockup-crumb">
            Breno Intelligence Layer · Cross-Tool Context Graph <span className="tag-draft">v2.4</span>
          </div>
          <div className="mockup-actions">
            <span className="mockup-chip">▶ Sync</span>
            <span className="mockup-chip chip-dark">Query Graph</span>
          </div>
        </div>

        {/* Mockup Workspace */}
        <div className="mockup-body">
          <aside className="mockup-side">
            <div className="mside-item mside-add">＋ Ingest Source</div>
            <div className="mside-item">⌕ Semantic Search</div>
            <div className="mside-item active">◈ Knowledge Graph</div>
            <div className="mside-item">▤ Living Documents</div>
            <div className="mside-item">☁ Connected Tools</div>
            <div className="mside-item">⇄ Provenance Ledger</div>
            <div className="mside-item">✎ Entity Dictionary</div>
            <div className="mside-item">◔ Lineage &amp; History</div>
            <div className="mside-sec">GOVERNANCE</div>
            <div className="mside-item">✓ Tenant Privacy</div>
            <div className="mside-item">▣ Audit Trail</div>
          </aside>

          {/* Interactive Flow Canvas */}
          <div className="mockup-canvas" ref={canvasRef}>
            <FlowCanvas
              id="canvasLinks"
              containerRef={canvasRef}
              pairs={connectorPairs}
            />

            <div
              className="node node-input"
              id="nodeDocs"
              style={{ '--x': '3%', '--y': '52px' } as React.CSSProperties}
            >
              <div className="node-head">
                <span className="node-ico ico-blue">⇣</span> Ingest · Documents &amp; Threads
              </div>
              <div className="node-body">Slack discussions, Notion pages, GitHub PRs &amp; RFCs</div>
              <div className="node-meta">128 sources synced · real-time</div>
            </div>

            <div
              className="node node-input"
              id="nodeCrm"
              style={{ '--x': '3%', '--y': '192px' } as React.CSSProperties}
            >
              <div className="node-head">
                <span className="node-ico ico-blue">⛁</span> Ingest · Institutional Records
              </div>
              <div className="node-body">Architecture Decision Records (ADRs) · Jira Tickets</div>
              <div className="node-meta">Sub-second incremental sync</div>
            </div>

            <div
              className="node node-llm"
              id="nodeLlm"
              style={{ '--x': '38%', '--y': '64px' } as React.CSSProperties}
            >
              <div className="node-head">
                <span className="node-ico ico-violet">✦</span> Intelligence · Context Synthesis
              </div>
              <div className="node-body">
                Resolve cross-tool entities, link decisions to discussions, construct verifiable provenance graph.
              </div>
              <div className="node-meta">Zero model training · 0.8 sec</div>
            </div>

            <div
              className="node node-action"
              id="nodeReview"
              style={{ '--x': '74%', '--y': '88px' } as React.CSSProperties}
            >
              <div className="node-head">
                <span className="node-ico ico-green">✓</span> Verified Knowledge
              </div>
              <div className="node-body">Deterministic citations &amp; permanent markdown export</div>
              <div className="node-meta">100% cited · Portability verified</div>
            </div>

            <div className="canvas-toast">✓ Complete provenance verified · Tenant data encrypted at rest · Open format export enabled</div>
          </div>
        </div>
      </div>
    </div>
  );
};
