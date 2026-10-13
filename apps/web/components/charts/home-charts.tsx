'use client';

import React, { useId } from 'react';
import {
  Area,
  AreaChart,
  Bar,
  BarChart,
  LabelList,
  PolarAngleAxis,
  RadialBar,
  RadialBarChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from 'recharts';
import { useTheme } from '@/components/providers/theme-provider';

// The Home charts. Every mark is filled with the brand gradient (the aurora:
// flame → amber → violet, --chart-1..3), so the gradient is the indicator.
// Meaning never rests on it: each chart states its numbers in a tooltip or a
// label and again in a screen-reader list. All of them draw what the API
// computed; none of them calculate anything.

export interface DayPoint {
  date: string;
  added: number;
  total: number;
}
export interface OriginPoint {
  label: string;
  count: number;
}

function useTheme2() {
  const { theme } = useTheme();
  const dark = theme === 'dark';
  return {
    axis: dark ? '#8E8E98' : '#71717A',
    track: dark ? 'rgba(255,255,255,0.08)' : 'rgba(9,9,11,0.06)',
    tipBg: dark ? '#26262C' : '#FFFFFF',
    tipBorder: dark ? 'rgba(255,255,255,0.14)' : 'rgba(9,9,11,0.12)',
    tipText: dark ? '#ECECEF' : '#09090B',
  };
}

type Theme = ReturnType<typeof useTheme2>;

const tooltipStyle = (t: Theme): React.CSSProperties => ({
  borderRadius: 12,
  border: `1px solid ${t.tipBorder}`,
  background: t.tipBg,
  color: t.tipText,
  fontSize: 12,
  boxShadow: '0 4px 12px rgba(9,9,11,0.10)',
});

// A linear gradient across the three brand stops. `to` is an SVG vector.
function Gradient({ id, x2 = 0, y2 = 1, reverse = false }: { id: string; x2?: number; y2?: number; reverse?: boolean }) {
  const stops = reverse ? ['--chart-3', '--chart-2', '--chart-1'] : ['--chart-1', '--chart-2', '--chart-3'];
  return (
    <linearGradient id={id} x1="0" y1="0" x2={x2} y2={y2}>
      <stop offset="0%" style={{ stopColor: `var(${stops[0]})` }} />
      <stop offset="55%" style={{ stopColor: `var(${stops[1]})` }} />
      <stop offset="100%" style={{ stopColor: `var(${stops[2]})` }} />
    </linearGradient>
  );
}

const shortDate = (iso: string) =>
  new Date(`${iso}T00:00:00Z`).toLocaleDateString(undefined, { month: 'short', day: 'numeric', timeZone: 'UTC' });

function Figure({ label, children, summary }: { label: string; children: React.ReactNode; summary: string }) {
  return (
    <figure className="m-0" role="group" aria-label={label}>
      {children}
      <figcaption className="sr-only">{summary}</figcaption>
    </figure>
  );
}

/** Items kept over the last 30 days: the running total as a gradient line over a fading gradient fill. */
export function GrowthChart({ data }: { data: DayPoint[] }) {
  const t = useTheme2();
  const uid = useId().replace(/:/g, '');
  const line = `g-line-${uid}`;
  const fill = `g-fill-${uid}`;
  const first = data[0]?.total ?? 0;
  const last = data[data.length - 1]?.total ?? 0;
  return (
    <Figure label="Items kept over the last 30 days" summary={`${first} items 30 days ago, ${last} items now.`}>
      <div style={{ width: '100%', height: 200 }}>
        <ResponsiveContainer width="100%" height="100%">
          <AreaChart data={data} margin={{ top: 8, right: 8, bottom: 0, left: 8 }}>
            <defs>
              <Gradient id={line} x2={1} y2={0} />
              <linearGradient id={fill} x1="0" y1="0" x2="0" y2="1">
                <stop offset="0%" style={{ stopColor: 'var(--chart-3)', stopOpacity: 0.32 }} />
                <stop offset="100%" style={{ stopColor: 'var(--chart-1)', stopOpacity: 0 }} />
              </linearGradient>
            </defs>
            <XAxis
              dataKey="date"
              tickFormatter={shortDate}
              interval={6}
              tickLine={false}
              axisLine={false}
              tick={{ fontSize: 11, fill: t.axis }}
            />
            <YAxis hide domain={[(min: number) => Math.max(0, min - 1), (max: number) => max + 1]} />
            <Tooltip
              cursor={{ stroke: t.axis, strokeDasharray: '3 3' }}
              contentStyle={tooltipStyle(t)}
              labelFormatter={(d) => shortDate(String(d))}
              formatter={(v) => [Number(v).toLocaleString(), 'Items kept']}
            />
            <Area
              type="monotone"
              dataKey="total"
              stroke={`url(#${line})`}
              strokeWidth={2.5}
              fill={`url(#${fill})`}
              isAnimationActive={false}
              activeDot={{ r: 4, strokeWidth: 0, fill: 'var(--chart-2)' }}
            />
          </AreaChart>
        </ResponsiveContainer>
      </div>
    </Figure>
  );
}

/** Items added each day over the last 30 days, as gradient bars. */
export function DailyBars({ data }: { data: DayPoint[] }) {
  const t = useTheme2();
  const uid = useId().replace(/:/g, '');
  const grad = `g-bar-${uid}`;
  const sum = data.reduce((n, d) => n + d.added, 0);
  return (
    <Figure label="Items added per day" summary={`${sum} items added in the last 30 days.`}>
      <div style={{ width: '100%', height: 200 }}>
        <ResponsiveContainer width="100%" height="100%">
          <BarChart data={data} margin={{ top: 8, right: 8, bottom: 0, left: 8 }} barCategoryGap="22%">
            <defs>
              <Gradient id={grad} reverse />
            </defs>
            <XAxis
              dataKey="date"
              tickFormatter={shortDate}
              interval={6}
              tickLine={false}
              axisLine={false}
              tick={{ fontSize: 11, fill: t.axis }}
            />
            <YAxis hide allowDecimals={false} domain={[0, (max: number) => Math.max(3, max)]} />
            <Tooltip
              cursor={{ fill: t.track }}
              contentStyle={tooltipStyle(t)}
              labelFormatter={(d) => shortDate(String(d))}
              formatter={(v) => [Number(v).toLocaleString(), 'Added']}
            />
            <Bar dataKey="added" fill={`url(#${grad})`} radius={[4, 4, 0, 0]} isAnimationActive={false} />
          </BarChart>
        </ResponsiveContainer>
      </div>
    </Figure>
  );
}

/** Where the items came from: horizontal gradient bars, largest first, each labelled with its count. */
export function OriginBars({ data }: { data: OriginPoint[] }) {
  const t = useTheme2();
  const uid = useId().replace(/:/g, '');
  const grad = `g-origin-${uid}`;
  return (
    <Figure
      label="Items by origin"
      summary={data.map((d) => `${d.label}: ${d.count}`).join('. ')}
    >
      <div style={{ width: '100%', height: Math.max(data.length * 40, 120) }}>
        <ResponsiveContainer width="100%" height="100%">
          <BarChart layout="vertical" data={data} margin={{ top: 4, right: 36, bottom: 4, left: 0 }} barCategoryGap={10}>
            <defs>
              <Gradient id={grad} x2={1} y2={0} />
            </defs>
            <XAxis type="number" hide domain={[0, (max: number) => Math.max(1, max)]} />
            <YAxis
              type="category"
              dataKey="label"
              width={96}
              tickLine={false}
              axisLine={false}
              tick={{ fontSize: 12, fill: t.axis }}
            />
            <Tooltip
              cursor={{ fill: t.track }}
              contentStyle={tooltipStyle(t)}
              formatter={(v) => [Number(v).toLocaleString(), 'Items']}
            />
            <Bar dataKey="count" fill={`url(#${grad})`} radius={[4, 4, 4, 4]} barSize={14} isAnimationActive={false}>
              <LabelList dataKey="count" position="right" style={{ fontSize: 12, fill: t.axis }} />
            </Bar>
          </BarChart>
        </ResponsiveContainer>
      </div>
    </Figure>
  );
}

/** The share of items that were read successfully, as a gradient ring with the percentage at its centre. */
export function ReadableRing({ readable, total, processing, failed }: { readable: number; total: number; processing: number; failed: number }) {
  const t = useTheme2();
  const uid = useId().replace(/:/g, '');
  const grad = `g-ring-${uid}`;
  const pct = total > 0 ? Math.round((readable / total) * 100) : 0;
  return (
    <Figure
      label="Items read successfully"
      summary={`${readable} of ${total} items read successfully, ${processing} processing, ${failed} failed.`}
    >
      <div className="relative mx-auto" style={{ width: 168, height: 168 }}>
        <ResponsiveContainer width="100%" height="100%">
          <RadialBarChart
            data={[{ name: 'Read', value: pct }]}
            innerRadius="78%"
            outerRadius="100%"
            startAngle={90}
            endAngle={-270}
            barSize={14}
          >
            <defs>
              <Gradient id={grad} x2={1} y2={1} />
            </defs>
            <PolarAngleAxis type="number" domain={[0, 100]} tick={false} />
            <RadialBar
              dataKey="value"
              cornerRadius={8}
              fill={`url(#${grad})`}
              background={{ fill: t.track }}
              isAnimationActive={false}
            />
          </RadialBarChart>
        </ResponsiveContainer>
        <div className="pointer-events-none absolute inset-0 flex flex-col items-center justify-center">
          <span className="text-[26px] font-semibold tracking-tight text-primary">{pct}%</span>
          <span className="text-xs text-secondary">read</span>
        </div>
      </div>
    </Figure>
  );
}
