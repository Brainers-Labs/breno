'use client';

import React, { useEffect, useState } from 'react';
import { Icon } from '../dashboard/icons';
import '../dashboard/tokens.css';
import './workspace-preview.css';

// "Cloud today, private next", shown with the app's own workspace switcher:
// the "Workspaces" menu from the sidebar, with each workspace's role and size.
// Switching moves the check and swaps the figures underneath, which is the
// isolation story told by the product itself. Below it, where Breno runs today
// and what is still to come, as an icon plus a label. Fixed demo data, no API.

interface Workspace {
  id: string;
  name: string;
  role: 'Owner' | 'Member';
  people: number;
  items: number;
  sources: number;
}

const WORKSPACES: Workspace[] = [
  { id: 'm', name: 'Meridian Studio', role: 'Owner', people: 12, items: 1248, sources: 5 },
  { id: 'p', name: 'Personal', role: 'Owner', people: 1, items: 36, sources: 1 },
  { id: 'n', name: 'Northwind Labs', role: 'Member', people: 48, items: 5902, sources: 9 },
];

const WHERE: { icon: 'cloud' | 'server' | 'lock'; name: string; state: 'Available' | 'Soon' }[] = [
  { icon: 'cloud', name: 'Multi-tenant cloud', state: 'Available' },
  { icon: 'server', name: 'Private VPC', state: 'Soon' },
  { icon: 'lock', name: 'On-premise', state: 'Soon' },
];

const fmt = (n: number) => n.toLocaleString('en-US');
const people = (n: number) => (n <= 1 ? 'Just you' : `${n} people`);

export function WorkspacePreview() {
  const [active, setActive] = useState('m');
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

  const ws = WORKSPACES.find((w) => w.id === active) as Workspace;

  return (
    <div className="wp" data-mode={mode} data-theme={mode}>
      <div className="wp-menu" role="menu" aria-label="Workspaces">
        <p className="wp-label">Workspaces</p>
        {WORKSPACES.map((w) => (
          <button
            key={w.id}
            type="button"
            role="menuitemradio"
            aria-checked={w.id === active}
            className={`wp-row${w.id === active ? ' is-active' : ''}`}
            onClick={() => setActive(w.id)}
          >
            <span className="wp-avatar">{w.name.slice(0, 1)}</span>
            <span className="wp-row-main">
              <b>{w.name}</b>
              <small>{w.role} · {people(w.people)}</small>
            </span>
            {w.id === active && <Icon name="check" size={13} />}
          </button>
        ))}
        <p className="wp-new"><Icon name="plus" size={13} /> New workspace</p>
      </div>

      <div className="wp-stats" aria-live="polite">
        <p className="wp-stats-title">In {ws.name}</p>
        <dl>
          <div><dt>Items</dt><dd>{fmt(ws.items)}</dd></div>
          <div><dt>People</dt><dd>{fmt(ws.people)}</dd></div>
          <div><dt>Sources</dt><dd>{fmt(ws.sources)}</dd></div>
        </dl>
        <p className="wp-note">Each workspace is isolated. Its items, people and sources are never mixed with another&apos;s.</p>
      </div>

      <ul className="wp-where" aria-label="Where Breno runs">
        {WHERE.map((w) => (
          <li key={w.name} className={w.state === 'Soon' ? 'is-soon' : ''}>
            <Icon name={w.icon} size={14} />
            <span>{w.name}</span>
            <em>
              <Icon name={w.state === 'Available' ? 'check' : 'clock'} size={11} strokeWidth={2} />
              {w.state}
            </em>
          </li>
        ))}
      </ul>
    </div>
  );
}
