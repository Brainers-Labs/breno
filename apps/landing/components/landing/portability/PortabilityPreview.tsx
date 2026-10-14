'use client';

import React, { useEffect, useRef, useState } from 'react';
import { Icon } from '../dashboard/icons';
import { usePreviewMode } from '../preview-mode';
import '../dashboard/tokens.css';
import '../app-screens.css';

// "Yours to take with you", shown with the product's own screen: Export, with
// "Export everything" (whole workspace for admins, or just your own items),
// "Quick downloads" (a Markdown archive and a Breno bundle) and "Bring knowledge
// in" (a Breno archive, an Obsidian vault, a Notion export or Markdown). The
// labels are the app's. Starting an export here only plays the build-then-ready
// sequence; nothing is generated. Fixed sample data, no API.

type Scope = 'workspace' | 'mine';
type Phase = 'idle' | 'building' | 'ready';

const FORMATS = ['Breno archive', 'Obsidian vault', 'Notion export', 'Markdown'];

export function PortabilityPreview() {
  const mode = usePreviewMode();
  const [phase, setPhase] = useState<Record<Scope, Phase>>({ workspace: 'idle', mine: 'idle' });
  const [format, setFormat] = useState(1);
  const timers = useRef<number[]>([]);
  useEffect(() => () => timers.current.forEach((t) => window.clearTimeout(t)), []);

  const start = (scope: Scope) => {
    setPhase((p) => ({ ...p, [scope]: 'building' }));
    timers.current.push(window.setTimeout(() => setPhase((p) => ({ ...p, [scope]: 'ready' })), 1300));
  };

  const exportRow = (scope: Scope, icon: 'globe' | 'user', title: string, desc: string, badge?: string) => (
    <li className="xs-row xs-row--wrap">
      <span className="xs-bubble"><Icon name={icon} size={15} /></span>
      <span className="xs-main">
        <b>{title} {badge && <span className="xs-tag">{badge}</span>}</b>
        <small>{desc}</small>
      </span>
      {phase[scope] === 'idle' && (
        <button type="button" className="xs-btn xs-btn--solid" onClick={() => start(scope)}>
          <Icon name="package-open" size={12} /> Start export
        </button>
      )}
      {phase[scope] === 'building' && (
        <span className="xs-muted"><Icon name="refresh-cw" size={12} className="xs-spin" /> Building…</span>
      )}
      {phase[scope] === 'ready' && (
        <button type="button" className="xs-btn">
          <Icon name="download" size={12} /> Download .zip
        </button>
      )}
    </li>
  );

  return (
    <div className="xp xs" data-mode={mode} data-theme={mode}>
      <div className="xs-card">
        <header className="xs-bar">
          <span className="xs-crumb">
            <Icon name="package-open" size={13} /> <b>Export</b>
          </span>
          <span className="xs-sample">Sample data</span>
        </header>

        <section className="xs-section" aria-label="Export everything">
          <div className="xs-section-head">
            <h4><Icon name="download" size={14} /> Export everything</h4>
          </div>
          <p className="xs-desc">Markdown, original files, memory and decisions. Built in the background.</p>
          <ul className="xs-list">
            {exportRow('workspace', 'globe', 'Whole workspace', 'Everything you can read in this workspace.', 'Admins')}
            {exportRow('mine', 'user', 'My knowledge', 'Items you created.')}
          </ul>
        </section>

        <section className="xs-section" aria-label="Quick downloads">
          <div className="xs-section-head">
            <h4><Icon name="file-json" size={14} /> Quick downloads</h4>
          </div>
          <ul className="xs-list">
            <li className="xs-row xs-row--wrap">
              <span className="xs-main">
                <b>Markdown archive (.zip)</b>
                <small>Markdown with frontmatter. Opens in Obsidian or any editor.</small>
              </span>
              <button type="button" className="xs-btn"><Icon name="download" size={12} /> Download</button>
            </li>
            <li className="xs-row xs-row--wrap">
              <span className="xs-main">
                <b>Breno bundle (.json)</b>
                <small>Importable into any Breno workspace.</small>
              </span>
              <button type="button" className="xs-btn"><Icon name="download" size={12} /> Download</button>
            </li>
          </ul>
        </section>

        <section className="xs-section" aria-label="Bring knowledge in">
          <div className="xs-section-head">
            <h4><Icon name="upload" size={14} /> Bring knowledge in</h4>
          </div>
          <ul className="xs-list">
            <li className="xs-row xs-row--wrap">
              <span className="xs-main">
                <b>Archive or single note</b>
                <small>Breno .zip or .json, Obsidian vault, Notion export, or Markdown.</small>
              </span>
              <button
                type="button"
                className="xs-select"
                onClick={() => setFormat((f) => (f + 1) % FORMATS.length)}
                aria-label={`Import format: ${FORMATS[format]}. Click to change.`}
              >
                {FORMATS[format]} <Icon name="chevron-down" size={12} />
              </button>
              <button type="button" className="xs-btn"><Icon name="upload" size={12} /> Choose file</button>
            </li>
          </ul>
        </section>
      </div>
    </div>
  );
}
