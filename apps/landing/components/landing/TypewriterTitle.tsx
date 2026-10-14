'use client';

import React, { useEffect, useState } from 'react';

const LINES = ['Organizational Intelligence,', 'that stays with you.'];
// On phones the headline is this shorter pair, so it stays at two lines. Both
// are in the DOM and CSS shows one, so nothing shifts when the page hydrates.
const SHORT = ['Intelligence', 'that stays with you.'];
const TOTAL = LINES[0].length + 1 + LINES[1].length; // +1 for the line break
const TICK_MS = 55;
const START_DELAY_MS = 350;

/**
 * The hero headline, typed out left to right.
 *
 * Line one is solid ink. Line two carries the headline gradient
 * (`--gradient-headline`), whose every stop clears 4.5:1 on the canvas, so the
 * colour is an accent, not the whole headline.
 *
 * The full text is always in the DOM — the untyped remainder is only
 * transparent — so the layout never shifts as it types, crawlers and screen
 * readers get the whole sentence, and visitors who prefer reduced motion see it
 * at once.
 */
export const TypewriterTitle: React.FC = () => {
  const [count, setCount] = useState(0);

  useEffect(() => {
    if (window.matchMedia('(prefers-reduced-motion: reduce)').matches) {
      setCount(TOTAL);
      return;
    }
    let n = 0;
    let timer: ReturnType<typeof setTimeout>;
    const tick = () => {
      n += 1;
      setCount(n);
      if (n < TOTAL) timer = setTimeout(tick, TICK_MS);
    };
    timer = setTimeout(tick, START_DELAY_MS);
    return () => clearTimeout(timer);
  }, []);

  // Typed text for one version of the headline at the current count.
  const variant = (lines: string[], cls: string) => {
    const [l1, l2] = lines;
    const c1 = Math.min(count, l1.length);
    const c2 = Math.max(0, count - l1.length - 1);
    return (
      <span className={`hero-type__text ${cls}`} aria-hidden="true">
        <span className="hero-type__line">
          {l1.slice(0, c1)}
          <span className="hero-type__rest">{l1.slice(c1)}</span>
        </span>
        <br />
        <span className="hero-type__line hero-type__line--accent">
          {l2.slice(0, c2)}
          <span className="hero-type__rest">{l2.slice(c2)}</span>
        </span>
      </span>
    );
  };
  const done = count >= TOTAL;

  return (
    <h1 className="hero-title hero-type" aria-label={LINES.join(' ')}>
      {variant(LINES, 'hero-type__text--full')}
      {variant(SHORT, 'hero-type__text--short')}
      <span className={`hero-type__caret${done ? ' is-done' : ''}`} aria-hidden="true" />
    </h1>
  );
};
