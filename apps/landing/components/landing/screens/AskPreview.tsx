'use client';

import React, { useState } from 'react';
import { Icon } from '../dashboard/icons';
import { usePreviewMode } from '../preview-mode';
import '../dashboard/tokens.css';
import '../app-screens.css';
import './screens.css';

// The Ask screen, for "Engineering". It mirrors the app's chat: a question, an
// answer whose claims carry numbered citations (hovering one shows the source's
// title, the quoted passage, where it came from and its match score), and the
// answer footer: "N sources", a confidence figure, "Why this answer?" and
// feedback. Opening "N sources" lists each source with its match score, where it
// came from, the quote, and "Open source" / "Open in <app>". Every source is from
// an app that really ingests (Slack, GitHub, Linear). Fixed sample data, no API.

interface Source {
  n: number;
  title: string;
  from: string; // "Slack · @dana.r · updated Mar 14, 2026"
  app: string;
  quote: string;
  match: number;
}

const QUESTION = 'Why did we move billing events to a queue?';

const SOURCES: Source[] = [
  {
    n: 1,
    title: 'Incident review: billing webhook outage',
    from: 'Slack · @dana.r · updated Mar 14, 2026',
    app: 'Slack',
    quote: 'Webhooks timed out while billing was slow, and 38 events were never retried.',
    match: 91,
  },
  {
    n: 2,
    title: 'ADR-048: Event bus for billing',
    from: 'GitHub · @leo.m · updated Sep 20, 2026',
    app: 'GitHub',
    quote: 'We considered a database outbox, but the queue gives us retries and dead-lettering without new code.',
    match: 88,
  },
  {
    n: 3,
    title: 'BILL-212: Move billing events to the queue',
    from: 'Linear · @maria.k · updated Oct 7, 2026',
    app: 'Linear',
    quote: 'Released in 2026.10; the old webhook path is removed.',
    match: 76,
  },
];

const cite = (n: number) => SOURCES.find((s) => s.n === n) as Source;

function Cite({ n }: { n: number }) {
  const s = cite(n);
  return (
    <span className="xs-citewrap">
      <button type="button" className="xs-cite" aria-label={`Source ${n}: ${s.title}`}>{n}</button>
      <span className="xs-tip" role="tooltip">
        <b>{s.title}</b>
        <i>&ldquo;{s.quote}&rdquo;</i>
        <small>{s.from}</small>
        <em>{s.match}% match</em>
      </span>
    </span>
  );
}

export function AskPreview({ mode: force }: { mode?: 'light' | 'dark' } = {}) {
  const mode = usePreviewMode(force);
  const [open, setOpen] = useState(true);
  const [rated, setRated] = useState(false);

  return (
    <div className="ap xs" data-mode={mode} data-theme={mode}>
      <div className="xs-card">
        <header className="xs-bar">
          <span className="xs-crumb">
            <Icon name="message-square" size={13} /> <b>Ask</b>
          </span>
          <span className="xs-sample">Sample data</span>
        </header>

        <p className="xs-question">{QUESTION}</p>

        <div className="xs-answer">
          <p>
            After the March outage, billing events moved to a queue, because synchronous webhooks dropped events when the
            billing service was slow<Cite n={1} />. The team compared a database outbox with a managed queue and chose the
            queue for its retries and dead-lettering<Cite n={2} />. The change shipped in the October release<Cite n={3} />.
          </p>

          <div className="xs-foot">
            <button type="button" className="xs-foot__btn" aria-expanded={open} onClick={() => setOpen((v) => !v)}>
              <Icon name={open ? 'chevron-up' : 'chevron-down'} size={13} /> {SOURCES.length} sources
            </button>
            <span>91% confidence</span>
            <button type="button" className="xs-foot__link" title="In the app this opens the explanation of how the answer was reached">
              Why this answer?
            </button>
            <span className="xs-foot__rate">
              {rated ? (
                <span><Icon name="circle-check" size={13} /> Thanks</span>
              ) : (
                <>
                  <button type="button" className="xs-icon-btn" aria-label="Helpful" onClick={() => setRated(true)}>
                    <Icon name="thumbs-up" size={13} />
                  </button>
                  <button type="button" className="xs-icon-btn" aria-label="Not helpful" onClick={() => setRated(true)}>
                    <Icon name="thumbs-down" size={13} />
                  </button>
                </>
              )}
            </span>
          </div>

          {open && (
            <ol className="xs-sources">
              {SOURCES.map((s) => (
                <li key={s.n} className="xs-source">
                  <div className="xs-source__top">
                    <b>{s.title}</b>
                    <span>{s.match}% match</span>
                  </div>
                  <small>{s.from}</small>
                  <p>&ldquo;{s.quote}&rdquo;</p>
                  <div className="xs-source__links">
                    <span>Open source</span>
                    <span>Open in {s.app}</span>
                  </div>
                </li>
              ))}
            </ol>
          )}
        </div>
      </div>
    </div>
  );
}
