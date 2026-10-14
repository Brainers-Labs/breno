'use client';

import React, { useState } from 'react';
import { Icon } from '../dashboard/icons';
import { usePreviewMode } from '../preview-mode';
import '../dashboard/tokens.css';
import '../app-screens.css';

// "You stay in control", shown with the product's own screen: Memory → Review →
// "Proposed connections". Breno proposes relationships between entities and
// possible duplicates (entities that may be the same), each waiting for a
// person to approve or reject it. The rows read exactly as the app's do. Fixed
// sample data, no API; approving or rejecting here only updates this preview.

interface Relationship { id: string; a: string; type: string; b: string; passages: number }
interface Merge { id: string; a: string; b: string; kind: string; pct: number; method: string }

const RELATIONSHIPS: Relationship[] = [
  { id: 'r1', a: 'Pro plan', type: 'related to', b: 'Pricing page', passages: 7 },
  { id: 'r2', a: 'Maria Kovacs', type: 'works on', b: 'Q3 pricing', passages: 5 },
];
const MERGES: Merge[] = [
  { id: 'm1', a: 'Maria K.', b: 'Maria Kovacs', kind: 'Person', pct: 94, method: 'embedding' },
  { id: 'm2', a: 'Meridian', b: 'Meridian Studio', kind: 'Organization', pct: 91, method: 'embedding' },
];

export function ReviewPreview() {
  const mode = usePreviewMode();
  const [kind, setKind] = useState<'relationships' | 'merges'>('merges');
  const [rels, setRels] = useState(RELATIONSHIPS);
  const [merges, setMerges] = useState(MERGES);
  const [decided, setDecided] = useState({ approved: 0, rejected: 0 });

  const decide = (k: 'relationships' | 'merges', id: string, d: 'approve' | 'reject') => {
    if (k === 'relationships') setRels((r) => r.filter((x) => x.id !== id));
    else setMerges((m) => m.filter((x) => x.id !== id));
    setDecided((s) => ({ approved: s.approved + (d === 'approve' ? 1 : 0), rejected: s.rejected + (d === 'reject' ? 1 : 0) }));
  };

  const buttons = (k: 'relationships' | 'merges', id: string) => (
    <span className="xs-actions">
      <button type="button" className="xs-btn" onClick={() => decide(k, id, 'approve')}>
        <Icon name="check" size={12} /> Approve
      </button>
      <button type="button" className="xs-btn xs-btn--ghost" onClick={() => decide(k, id, 'reject')}>
        <Icon name="x" size={12} /> Reject
      </button>
    </span>
  );

  const list = kind === 'relationships' ? rels : merges;

  return (
    <div className="rp xs" data-mode={mode} data-theme={mode}>
      <div className="xs-card">
        <header className="xs-bar">
          <span className="xs-crumb">
            <Icon name="brain" size={13} /> Memory <Icon name="chevron-right" size={11} /> <b>Review</b>
          </span>
          <span className="xs-sample">Sample data</span>
        </header>

        <section className="xs-section" aria-label="Proposed connections">
          <div className="xs-section-head">
            <h4><Icon name="share-2" size={14} /> Proposed connections</h4>
            {decided.approved + decided.rejected > 0 && (
              <span className="xs-muted">{decided.approved} approved · {decided.rejected} rejected</span>
            )}
          </div>

          <div className="xs-pills" role="tablist">
            <button type="button" role="tab" aria-selected={kind === 'relationships'} className={`xs-pill${kind === 'relationships' ? ' is-on' : ''}`} onClick={() => setKind('relationships')}>
              <Icon name="share-2" size={12} /> Relationships <i>{rels.length}</i>
            </button>
            <button type="button" role="tab" aria-selected={kind === 'merges'} className={`xs-pill${kind === 'merges' ? ' is-on' : ''}`} onClick={() => setKind('merges')}>
              <Icon name="git-merge" size={12} /> Duplicates <i>{merges.length}</i>
            </button>
          </div>

          {list.length === 0 ? (
            <p className="xs-clear"><Icon name="circle-check" size={14} /> All clear — nothing waiting for review.</p>
          ) : (
            <ul className="xs-list">
              {kind === 'relationships'
                ? rels.map((c) => (
                    <li key={c.id} className="xs-row xs-row--wrap">
                      <span className="xs-main">
                        <span className="xs-line"><b>{c.a}</b> <em>{c.type}</em> <b>{c.b}</b></span>
                        <small>Mentioned together in {c.passages} passages</small>
                      </span>
                      {buttons('relationships', c.id)}
                    </li>
                  ))
                : merges.map((c) => (
                    <li key={c.id} className="xs-row xs-row--wrap">
                      <span className="xs-main">
                        <span className="xs-line"><b>{c.a}</b> <em>may be the same as</em> <b>{c.b}</b></span>
                        <small>{c.kind} · {c.pct}% similar ({c.method})</small>
                      </span>
                      {buttons('merges', c.id)}
                    </li>
                  ))}
            </ul>
          )}
        </section>
      </div>
    </div>
  );
}
