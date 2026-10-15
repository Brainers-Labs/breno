import React from 'react';

/**
 * The hero's picture: the product on a desktop and on a phone, over the silk the
 * page draws behind the whole hero.
 *
 * The desktop is a window with the Ask screen in it: a question and its answer
 * with numbered citations, and the three sources it cites. The phone is the same
 * memory in the pocket: the decision the answer rests on, and what it rests on,
 * drawn as the bare screen with a shadow. A small toast floats between them and
 * cycles between "Searching" and "Answer ready". Everything is drawn from the
 * sample in components/landing/screens (the billing-queue example), and every
 * card says so ("Sample data").
 *
 * Each device sits in its own layer. SolutionsMotion writes the page's scroll
 * into --sc and the layers rise against it by their --depth (no pointer
 * tracking). The arrival (data-rv) is on the device, the idle float on its
 * `translate`, the scroll depth on the layer, so the three never overwrite each other.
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
    <Layer depth={14}>
      <div className="sl-dev sl-dev--desk" data-rv="fly-l" style={{ '--d': '0.15s' } as React.CSSProperties}>
        <div className="sl-dev__chrome" aria-hidden="true">
          <i /><i /><i />
          <span className="sl-dev__url">app.breno.ng/ask</span>
        </div>
        <div className="sl-dev__body">
          <article className="sl-pane sl-pane--ask">
            <header className="sl-mini__bar"><b>Ask</b><span>Sample data</span></header>
            <p className="sl-mini__q">Why did we move billing events to a queue?</p>
            <p className="sl-mini__a">
              After the March outage, billing events moved to a queue, because synchronous webhooks dropped events when the billing service was slow<i>1</i>. The team chose the queue for its retries and dead-lettering<i>2</i>, and it shipped in the October release<i>3</i>.
            </p>
            <footer className="sl-mini__foot"><b>3 sources</b><span>91% confidence</span></footer>
          </article>
          <article className="sl-pane sl-pane--sources">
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
        </div>
      </div>
    </Layer>

    <Layer depth={34}>
      <div className="sl-dev sl-dev--phone" data-rv="fly-r" style={{ '--d': '0.4s' } as React.CSSProperties}>
        <div className="sl-dev__screen">
          <header className="sl-mini__bar"><b>Decision</b><span className="sl-mini__pill">Active</span></header>
          <p className="sl-mini__d">Move billing events to a queue</p>
          <small>Decided Sep 21, 2026 · ADR-048</small>
          <p className="sl-phone__rests">Rests on</p>
          <ul>
            {SOURCES.slice(1).map((s) => (
              <li key={s.title}>
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={s.logo} alt="" width="14" height="14" />
                <span>{s.title.split(':')[0]}</span>
              </li>
            ))}
          </ul>
          <nav className="sl-phone__tabs" aria-hidden="true">
            <span className="is-on">Ask</span>
            <span>Memory</span>
            <span>Sources</span>
          </nav>
        </div>
      </div>
    </Layer>

    <Layer depth={52}>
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
