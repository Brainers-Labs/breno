import React from 'react';

/**
 * The hero's picture: a ribbon of gradient, and four small cards over it.
 *
 * The cards are not the full screens (the feature cards below carry those):
 * each is one idea cut out of the Ask and Decisions screens, with the same
 * sample data, so a phone gets a handful of short lines instead of two screens
 * of text. The question and its answer, the three sources the answer cites, the
 * decision the answer rests on, and a toast. Everything here is drawn from the
 * sample in components/landing/screens (the billing-queue example); nothing is
 * new data. The cards are glass: they tint with the ribbon beneath them.
 *
 * Each card sits in its own layer, and SolutionsMotion moves the layers against
 * the pointer by their --depth. The arrival (data-rv) is on the card, the idle
 * float on the card's `translate`, the parallax on the layer, so the three do
 * not overwrite each other.
 */
const SOURCES = [
  { logo: '/assets/logos/slack.svg', app: 'Slack', title: 'Incident review: billing webhook outage', match: '91% match' },
  { logo: '/assets/connectors/github-app.svg', app: 'GitHub', title: 'ADR-048: Event bus for billing', match: '88% match' },
  { logo: '/assets/connectors/linear.svg', app: 'Linear', title: 'BILL-212: Move billing events to the queue', match: '76% match' },
];

const Layer = ({ depth, children }: { depth: number; children: React.ReactNode }) => (
  <div className="sl-layer" style={{ '--depth': depth } as React.CSSProperties}>{children}</div>
);

export const HeroStage: React.FC = () => (
  <div className="sl-stage">
    <div className="sl-ribbon" aria-hidden="true" data-rv="ribbon">
      <span className="sl-ribbon__field" />
      <span className="sl-ribbon__streaks" />
      <span className="sl-ribbon__grain" />
    </div>

    <Layer depth={14}>
      <article className="sl-mini sl-mini--ask" data-rv="fly-l" style={{ '--d': '0.15s' } as React.CSSProperties}>
        <header className="sl-mini__bar"><b>Ask</b><span>Sample data</span></header>
        <p className="sl-mini__q">Why did we move billing events to a queue?</p>
        <p className="sl-mini__a">
          After the March outage, billing events moved to a queue, because synchronous webhooks dropped events when the billing service was slow<i>1</i>. The team chose the queue for its retries and dead-lettering<i>2</i>, and it shipped in the October release<i>3</i>.
        </p>
        <footer className="sl-mini__foot"><b>3 sources</b><span>91% confidence</span></footer>
      </article>
    </Layer>

    <Layer depth={28}>
      <article className="sl-mini sl-mini--sources" data-rv="fly-r" style={{ '--d': '0.35s' } as React.CSSProperties}>
        <header className="sl-mini__bar"><b>Sources</b><span>cited</span></header>
        <ol>
          {SOURCES.map((s, i) => (
            <li key={s.title}>
              <span className="sl-mini__n">{i + 1}</span>
              {/* eslint-disable-next-line @next/next/no-img-element */}
              <img src={s.logo} alt="" width="16" height="16" />
              <span className="sl-mini__t"><b>{s.title}</b><small>{s.app} · {s.match}</small></span>
            </li>
          ))}
        </ol>
      </article>
    </Layer>

    <Layer depth={40}>
      <article className="sl-mini sl-mini--decision" data-rv="fly-r" style={{ '--d': '0.5s' } as React.CSSProperties}>
        <header className="sl-mini__bar"><b>Decision</b><span className="sl-mini__pill">Active</span></header>
        <p className="sl-mini__d">Move billing events to a queue</p>
        <small>Decided Sep 21, 2026 · ADR-048</small>
      </article>
    </Layer>

    <Layer depth={54}>
      <div className="sl-toast" data-rv="pop" style={{ '--d': '0.7s' } as React.CSSProperties} role="status">
        <span className="sl-toast__state sl-toast__state--busy">
          <span className="sl-toast__spin" aria-hidden="true" />
          <span><b>Searching</b><small>5 connected sources</small></span>
        </span>
        <span className="sl-toast__state sl-toast__state--done">
          <span className="sl-toast__tick" aria-hidden="true">
            <svg viewBox="0 0 16 16" width="12" height="12" fill="none" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round" strokeLinejoin="round"><path d="m3.5 8.5 3 3 6-7" /></svg>
          </span>
          <span><b>Answer ready</b><small>3 sources cited</small></span>
        </span>
      </div>
    </Layer>
  </div>
);
