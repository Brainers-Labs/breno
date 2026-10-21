"use client";

import { Area, AreaChart, Bar, BarChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";

// Chart colours are the categorical tokens (theme-aware), never literals.
const SERIES = ["var(--cat-1)", "var(--cat-2)", "var(--cat-3)", "var(--cat-4)", "var(--cat-5)"];
const axis = { fontSize: 11, fill: "var(--text-muted)" };
const tip = {
  contentStyle: { background: "var(--bg-surface)", border: "1px solid var(--border-default)", borderRadius: 12, fontSize: 12, boxShadow: "0 10px 30px -8px rgba(24,24,27,0.15)" },
  labelStyle: { color: "var(--text-secondary)", fontWeight: 600 },
  itemStyle: { color: "var(--text-primary)" },
};

// eslint-disable-next-line @typescript-eslint/no-explicit-any
type Row = Record<string, any>;

export function TimeArea({ data, keys, height = 180, xKey = "label" }: { data: Row[]; keys: { key: string; name: string }[]; height?: number; xKey?: string }) {
  if (!data.length) return <Empty height={height} text="No samples yet. The API records one a minute." />;
  return (
    <ResponsiveContainer width="100%" height={height}>
      <AreaChart data={data} margin={{ left: -16, right: 4, top: 4 }}>
        <CartesianGrid stroke="var(--border-default)" vertical={false} />
        <XAxis dataKey={xKey} tick={axis} tickLine={false} axisLine={false} minTickGap={32} />
        <YAxis tick={axis} tickLine={false} axisLine={false} allowDecimals={false} />
        <Tooltip {...tip} />
        {keys.map((k, i) => (
          <Area key={k.key} type="monotone" dataKey={k.key} name={k.name} stroke={SERIES[i]} fill={SERIES[i]} fillOpacity={0.1} strokeWidth={2} />
        ))}
      </AreaChart>
    </ResponsiveContainer>
  );
}

export function TimeBars({ data, keys, height = 180, xKey = "day", stacked = false }: { data: Row[]; keys: { key: string; name: string }[]; height?: number; xKey?: string; stacked?: boolean }) {
  if (!data.length) return <Empty height={height} text="No data in this period." />;
  return (
    <ResponsiveContainer width="100%" height={height}>
      <BarChart data={data} margin={{ left: -16, right: 4, top: 4 }}>
        <CartesianGrid stroke="var(--border-default)" vertical={false} />
        <XAxis dataKey={xKey} tick={axis} tickLine={false} axisLine={false} minTickGap={24} />
        <YAxis tick={axis} tickLine={false} axisLine={false} allowDecimals={false} />
        <Tooltip {...tip} cursor={{ fill: "var(--bg-surface-subtle)" }} />
        {keys.length > 1 && <Legend wrapperStyle={{ fontSize: 11 }} />}
        {keys.map((k, i) => (
          <Bar key={k.key} dataKey={k.key} name={k.name} fill={SERIES[i]} radius={[4, 4, 0, 0]} stackId={stacked ? "a" : undefined} />
        ))}
      </BarChart>
    </ResponsiveContainer>
  );
}

function Empty({ height, text }: { height: number; text: string }) {
  return (
    <div style={{ height }} className="grid place-items-center text-sm text-muted">
      {text}
    </div>
  );
}
