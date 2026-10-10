'use client';

import React from 'react';

interface Props {
  data: number[];
  color?: string;
  width?: number;
  height?: number;
  className?: string;
}

// Sparkline draws a tiny trend line as inline SVG — no layout measurement, so
// it renders reliably at any size. Returns null for fewer than 2 points so it
// never implies a trend that isn't there.
export const Sparkline: React.FC<Props> = ({ data, color = 'var(--action-primary)', width = 72, height = 24, className }) => {
  if (!data || data.length < 2) return null;

  const min = Math.min(...data);
  const max = Math.max(...data);
  const range = max - min || 1;
  const stepX = width / (data.length - 1);

  const points = data.map((v, i) => {
    const x = i * stepX;
    const y = height - ((v - min) / range) * (height - 4) - 2;
    return `${x.toFixed(1)},${y.toFixed(1)}`;
  });

  const last = points[points.length - 1].split(',');

  return (
    <svg width={width} height={height} viewBox={`0 0 ${width} ${height}`} className={className} aria-hidden="true">
      <polyline
        points={points.join(' ')}
        fill="none"
        stroke={color}
        strokeWidth={2}
        strokeLinecap="round"
        strokeLinejoin="round"
      />
      <circle cx={last[0]} cy={last[1]} r={2.5} fill={color} />
    </svg>
  );
};
