'use client';

import React from 'react';
import { PieChart, Pie, Cell, ResponsiveContainer, Tooltip } from 'recharts';
import { DistributionSlice } from '@/hooks/use-graph-analytics';
import { useChartTheme } from '@/hooks/use-chart-theme';

// Categorical palette (fixed order, colourblind-considered), stable in light
// and dark. Colour encodes the entity type, never its rank.
// Categorical series. Theme-aware tokens, each >= 3:1 on its surface (tokens.css).
const COLORS = ['var(--cat-1)', 'var(--cat-2)', 'var(--cat-3)', 'var(--cat-4)', 'var(--cat-5)', 'var(--cat-6)', 'var(--cat-7)', 'var(--cat-8)'];

// Collapse to the top 7 types + an "Other" bucket so the donut never turns into
// an unreadable rainbow.
function normalize(data: DistributionSlice[]): DistributionSlice[] {
  if (data.length <= 8) return data;
  const top = data.slice(0, 7);
  const other = data.slice(7).reduce((sum, d) => sum + d.count, 0);
  return other > 0 ? [...top, { type: 'Other', count: other }] : top;
}

interface Props {
  data: DistributionSlice[];
  ariaLabel: string;
}

export const DistributionDonut: React.FC<Props> = ({ data, ariaLabel }) => {
  const ct = useChartTheme();
  const slices = normalize(data);
  const total = slices.reduce((sum, d) => sum + d.count, 0);
  const nf = new Intl.NumberFormat();

  return (
    <figure className="m-0 flex flex-col sm:flex-row items-center gap-5" role="group" aria-label={ariaLabel}>
      <div className="relative flex-shrink-0" style={{ width: 160, height: 160 }}>
        <ResponsiveContainer width="100%" height="100%">
          <PieChart>
            <Pie
              data={slices}
              dataKey="count"
              nameKey="type"
              innerRadius={54}
              outerRadius={76}
              paddingAngle={2}
              stroke="none"
              isAnimationActive={false}
            >
              {slices.map((s, i) => (
                <Cell key={s.type} fill={COLORS[i % COLORS.length]} />
              ))}
            </Pie>
            <Tooltip
              formatter={(value, name) => [nf.format(Math.round(Number(value))), String(name)]}
              contentStyle={{
                borderRadius: 12,
                border: `1px solid ${ct.tooltipBorder}`,
                background: ct.tooltipBg,
                color: ct.tooltipText,
                fontSize: 12,
              }}
            />
          </PieChart>
        </ResponsiveContainer>
        <div className="absolute inset-0 flex flex-col items-center justify-center pointer-events-none">
          <span className="text-2xl font-extrabold text-primary tabular-nums leading-none">
            {nf.format(total)}
          </span>
          <span className="text-[10px] text-secondary font-medium mt-0.5">entities</span>
        </div>
      </div>

      <ul className="flex-1 w-full space-y-2">
        {slices.map((s, i) => {
          const pct = total > 0 ? Math.round((s.count / total) * 100) : 0;
          return (
            <li key={s.type} className="flex items-center gap-2 text-xs">
              <span className="h-2.5 w-2.5 rounded-sm flex-shrink-0" style={{ background: COLORS[i % COLORS.length] }} />
              <span className="text-secondary capitalize truncate flex-1">{s.type}</span>
              <span className="text-secondary font-medium tabular-nums">{nf.format(s.count)}</span>
              <span className="text-secondary tabular-nums w-9 text-right">{pct}%</span>
            </li>
          );
        })}
      </ul>
    </figure>
  );
};
