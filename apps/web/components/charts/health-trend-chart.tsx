'use client';

import React from 'react';
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts';
import { HealthPoint } from '@/hooks/use-graph-analytics';
import { useChartTheme } from '@/hooks/use-chart-theme';

interface Props {
  data: HealthPoint[];
  ariaLabel: string;
}

// HealthTrendChart plots the org's overall health score (0..100) over its
// recent calculations. Single series, so no legend — the title names it.
export const HealthTrendChart: React.FC<Props> = ({ data, ariaLabel }) => {
  const ct = useChartTheme();
  const points = data.map((p) => ({
    label: new Date(p.at).toLocaleDateString(undefined, { month: 'short', day: 'numeric' }),
    score: Math.round(p.overallScore),
  }));

  const first = points[0]?.score ?? 0;
  const last = points[points.length - 1]?.score ?? 0;

  return (
    <figure className="m-0" role="group" aria-label={ariaLabel}>
      <div style={{ width: '100%', height: 200 }}>
        <ResponsiveContainer width="100%" height="100%">
          <AreaChart data={points} margin={{ top: 8, right: 12, bottom: 4, left: -16 }}>
            <CartesianGrid vertical={false} stroke={ct.grid} strokeDasharray="3 3" />
            <XAxis
              dataKey="label"
              tickLine={false}
              axisLine={false}
              tick={{ fontSize: 11, fill: ct.axis }}
              minTickGap={24}
            />
            <YAxis
              domain={[0, 100]}
              tickLine={false}
              axisLine={false}
              tick={{ fontSize: 11, fill: ct.axis }}
              width={40}
            />
            <Tooltip
              formatter={(value) => [`${Math.round(Number(value))} / 100`, 'Score']}
              contentStyle={{
                borderRadius: 12,
                border: `1px solid ${ct.tooltipBorder}`,
                background: ct.tooltipBg,
                color: ct.tooltipText,
                fontSize: 12,
              }}
            />
            <Area
              type="monotone"
              dataKey="score"
              stroke="var(--intelligence-accent)"
              strokeWidth={2}
              fill="var(--intelligence-accent)"
              fillOpacity={0.1}
              isAnimationActive={false}
              dot={{ r: 2, fill: 'var(--intelligence-accent)', strokeWidth: 0 }}
              activeDot={{ r: 4 }}
            />
          </AreaChart>
        </ResponsiveContainer>
      </div>
      <p className="sr-only">{`Health score over ${points.length} points, from ${first} to ${last} out of 100.`}</p>
    </figure>
  );
};
