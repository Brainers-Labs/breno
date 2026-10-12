'use client';

import React, { useState, useRef, useMemo, useEffect } from 'react';
import { FlowCanvas } from './FlowCanvas';
import { BrandMark } from './BrandMark';

interface NodeData {
  kind: string;
  label: string;
  icon: string;
  title: string;
  desc: string;
  sub?: {
    type: 'box' | 'file';
    boxLabel?: string;
    text?: string;
    color?: string;
    glyph?: string;
    name?: string;
    desc?: string;
  };
  foot: string[];
}

interface PreviewForm {
  type: 'form';
  title: string;
  sub: string;
  fields: { label: string; ph: string }[];
  drop: string;
  submit: boolean;
}

interface PreviewDoc {
  type: 'doc';
  title: string;
  sections: { h: string; p: string[] }[];
}

interface PreviewTable {
  type: 'table';
  cols: string[];
  rows: string[][];
}

type PreviewData = PreviewForm | PreviewDoc | PreviewTable;

interface UseCaseData {
  nodes: NodeData[];
  preview: PreviewData;
}

const POS3 = [
  { x: '2%', y: 56 },
  { x: '30%', y: 235 },
  { x: '60%', y: 458 },
];

const POS4 = [
  { x: '3%', y: 40 },
  { x: '43%', y: 118 },
  { x: '20%', y: 300 },
  { x: '60%', y: 452 },
];

const UC_DATA: Record<string, UseCaseData> = {
  decisions: {
    nodes: [
      {
        kind: 'input',
        label: 'INPUT',
        icon: '🗎',
        title: 'Architecture Decision',
        desc: 'New RFC, pull request, or architecture thread',
        sub: {
          type: 'file',
          color: '#1FA971',
          glyph: '▤',
          name: 'ADR-048-Event-Bus.md',
          desc: 'Architecture Decision Record',
        },
        foot: ['◷ 0.0 sec'],
      },
      {
        kind: 'llm',
        label: 'LLM',
        icon: '✦',
        title: 'Breno Context Engine',
        desc: 'Extract decisions, alternatives considered, and constraint trade-offs.',
        sub: {
          type: 'box',
          boxLabel: 'EXTRACTION',
          text: 'Identify core technical decision, rejected alternatives, participants involved, and linked security requirements.',
        },
        foot: ['≡ Multi-LLM', '412 Tokens', '◷ 0.1 sec'],
      },
      {
        kind: 'action',
        label: 'ACTION',
        icon: '◈',
        title: 'Knowledge Graph Link',
        desc: 'Create permanent graph relationships connecting code, authors, and tickets.',
        sub: {
          type: 'file',
          color: '#3B4FFF',
          glyph: '◈',
          name: 'Graph_Node_ADR_048',
          desc: 'Connected to 6 entities & 2 repositories',
        },
        foot: ['◷ 0.0 sec'],
      },
    ],
    preview: {
      type: 'form',
      title: 'Architecture Decision Capture',
      sub: 'Permanently link technical choices to team rationale',
      fields: [{ label: 'Decision Author / Reviewer', ph: 'e.g. @lead-architect' }],
      drop: 'Markdown ADR or RFC Document',
      submit: true,
    },
  },
  support: {
    nodes: [
      {
        kind: 'input',
        label: 'INPUT',
        icon: '🗎',
        title: 'Escalation Query',
        desc: 'Customer success or sales query needing historical context',
        sub: {
          type: 'box',
          boxLabel: 'QUESTION',
          text: 'What custom SLA terms were approved for Acme Corp in the 2024 contract renewal?',
        },
        foot: ['◷ 0.0 sec'],
      },
      {
        kind: 'action',
        label: 'ACTION',
        icon: '⛁',
        title: 'Breno Memory Layer',
        desc: 'Cross-reference signed PDFs, Salesforce records, and Slack discussions',
        foot: ['480 Tokens', '◷ 0.1 sec'],
      },
      {
        kind: 'llm',
        label: 'LLM',
        icon: '✦',
        title: 'Context Synthesis',
        desc: 'Synthesize exact answer with authoritative source links.',
        sub: {
          type: 'box',
          boxLabel: 'SYNTHESIS',
          text: 'Extract approved SLA guarantees, credit thresholds, and the exact approval email from Finance.',
        },
        foot: ['≡ Claude Sonnet', '380 Tokens', '◷ 0.2 sec'],
      },
      {
        kind: 'output',
        label: 'OUTPUT',
        icon: '🗨',
        title: 'Cited Answer',
        desc: 'Display verified reply with direct source provenance',
        sub: {
          type: 'box',
          boxLabel: 'ANSWER',
          text: 'Acme Corp was granted a 99.95% uptime SLA with custom 1-hour P1 response. Approved by VP Finance on 2024-03-15 (Source: DocuSign #7819).',
        },
        foot: ['◷ 0.0 sec'],
      },
    ],
    preview: {
      type: 'doc',
      title: 'Institutional Context Resolution',
      sections: [
        {
          h: 'Query Response',
          p: [
            'Acme Corp operates under Custom Master Services Agreement #CMSA-2024-88. An exception was granted for 99.95% availability with dedicated support escalation.',
            'Evidence provenance: Contract addendum v2.1 in Google Drive, confirmed via Slack thread in #deal-desk with @vp-finance sign-off.',
          ],
        },
        {
          h: 'Direct Citations',
          p: [
            '1. Google Drive: Contracts/2024/Acme_Renewal_Executed.pdf (Page 4, Section 3.2)',
            '2. Salesforce: Opportunity #OPP-99214 (Field: Custom_SLA_Approved = TRUE)',
          ],
        },
      ],
    },
  },
  incidents: {
    nodes: [
      {
        kind: 'input',
        label: 'INPUT',
        icon: '🗎',
        title: 'Incident Telemetry',
        desc: 'Postmortem trigger from Slack #incident channel',
        sub: {
          type: 'file',
          color: '#0B0B0C',
          glyph: '⌗',
          name: 'INC-2026-104_Thread.json',
          desc: 'Raw incident thread',
        },
        foot: ['◷ 0.0 sec'],
      },
      {
        kind: 'llm',
        label: 'LLM',
        icon: '✦',
        title: 'Timeline Reconstructor',
        desc: 'Reconstruct root-cause sequence across commits and alert timestamps',
        sub: {
          type: 'box',
          boxLabel: 'ANALYSIS',
          text: 'Parse timeline: alert firing, remediation steps taken, config change commit, and recovery verification.',
        },
        foot: ['≡ Multi-LLM', '520 Tokens', '◷ 0.2 sec'],
      },
      {
        kind: 'action',
        label: 'ACTION',
        icon: '✉',
        title: 'Postmortem Export',
        desc: 'Generate immutable Markdown postmortem for team repository',
        sub: {
          type: 'file',
          color: '#3B4FFF',
          glyph: '✉',
          name: 'Postmortem_INC-2026-104.md',
          desc: 'With git commit & log citations',
        },
        foot: ['◷ 0.0 sec'],
      },
    ],
    preview: {
      type: 'form',
      title: 'Automated Postmortem Generation',
      sub: 'Transform chaotic incident threads into structured institutional learning',
      fields: [{ label: 'Incident Identifier', ph: 'e.g. INC-2026-104' }],
      drop: 'Slack Thread Export or Incident Log',
      submit: true,
    },
  },
  diligence: {
    nodes: [
      {
        kind: 'input',
        label: 'INPUT',
        icon: '⌁',
        title: 'Source Ingestion',
        desc: 'Contracts, filings, cap tables, and research docs',
        sub: {
          type: 'file',
          color: '#6E6E73',
          glyph: '⌁',
          name: 'dataroom.corp/merger-materials',
          desc: 'Target data room',
        },
        foot: ['◷ 0.0 sec'],
      },
      {
        kind: 'action',
        label: 'ACTION',
        icon: '⛁',
        title: 'Cross-Document Index',
        desc: 'Index obligations, liabilities, and change-of-control clauses',
        foot: ['810 Tokens', '◷ 0.2 sec'],
      },
      {
        kind: 'llm',
        label: 'LLM',
        icon: '✦',
        title: 'Precedent Resolution',
        desc: 'Detect material risks, restrictive covenants, and missing consents',
        sub: {
          type: 'box',
          boxLabel: 'EXTRACTION',
          text: 'Cross-check non-compete durations, IP assignment chains, and key customer termination triggers.',
        },
        foot: ['≡ Multi-LLM', '640 Tokens', '◷ 0.2 sec'],
      },
      {
        kind: 'output',
        label: 'OUTPUT',
        icon: '≡',
        title: 'Diligence Matrix',
        desc: 'Produce auditable risk grid with exact paragraph citations',
        sub: {
          type: 'box',
          boxLabel: 'REPORT',
          text: 'Synthesized 48 agreements: 2 change-of-control notices required, all IP assignments verified intact.',
        },
        foot: ['◷ 0.0 sec'],
      },
    ],
    preview: {
      type: 'table',
      cols: ['Agreement Document', 'Extracted Obligation & Risk Analysis'],
      rows: [
        [
          'MSA_GlobalEnterprise_2023.pdf §14.2',
          'Requires 60 days written notice prior to change of control. Failure gives client termination rights.',
        ],
        [
          'Vendor_AWS_Addendum_v4.pdf §6.1',
          'Standard volume commit with annual true-up. No penalty triggers identified.',
        ],
        [
          'Employee_IP_Assignment_CohortB.pdf',
          'All invention assignment clauses executed with perpetual moral rights waiver confirmed.',
        ],
        [
          'Lease_Headquarters_Amendment2.pdf §3',
          'Sublease permitted subject to landlord consent; consent may not be unreasonably withheld.',
        ],
      ],
    },
  },
  compliance: {
    nodes: [
      {
        kind: 'input',
        label: 'INPUT',
        icon: '🗎',
        title: 'Audit Request',
        desc: 'External auditor request or regulatory inquiry',
        sub: {
          type: 'file',
          color: '#1FA971',
          glyph: '▤',
          name: 'SOC2_TypeII_Evidence_Request.pdf',
          desc: 'Audit requirement spec',
        },
        foot: ['◷ 0.0 sec'],
      },
      {
        kind: 'action',
        label: 'ACTION',
        icon: '⛁',
        title: 'Evidence Provenance',
        desc: 'Query system logs, commit trails, and approval tickets',
        foot: ['380 Tokens', '◷ 0.1 sec'],
      },
      {
        kind: 'llm',
        label: 'LLM',
        icon: '✦',
        title: 'Compliance Mapping',
        desc: 'Map actual system operational evidence directly to required controls',
        sub: {
          type: 'box',
          boxLabel: 'CONTROLS',
          text: 'Verify quarterly access reviews, encrypted backup verification, and automated vulnerability scanning evidence.',
        },
        foot: ['≡ Multi-LLM', '490 Tokens', '◷ 0.1 sec'],
      },
      {
        kind: 'output',
        label: 'OUTPUT',
        icon: '✉',
        title: 'Verified Evidence Package',
        desc: 'Export verifiable audit trail package in open formats',
        sub: {
          type: 'file',
          color: '#C22B5A',
          glyph: '▤',
          name: 'Audit_Package_Q3_Verified.zip',
          desc: '100% cited evidence package',
        },
        foot: ['◷ 0.0 sec'],
      },
    ],
    preview: {
      type: 'form',
      title: 'Automated Audit Evidence Gathering',
      sub: 'Gather continuous proof for SOC 2, ISO 27001, and HIPAA controls',
      fields: [],
      drop: 'Auditor Requirements Checklist',
      submit: true,
    },
  },
};

const TAB_CONFIG = [
  { key: 'decisions', icon: '❐', title: 'Architecture Decisions', sub: 'Track ADRs & system rationale' },
  { key: 'support', icon: '✉', title: 'Institutional Answers', sub: 'Cross-tool customer intelligence' },
  { key: 'incidents', icon: '⌗', title: 'Incident Postmortems', sub: 'Reconstruct root-cause context' },
  { key: 'diligence', icon: '⌕', title: 'Due Diligence', sub: 'Synthesize contracts & filings' },
  { key: 'compliance', icon: '✎', title: 'Policy & Audit', sub: 'Prove controls with full lineage' },
];

export const UseCases: React.FC = () => {
  const [activeUc, setActiveUc] = useState<string>('decisions');
  const [isSwitching, setIsSwitching] = useState<boolean>(false);
  const canvasRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (typeof window !== 'undefined') {
      const initial = new URLSearchParams(window.location.search).get('uc');
      if (initial && UC_DATA[initial]) {
        setActiveUc(initial);
      }
    }
  }, []);

  const handleTabClick = (key: string) => {
    if (key === activeUc) return;
    setIsSwitching(true);
    setTimeout(() => {
      setActiveUc(key);
      setIsSwitching(false);
    }, 220);
  };

  const currentData = UC_DATA[activeUc] || UC_DATA.decisions;
  const positions = currentData.nodes.length === 3 ? POS3 : POS4;

  const connectorPairs: [string, string][] = useMemo(() => {
    return currentData.nodes.slice(1).map((_, i) => [`wf${i}`, `wf${i + 1}`]);
  }, [currentData]);

  return (
    <section className="section section-alt" id="usecases">
      <div className="container">
        <p className="eyebrow center reveal">CAPABILITIES</p>
        <h2 className="h2 center reveal">
          Persistent Intelligence Across
          <br />
          Every Function
        </h2>
        <p className="section-sub center reveal">
          Engineered for engineering, operations, executive, and compliance teams.
        </p>

        <div className="uc-shell reveal">
          {/* Tabs */}
          <div className="uc-tabs" role="tablist">
            {TAB_CONFIG.map((tab) => (
              <button
                key={tab.key}
                className={`uc-tab ${activeUc === tab.key ? 'active' : ''}`}
                role="tab"
                data-uc={tab.key}
                onClick={() => handleTabClick(tab.key)}
              >
                <span className="uct-head">
                  <i>{tab.icon}</i> {tab.title}
                </span>
                <span className="uct-sub">{tab.sub}</span>
              </button>
            ))}
          </div>

          {/* Interactive Canvas & Preview Stage */}
          <div className={`uc-stage ${isSwitching ? 'switching' : ''}`} id="ucStage">
            <div className="uc-canvas" id="ucCanvas" ref={canvasRef}>
              <FlowCanvas
                id="wfLinks"
                containerRef={canvasRef}
                pairs={connectorPairs}
              />

              {currentData.nodes.map((n, i) => {
                const pos = positions[i];
                return (
                  <div
                    key={i}
                    className="wf-node"
                    id={`wf${i}`}
                    style={{ '--x': pos.x, '--y': `${pos.y}px` } as React.CSSProperties}
                  >
                    <span className={`wf-tag tag-${n.kind}`}>● {n.label}</span>
                    <div className="wf-card">
                      <div className="wf-head">
                        <span className="wf-ico">{n.icon}</span> {n.title}{' '}
                        <span className="wf-dots">⋮</span>
                      </div>
                      <p className="wf-desc">{n.desc}</p>
                      {n.sub && n.sub.type === 'box' && (
                        <div className="wf-box">
                          <span>{n.sub.boxLabel}</span>
                          {n.sub.text}
                        </div>
                      )}
                      {n.sub && n.sub.type === 'file' && (
                        <div className="wf-file">
                          <i style={{ '--c': n.sub.color } as React.CSSProperties}>
                            {n.sub.glyph}
                          </i>
                          <div>
                            <b>{n.sub.name}</b>
                            <small>{n.sub.desc}</small>
                          </div>
                        </div>
                      )}
                      <div className="wf-foot">
                        {n.foot.map((f, fi) => (
                          <span key={fi} className="wf-chip">
                            {f}
                          </span>
                        ))}
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>

            {/* Application Preview */}
            <aside className="uc-preview" id="ucPreview">
              {currentData.preview.type === 'form' && (
                <div className="pv-pad">
                  <BrandMark className="pv-logo" dark />
                  <h4>{currentData.preview.title}</h4>
                  <p className="pv-sub">{currentData.preview.sub}</p>
                  {currentData.preview.fields.map((f, fi) => (
                    <React.Fragment key={fi}>
                      <div className="pv-label">{f.label}</div>
                      <div className="pv-input">{f.ph}</div>
                    </React.Fragment>
                  ))}
                  <div className="pv-label">{currentData.preview.drop}</div>
                  <div className="pv-drop">
                    <span className="pv-drop-ico">🗎</span>
                    <b>Choose or drag and drop here</b>
                    <small>Maximum file size of 50Mb</small>
                    <span className="pv-upload">⇪ Upload File</span>
                  </div>
                  <div className="pv-submit">Ingest into Memory</div>
                </div>
              )}

              {currentData.preview.type === 'doc' && (
                <>
                  <div className="pv-pad pv-doc">
                    <div className="pv-doc-head">
                      <BrandMark className="pv-logo" dark />
                      <h4>{currentData.preview.title}</h4>
                    </div>
                    {currentData.preview.sections.map((s, si) => (
                      <React.Fragment key={si}>
                        <h5>{s.h}</h5>
                        {s.p.map((t, ti) => (
                          <p key={ti}>{t}</p>
                        ))}
                      </React.Fragment>
                    ))}
                  </div>
                  <div className="pv-msg">
                    <div className="pv-msg-box">Query Breno intelligence...</div>
                  </div>
                </>
              )}

              {currentData.preview.type === 'table' && (
                <table className="pv-table">
                  <thead>
                    <tr>
                      {currentData.preview.cols.map((c, ci) => (
                        <th key={ci}>{c}</th>
                      ))}
                    </tr>
                  </thead>
                  <tbody>
                    {currentData.preview.rows.map((r, ri) => (
                      <tr key={ri}>
                        <td className="pv-url">{r[0]}</td>
                        <td>{r[1]}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </aside>
          </div>
        </div>
      </div>
    </section>
  );
};
