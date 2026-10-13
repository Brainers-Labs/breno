'use client';

import React, { useEffect, useState } from 'react';

const LINES = ['Organizational Intelligence,', 'that stays with you.'];
const FULL = LINES.join('\n');
const TICK_MS = 55;
const START_DELAY_MS = 350;

/**
 * The hero headline, typed out left to right in the page's gradient.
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
      setCount(FULL.length);
      return;
    }
    let n = 0;
    let timer: ReturnType<typeof setTimeout>;
    const tick = () => {
      n += 1;
      setCount(n);
      if (n < FULL.length) timer = setTimeout(tick, TICK_MS);
    };
    timer = setTimeout(tick, START_DELAY_MS);
    return () => clearTimeout(timer);
  }, []);

  const typed = FULL.slice(0, count);
  const rest = FULL.slice(count);
  const done = count >= FULL.length;

  const render = (text: string) =>
    text.split('\n').map((part, i, arr) => (
      <React.Fragment key={i}>
        {part}
        {i < arr.length - 1 && <br />}
      </React.Fragment>
    ));

  return (
    <h1 className="hero-title hero-type" aria-label={LINES.join(' ')}>
      <span className="hero-type__text" aria-hidden="true">
        {render(typed)}
        <span className="hero-type__rest">{render(rest)}</span>
      </span>
      <span
        className={`hero-type__caret${done ? ' is-done' : ''}`}
        aria-hidden="true"
      />
    </h1>
  );
};
