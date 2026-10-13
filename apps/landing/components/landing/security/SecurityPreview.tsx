'use client';

import React, { useEffect, useState } from 'react';
import { Icon, type IconName } from '../dashboard/icons';
import '../dashboard/tokens.css';
import './security-preview.css';

// "Who sees what, and what happened": the item's Access panel next to the Audit
// list, both as the app draws them. Changing access here adds a row to the
// trail, and rows are only ever added, never edited, which is exactly how the
// database now treats the audit table. Fixed demo data, no API.

type Sev = 'info' | 'warning' | 'critical';

interface Ev {
  id: string;
  sev: Sev;
  title: string;
  actor: string;
  detail: string;
  when: string;
  action: string;
  outcome: string;
  resource: string;
  ip: string;
  before?: Record<string, string>;
  after?: Record<string, string>;
}

const SEV: Record<Sev, { label: string; icon: IconName }> = {
  info: { label: 'Info', icon: 'circle-check' },
  warning: { label: 'Warning', icon: 'triangle-alert' },
  critical: { label: 'Critical', icon: 'shield-alert' },
};

const SENSITIVITIES = [
  { value: 'public', label: 'Public', help: 'Fine to share outside the workspace.' },
  { value: 'internal', label: 'Internal', help: 'Anyone in the workspace who can see it.' },
  { value: 'confidential', label: 'Confidential', help: 'Only people an admin has cleared for Confidential.' },
  { value: 'restricted', label: 'Restricted', help: 'Only people an admin has cleared for Restricted.' },
];

const VISIBILITY_HELP = {
  workspace: 'Anyone in the workspace who can read its space and sensitivity can find it.',
  private: 'Only you can find, open or get answers from it. Workspace admins included.',
};

const SEED: Ev[] = [
  {
    id: 's1', sev: 'info', title: 'Invited a member', actor: 'Ada L.', detail: '/team/invitations', when: '12 min ago',
    action: 'user:invite', outcome: 'success', resource: 'user · sam@meridian.studio', ip: '203.0.113.24',
  },
  {
    id: 's2', sev: 'critical', title: 'Updated · document', actor: 'Sam T.', detail: '/documents/9f2c…/sensitivity', when: '1 h ago',
    action: 'PATCH /api/v1/documents/9f2c…', outcome: 'refused', resource: 'document · 9f2c…', ip: '203.0.113.77',
    before: { sensitivity: 'confidential' }, after: { sensitivity: 'public' },
  },
  {
    id: 's3', sev: 'info', title: 'Created · export job', actor: 'Maria K.', detail: '/knowledge/exports', when: '3 h ago',
    action: 'POST /api/v1/knowledge/exports', outcome: 'success', resource: 'export job · 41ab…', ip: '203.0.113.9',
  },
  {
    id: 's4', sev: 'warning', title: 'Created · document', actor: 'Leo M.', detail: '/documents/upload', when: 'Yesterday',
    action: 'POST /api/v1/documents/upload', outcome: 'failure', resource: 'document', ip: '203.0.113.51',
  },
];

const SHOWN = 5;

export function SecurityPreview() {
  const [visibility, setVisibility] = useState<'workspace' | 'private'>('workspace');
  const [sens, setSens] = useState('internal');
  const [space, setSpace] = useState('');
  const [events, setEvents] = useState<Ev[]>(SEED);
  const [open, setOpen] = useState<string | null>(null);
  const [mode, setMode] = useState<'light' | 'dark'>('light');

  // Follow the page's theme when it declares one.
  useEffect(() => {
    const root = document.documentElement;
    const sync = () => {
      const t = root.getAttribute('data-theme');
      if (t === 'dark' || t === 'light') setMode(t);
    };
    sync();
    const mo = new MutationObserver(sync);
    mo.observe(root, { attributes: true, attributeFilter: ['data-theme'] });
    return () => mo.disconnect();
  }, []);

  // A change to the item is a new row at the top of the trail; nothing already
  // in the trail is touched.
  const record = (field: string, before: string, after: string) => {
    const id = `n${Date.now()}`;
    setEvents((evs) => [
      {
        id, sev: 'info', title: 'Updated · document', actor: 'You', detail: `/documents/4d1e…/${field}`, when: 'Just now',
        action: 'PATCH /api/v1/documents/4d1e…', outcome: 'success', resource: 'document · 4d1e…', ip: '203.0.113.10',
        before: { [field]: before }, after: { [field]: after },
      },
      ...evs,
    ]);
    setOpen(id);
  };

  const sensHelp = SENSITIVITIES.find((s) => s.value === sens)?.help;
  const shown = events.slice(0, SHOWN);
  const earlier = events.length - shown.length;

  return (
    <div className="sp" data-mode={mode}>
      <div className="sp-grid">
        {/* ------------------------------------------------------------ access */}
        <section className="sp-card" aria-label="Access">
          <header className="sp-head"><h4>Access</h4></header>
          <div className="sp-body">
            <div className="sp-field">
              <label>Visibility</label>
              <div className="sp-seg" role="radiogroup" aria-label="Visibility">
                {(['workspace', 'private'] as const).map((v) => (
                  <button
                    key={v}
                    type="button"
                    role="radio"
                    aria-checked={visibility === v}
                    className={visibility === v ? 'is-on' : ''}
                    onClick={() => {
                      if (v !== visibility) record('visibility', visibility, v);
                      setVisibility(v);
                    }}
                  >
                    {v === 'private' && <Icon name="lock" size={12} />}
                    {v === 'private' ? 'Only me' : 'Workspace'}
                  </button>
                ))}
              </div>
              <p className="sp-help">{VISIBILITY_HELP[visibility]}</p>
            </div>

            <div className="sp-field">
              <label htmlFor="sp-sens">Sensitivity</label>
              <div className="sp-select">
                <select
                  id="sp-sens"
                  value={sens}
                  onChange={(e) => {
                    record('sensitivity', sens, e.target.value);
                    setSens(e.target.value);
                  }}
                >
                  {SENSITIVITIES.map((s) => <option key={s.value} value={s.value}>{s.label}</option>)}
                </select>
                <Icon name="chevron-down" size={14} />
              </div>
              <p className="sp-help">{sensHelp} You can only pick labels you’re cleared to read.</p>
            </div>

            <div className="sp-field">
              <label htmlFor="sp-space">Space</label>
              <div className="sp-select">
                <select
                  id="sp-space"
                  value={space}
                  onChange={(e) => {
                    record('space', space || 'none', e.target.value || 'none');
                    setSpace(e.target.value);
                  }}
                >
                  <option value="">Not in a space</option>
                  <option value="board">Board</option>
                </select>
                <Icon name="chevron-down" size={14} />
              </div>
              <p className="sp-help">
                {space ? 'Only members of this space can find it.' : 'Not in a space: anyone in the workspace who can see it.'}
              </p>
            </div>
          </div>
          <p className="sp-foot"><Icon name="shield-check" size={14} /> Answers only draw on what each person can read.</p>
        </section>

        {/* -------------------------------------------------------------- audit */}
        <section className="sp-card" aria-label="Audit">
          <header className="sp-head">
            <h4>Audit</h4>
            <span className="sp-chip">Last 7 days</span>
          </header>
          <div className="sp-search" aria-hidden="true"><Icon name="search" size={13} /> Search events</div>
          <ul className="sp-events">
            {shown.map((e) => {
              const isOpen = open === e.id;
              return (
                <li key={e.id} className={e.id.startsWith('n') ? 'is-new' : ''}>
                  <button type="button" className="sp-ev" aria-expanded={isOpen} onClick={() => setOpen(isOpen ? null : e.id)}>
                    <span className="sp-sev"><Icon name={SEV[e.sev].icon} size={13} /><span className="sp-sev-l">{SEV[e.sev].label}</span></span>
                    <span className="sp-ev-main">
                      <b>{e.title}</b>
                      <small>{e.actor} · <code>{e.detail}</code></small>
                    </span>
                    <time>{e.when}</time>
                    <Icon name="chevron-down" size={14} className={isOpen ? 'is-flip' : ''} />
                  </button>
                  {isOpen && (
                    <div className="sp-detail">
                      <dl>
                        <div><dt>Action</dt><dd>{e.action}</dd></div>
                        <div><dt>Outcome</dt><dd>{e.outcome}</dd></div>
                        <div><dt>Resource</dt><dd>{e.resource}</dd></div>
                        <div><dt>Actor</dt><dd>{e.actor}</dd></div>
                        <div><dt>IP address</dt><dd>{e.ip}</dd></div>
                      </dl>
                      {e.before && e.after && (
                        <div className="sp-diff">
                          <div><p>Before</p><pre>{JSON.stringify(e.before, null, 2)}</pre></div>
                          <div><p>After</p><pre>{JSON.stringify(e.after, null, 2)}</pre></div>
                        </div>
                      )}
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
          {earlier > 0 && <p className="sp-more">+ {earlier} earlier {earlier === 1 ? 'event' : 'events'}</p>}
        </section>
      </div>
    </div>
  );
}
