import React from 'react';
import { POOL, type Connector } from './data';
import './connector-slider.css';

// The app's LogoBanner, for the landing: two rows of app logos drifting in
// opposite directions across the aurora, deal-alternated from the same pool.
// Decorative, like the app's (aria-hidden); the section's text names the apps
// that matter. Each row is rendered four times: the loop shifts by half the row (two copies), so it
// is seamless, and the row is wide enough to fill a wide screen in the reverse direction. The logos are
// small SVGs (about 52 KB for all of them), so they load eagerly: a lazy image in
// a moving row leaves blank tiles on screen.

const rows: Connector[][] = [POOL.filter((_, i) => i % 2 === 0), POOL.filter((_, i) => i % 2 === 1)];

export function ConnectorSlider() {
  return (
    <div className="cs" aria-hidden="true">
      <div className="cs-blob cs-blob--violet" />
      <div className="cs-blob cs-blob--warm" />
      <div className="cs-rows">
        {rows.map((row, r) => (
          <div
            key={r}
            className="cs-row"
            style={{ animationDuration: `${40 + r * 8}s`, animationDirection: r ? 'reverse' : 'normal' }}
          >
            {[...row, ...row, ...row, ...row].map((c, i) => (
              <span key={`${c.key}-${i}`} className="cs-tile" title={c.name}>
                <span className="cs-logo">
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img src={`/assets/connectors/${c.key}.svg`} alt="" draggable={false} />
                </span>
              </span>
            ))}
          </div>
        ))}
      </div>
    </div>
  );
}
