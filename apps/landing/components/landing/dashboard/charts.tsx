'use client';

import React, { useId, useRef, useState } from 'react';
import type { DayPoint } from './data';

// The four Home charts, drawn by hand (SVG + HTML) so the landing needs no
// chart library. They match the app's: the aurora gradient (--dp-chart-1..3) is
// the indicator, values sit in tooltips and labels, and every chart responds
// to hover. All data is passed in; nothing here fetches or calculates beyond
// scaling to the box.

export const CHART_H = 120;

const fmtDay = (d: Date) => d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' });
const fmtNum = (n: number) => n.toLocaleString('en-US');

function Tip({ left, top, children }: { left: number; top?: number; children: React.ReactNode }) {
  return (
    <div className="dp-tip" style={{ left: `${Math.min(88, Math.max(12, left))}%`, top: top ?? 0 }} role="status">
      {children}
    </div>
  );
}

/** Items kept over 30 days: gradient line over a fading gradient fill, with a crosshair. */
export function GrowthChart({ data }: { data: DayPoint[] }) {
  const uid = useId().replace(/:/g, '');
  const box = useRef<HTMLDivElement>(null);
  const [hover, setHover] = useState<number | null>(null);

  const n = data.length;
  const min = Math.min(...data.map((d) => d.total)) - 1;
  const max = Math.max(...data.map((d) => d.total)) + 1;
  const x = (i: number) => (i / (n - 1)) * 100;
  const y = (v: number) => 100 - ((v - min) / (max - min)) * 86 - 6; // 6% headroom top and bottom
  const line = data.map((d, i) => `${i === 0 ? 'M' : 'L'}${x(i).toFixed(2)},${y(d.total).toFixed(2)}`).join(' ');
  const area = `${line} L100,100 L0,100 Z`;

  const onMove = (e: React.PointerEvent) => {
    const r = box.current?.getBoundingClientRect();
    if (!r || r.width === 0) return;
    const i = Math.round(((e.clientX - r.left) / r.width) * (n - 1));
    setHover(Math.max(0, Math.min(n - 1, i)));
  };

  const p = hover === null ? null : data[hover];
  return (
    <figure className="dp-fig" role="group" aria-label="Items kept over the last 30 days">
      <div
        ref={box}
        className="dp-chart dp-chart--area"
        style={{ height: CHART_H }}
        onPointerMove={onMove}
        onPointerLeave={() => setHover(null)}
      >
        <svg viewBox="0 0 100 100" preserveAspectRatio="none" className="dp-area-svg" aria-hidden="true">
          <defs>
            <linearGradient id={`l${uid}`} gradientUnits="userSpaceOnUse" x1="0" y1="0" x2="100" y2="0">
              <stop offset="0%" style={{ stopColor: 'var(--dp-chart-1)' }} />
              <stop offset="55%" style={{ stopColor: 'var(--dp-chart-2)' }} />
              <stop offset="100%" style={{ stopColor: 'var(--dp-chart-3)' }} />
            </linearGradient>
            <linearGradient id={`f${uid}`} x1="0" y1="0" x2="0" y2="1">
              <stop offset="0%" style={{ stopColor: 'var(--dp-chart-3)', stopOpacity: 0.32 }} />
              <stop offset="100%" style={{ stopColor: 'var(--dp-chart-1)', stopOpacity: 0 }} />
            </linearGradient>
          </defs>
          <path d={area} fill={`url(#f${uid})`} className="dp-area-fill" />
          <path d={line} fill="none" stroke={`url(#l${uid})`} strokeWidth="2.5" vectorEffect="non-scaling-stroke" strokeLinecap="round" strokeLinejoin="round" className="dp-area-line" />
        </svg>
        {p && hover !== null && (
          <>
            <span className="dp-cross" style={{ left: `${x(hover)}%` }} />
            <span className="dp-dot" style={{ left: `${x(hover)}%`, top: `${y(p.total)}%` }} />
            <Tip left={x(hover)} top={Math.max(0, (y(p.total) / 100) * CHART_H - 56)}>
              <b>{fmtDay(p.date)}</b>
              <span>{fmtNum(p.total)} items kept</span>
            </Tip>
          </>
        )}
      </div>
      <div className="dp-ticks" aria-hidden="true">
        {[0, 7, 14, 21, 28].map((i) => (
          <span key={i} style={{ left: `${x(i)}%` }}>{fmtDay(data[i].date)}</span>
        ))}
      </div>
      <figcaption className="dp-sr">{`${fmtNum(data[0].total)} items 30 days ago, ${fmtNum(data[n - 1].total)} items now.`}</figcaption>
    </figure>
  );
}

/** Items added each day: gradient bars; the hovered bar lights up, the rest recede. */
export function DailyBars({ data }: { data: DayPoint[] }) {
  const [hover, setHover] = useState<number | null>(null);
  const max = Math.max(3, ...data.map((d) => d.added));
  const total = data.reduce((s, d) => s + d.added, 0);
  const p = hover === null ? null : data[hover];
  return (
    <figure className="dp-fig" role="group" aria-label="Items added per day">
      <div className="dp-chart dp-bars" style={{ height: CHART_H }} onPointerLeave={() => setHover(null)}>
        {data.map((d, i) => (
          <div key={i} className="dp-bar-slot" onPointerEnter={() => setHover(i)}>
            <span
              className={`dp-bar${hover !== null && hover !== i ? ' is-dim' : ''}`}
              style={{ height: `${(d.added / max) * 100}%`, animationDelay: `${i * 14}ms` }}
            />
          </div>
        ))}
        {p && hover !== null && (
          <Tip left={((hover + 0.5) / data.length) * 100} top={Math.max(0, (1 - p.added / max) * CHART_H - 56)}>
            <b>{fmtDay(p.date)}</b>
            <span>{fmtNum(p.added)} added</span>
          </Tip>
        )}
      </div>
      <div className="dp-ticks" aria-hidden="true">
        {[0, 7, 14, 21, 28].map((i) => (
          <span key={i} style={{ left: `${((i + 0.5) / data.length) * 100}%` }}>{fmtDay(data[i].date)}</span>
        ))}
      </div>
      <figcaption className="dp-sr">{`${total} items added in the last 30 days.`}</figcaption>
    </figure>
  );
}

/** Where items come from: horizontal gradient bars, largest first, with counts. */
export function OriginBars({ data }: { data: { label: string; count: number }[] }) {
  const [hover, setHover] = useState<number | null>(null);
  const max = Math.max(...data.map((d) => d.count));
  const sum = data.reduce((s, d) => s + d.count, 0);
  return (
    <figure className="dp-fig" role="group" aria-label="Items by origin" onPointerLeave={() => setHover(null)}>
      <ul className="dp-origins">
        {data.map((d, i) => (
          <li
            key={d.label}
            className={`dp-origin${hover === i ? ' is-hover' : ''}${hover !== null && hover !== i ? ' is-dim' : ''}`}
            onPointerEnter={() => setHover(i)}
          >
            <span className="dp-origin-label">{d.label}</span>
            <span className="dp-origin-track">
              <span className="dp-origin-fill" style={{ width: `${(d.count / max) * 100}%`, animationDelay: `${i * 70}ms` }} />
            </span>
            <span className="dp-origin-count">{fmtNum(d.count)}</span>
            {hover === i && (
              <span className="dp-tip dp-tip--inline" role="status">
                <b>{d.label}</b>
                <span>{Math.round((d.count / sum) * 100)}% of items kept</span>
              </span>
            )}
          </li>
        ))}
      </ul>
      <figcaption className="dp-sr">{data.map((d) => `${d.label}: ${d.count}`).join('. ')}</figcaption>
    </figure>
  );
}

/** The share of items read successfully: a gradient ring; hover swaps the percentage for the counts. */
export function ReadableRing({ readable, total, processing, failed }: { readable: number; total: number; processing: number; failed: number }) {
  const uid = useId().replace(/:/g, '');
  const [hover, setHover] = useState(false);
  const pct = total > 0 ? Math.round((readable / total) * 100) : 0;
  const R = 41;
  const C = 2 * Math.PI * R;
  return (
    <figure className="dp-fig" role="group" aria-label="Items read successfully">
      <div className="dp-ring" onPointerEnter={() => setHover(true)} onPointerLeave={() => setHover(false)}>
        <svg viewBox="0 0 100 100" aria-hidden="true">
          <defs>
            <linearGradient id={`r${uid}`} x1="0" y1="0" x2="1" y2="1">
              <stop offset="0%" style={{ stopColor: 'var(--dp-chart-1)' }} />
              <stop offset="55%" style={{ stopColor: 'var(--dp-chart-2)' }} />
              <stop offset="100%" style={{ stopColor: 'var(--dp-chart-3)' }} />
            </linearGradient>
          </defs>
          <circle cx="50" cy="50" r={R} fill="none" className="dp-ring-track" strokeWidth="9" />
          <circle
            cx="50"
            cy="50"
            r={R}
            fill="none"
            stroke={`url(#r${uid})`}
            strokeWidth="9"
            strokeLinecap="round"
            strokeDasharray={`${(pct / 100) * C} ${C}`}
            transform="rotate(-90 50 50)"
            className="dp-ring-arc"
            style={{ ['--dp-c' as string]: C, ['--dp-arc' as string]: (pct / 100) * C }}
          />
        </svg>
        <div className="dp-ring-center">
          {hover ? (
            <>
              <span className="dp-ring-big dp-ring-big--sm">{fmtNum(readable)}</span>
              <span className="dp-ring-cap">of {fmtNum(total)} read</span>
            </>
          ) : (
            <>
              <span className="dp-ring-big">{pct}%</span>
              <span className="dp-ring-cap">read</span>
            </>
          )}
        </div>
      </div>
      <p className="dp-ring-note">{processing} processing · {failed} failed</p>
      <figcaption className="dp-sr">{`${readable} of ${total} items read successfully, ${processing} processing, ${failed} failed.`}</figcaption>
    </figure>
  );
}
