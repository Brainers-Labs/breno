'use client';

import React, { useState } from 'react';
import { Icon, type IconName } from '../dashboard/icons';
import { usePreviewMode } from '../preview-mode';
import '../dashboard/tokens.css';
import '../app-screens.css';
import './screens.css';

// Memory → Decisions and the graph's time travel, for "Leadership". The
// decision cards carry what the app's do: the decision, its status (Active,
// Superseded or Reversed, each with an icon and a label), why it was made, what
// else was considered, when it was decided, where it came from, and what
// replaced it. The slider mirrors the graph's time-travel bar: it asks how many
// relationships Breno knew about at an earlier moment, over the last 14 days in
// six-hour steps. The app answers from a real as-of API; here the counts are
// fixed sample numbers. No API.

type Status = 'active' | 'superseded' | 'reversed';
interface Decision {
  id: string;
  name: string;
  status: Status;
  why?: string;
  considered?: string;
  decided: string;
  from: { icon: IconName; label: string };
  replacedBy?: string;
}

const STATUS: Record<Status, { label: string; icon: IconName }> = {
  active: { label: 'Active', icon: 'circle-check' },
  superseded: { label: 'Superseded', icon: 'history' },
  reversed: { label: 'Reversed', icon: 'undo-2' },
};

const DECISIONS: Decision[] = [
  {
    id: 'd1',
    name: 'Raise the Pro plan to $39',
    status: 'active',
    why: 'Costs per seat rose, and the finance review supported $39.',
    considered: '$35, usage-based pricing',
    decided: 'Oct 12, 2026',
    from: { icon: 'video', label: 'Meeting' },
  },
  {
    id: 'd2',
    name: 'Move billing events to a queue',
    status: 'active',
    why: 'Retries and dead-lettering without new code.',
    considered: 'A database outbox',
    decided: 'Sep 21, 2026',
    from: { icon: 'file-text', label: 'ADR-048' },
  },
  {
    id: 'd3',
    name: 'Price the Pro plan at $29',
    status: 'superseded',
    decided: 'Mar 2, 2025',
    from: { icon: 'file-text', label: 'Pricing notes' },
    replacedBy: 'Raise the Pro plan to $39',
  },
];

const STEPS = 14 * 4; // the last 14 days in 6-hour steps, as the app's bar does
const NOW_COUNT = 214;
// A fixed, gently rising curve of "relationships known" over those two weeks.
const countAt = (s: number) => Math.round(NOW_COUNT * (0.58 + 0.42 * Math.pow(s / STEPS, 1.35)));

const stepDate = (s: number) => {
  const d = new Date(Date.UTC(2026, 9, 14, 12, 0, 0)); // sample "now": Oct 14, 2026
  d.setUTCHours(d.getUTCHours() - (STEPS - s) * 6);
  return d.toLocaleString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', timeZone: 'UTC' });
};

export function DecisionsPreview() {
  const mode = usePreviewMode();
  const [filter, setFilter] = useState<'all' | 'active' | 'replaced'>('all');
  const [q, setQ] = useState('');
  const [step, setStep] = useState(STEPS);

  const shown = DECISIONS.filter((d) => {
    if (filter === 'active' && d.status !== 'active') return false;
    if (filter === 'replaced' && d.status === 'active') return false;
    return !q.trim() || d.name.toLowerCase().includes(q.trim().toLowerCase());
  });
  const activeCount = DECISIONS.filter((d) => d.status === 'active').length;
  const isNow = step === STEPS;
  const count = countAt(step);
  const pct = Math.round((count / NOW_COUNT) * 100);

  return (
    <div className="dsp xs" data-mode={mode} data-theme={mode}>
      <div className="xs-card">
        <header className="xs-bar">
          <span className="xs-crumb">
            <Icon name="brain" size={13} /> Memory <Icon name="chevron-right" size={11} /> <b>Decisions</b>
          </span>
          <span className="xs-sample">Sample data</span>
        </header>

        <div className="xs-search">
          <Icon name="search" size={13} />
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search decisions" aria-label="Search decisions" />
        </div>

        <div className="xs-pills" role="tablist">
          {(
            [
              ['all', 'All', DECISIONS.length],
              ['active', 'Active', activeCount],
              ['replaced', 'Replaced', DECISIONS.length - activeCount],
            ] as const
          ).map(([k, label, n]) => (
            <button key={k} type="button" role="tab" aria-selected={filter === k} className={`xs-pill${filter === k ? ' is-on' : ''}`} onClick={() => setFilter(k)}>
              {label} <i>{n}</i>
            </button>
          ))}
        </div>

        <div className="xs-decs">
          {shown.length === 0 && <p className="xs-clear">Nothing matches.</p>}
          {shown.map((d) => {
            const st = STATUS[d.status];
            return (
              <article key={d.id} className="xs-dec">
                <span className="xs-bubble"><Icon name="scale" size={15} /></span>
                <div className="xs-dec__main">
                  <div className="xs-dec__top">
                    <b className={d.status !== 'active' ? 'is-muted' : ''}>{d.name}</b>
                    <span className="xs-status"><Icon name={st.icon} size={10} /> {st.label}</span>
                  </div>
                  {d.why && <p className="xs-dec__why"><b>Why: </b>{d.why}</p>}
                  {d.considered && <p className="xs-dec__small">Also considered: {d.considered}</p>}
                  <div className="xs-dec__meta">
                    <span><Icon name="calendar" size={11} /> Decided {d.decided}</span>
                    <span className="xs-dec__link"><Icon name={d.from.icon} size={11} /> {d.from.label}</span>
                    {d.replacedBy && <span><Icon name="history" size={11} /> Replaced by &ldquo;{d.replacedBy}&rdquo;</span>}
                  </div>
                </div>
              </article>
            );
          })}
        </div>

        <div className="xs-travel">
          <span className="xs-travel__name"><Icon name="history" size={14} /> Time travel</span>
          <input
            type="range"
            min={0}
            max={STEPS}
            step={1}
            value={step}
            onChange={(e) => setStep(parseInt(e.target.value, 10))}
            aria-label="Graph as-of time"
          />
          <span className="xs-travel__read">
            {isNow ? (
              <><b>Now</b> · {NOW_COUNT} relationships known</>
            ) : (
              <>As of <b>{stepDate(step)}</b> · {count} relationships ({pct}% of today)</>
            )}
          </span>
        </div>
      </div>
    </div>
  );
}
