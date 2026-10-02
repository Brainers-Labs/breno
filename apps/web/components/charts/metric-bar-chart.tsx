'use client';

import React from 'react';
import {
  Bar,
  BarChart,
  Cell,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { useChartTheme } from '@/hooks/use-chart-theme';

export interface MetricDatum {
  name: string;
  // value is a 0..100 percentage.
  value: number;
}

// Status thresholds shared with the meter colouring: >=75 healthy, >=50
// watch, below that at-risk. Bar length + the tooltip/sr-only numeric value
// already carry the status — every tier renders the same brand fill so
// meaning never rests on colour alone.
function statusColor(value: number): string {
  if (value >= 75) return 'var(--intelligence-accent)';
  if (value >= 50) return 'var(--intelligence-accent)';
  return 'var(--intelligence-accent)';
}

interface Props {
  data: MetricDatum[];
  ariaLabel: string;
}

// MetricBarChart renders a compact horizontal bar chart for a small set of
// 0..100 metrics (e.g. graph health sub-metrics). Themed to the app's slate
// palette; each bar is coloured by health status.
export const MetricBarChart: React.FC<Props> = ({ data, ariaLabel }) => {
  const ct = useChartTheme();
  return (
    <figure className="m-0" role="group" aria-label={ariaLabel}>
      <div style={{ width: '100%', height: Math.max(data.length * 44, 120) }}>
        <ResponsiveContainer width="100%" height="100%">
          <BarChart
            layout="vertical"
            data={data}
            margin={{ top: 4, right: 40, bottom: 4, left: 8 }}
            barCategoryGap={10}
          >
            <XAxis type="number" domain={[0, 100]} hide />
            <YAxis
              type="category"
              dataKey="name"
              width={140}
              tickLine={false}
              axisLine={false}
              tick={{ fontSize: 12, fill: ct.axis }}
            />
            <Tooltip
              cursor={{ fill: 'rgba(113,113,122,0.12)' }}
              formatter={(value) => [`${Math.round(Number(value))}%`, 'Score']}
              contentStyle={{
                borderRadius: 12,
                border: `1px solid ${ct.tooltipBorder}`,
                background: ct.tooltipBg,
                color: ct.tooltipText,
                fontSize: 12,
                boxShadow: '0 4px 12px rgba(9,9,11,0.08)',
              }}
            />
            <Bar dataKey="value" radius={[4, 4, 4, 4]} barSize={14} isAnimationActive={false}>
              {data.map((d) => (
                <Cell key={d.name} fill={statusColor(d.value)} />
              ))}
            </Bar>
          </BarChart>
        </ResponsiveContainer>
      </div>
      {/* Screen-reader fallback: charts alone are not accessible. */}
      <ul className="sr-only">
        {data.map((d) => (
          <li key={d.name}>{`${d.name}: ${Math.round(d.value)} percent`}</li>
        ))}
      </ul>
    </figure>
  );
};
