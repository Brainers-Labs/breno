'use client';

import React, { useState } from 'react';
import { Icon } from '../dashboard/icons';
import { usePreviewMode } from '../preview-mode';
import '../dashboard/tokens.css';
import '../app-screens.css';

// "Version history", shown with the product's own screen: the Versions tab of a
// note. Only notes keep versions, and the real tab lists each earlier version
// with who edited it and when, lets you view it, and restores it, keeping the
// text it replaces as a new version. Nothing here goes beyond that: there is no
// diff or compare view in the product, so there is none here. Fixed sample data,
// no API.

interface Version {
  v: number;
  first: string; // the first line of the text, as the app shows it
  by: string;
  at: string;
}

const CURRENT = 'Pro plan pricing: decision. Raise to $39 from 1 November';

const START: Version[] = [
  { v: 3, first: 'Pro plan pricing: draft. $29 to $35, keep the annual discount', by: 'Dan A.', at: '9 Oct 2026, 11:40 AM' },
  { v: 2, first: 'Pro plan pricing: notes from the finance review', by: 'Maria K.', at: '5 Oct 2026, 3:15 PM' },
  { v: 1, first: 'Pro plan pricing: first notes', by: 'Maria K.', at: '2 Oct 2026, 9:05 AM' },
];

const TABS = ['Content', 'Ask', 'Quiz', 'Connections', 'Graph'];

export function VersionPreview() {
  const mode = usePreviewMode();
  const [versions, setVersions] = useState<Version[]>(START);
  const [current, setCurrent] = useState(CURRENT);
  const [msg, setMsg] = useState<string | null>(null);

  const restore = (v: Version) => {
    // The text being replaced is kept as the next version, as the product does.
    const kept = versions[0].v + 1;
    setVersions([{ v: kept, first: current, by: 'Maria K.', at: 'Just now' }, ...versions]);
    setCurrent(v.first);
    setMsg(`Restored version ${v.v}. The text it replaced is kept as version ${kept}.`);
  };

  return (
    <div className="vp xs" data-mode={mode} data-theme={mode}>
      <div className="xs-card">
        <header className="xs-bar">
          <span className="xs-crumb">
            <Icon name="library" size={13} /> Knowledge <Icon name="chevron-right" size={11} /> <b>Pro plan pricing</b>
          </span>
          <span className="xs-sample">Sample note</span>
        </header>

        <nav className="xs-tabs" aria-label="Item sections">
          {TABS.map((t) => (
            <span key={t} className="xs-tab">{t}</span>
          ))}
          <span className="xs-tab is-on">Versions · {versions.length}</span>
        </nav>

        <p className="xs-current">
          <b>Current text</b>
          <span>{current}</span>
        </p>

        {msg && (
          <p className="xs-notice" role="status">
            <Icon name="circle-check" size={14} /> {msg}
          </p>
        )}

        <ul className="xs-list">
          {versions.map((v) => (
            <li key={v.v} className="xs-row">
              <span className="xs-badge">v{v.v}</span>
              <span className="xs-main">
                <b>{v.first}</b>
                <small>{v.by} · {v.at}</small>
              </span>
              <button type="button" className="xs-btn xs-btn--ghost">
                <Icon name="eye" size={12} /> View
              </button>
              <button type="button" className="xs-btn" onClick={() => restore(v)} title="Make this the current text (the current text is kept as a version)">
                <Icon name="rotate-ccw" size={12} /> Restore
              </button>
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
