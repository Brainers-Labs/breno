// eslint-disable-next-line @typescript-eslint/no-explicit-any
type Row = Record<string, any>;

/** Pivot long rows ({day, metric, quantity}) into one row per day with a column per metric. */
export function pivot(rows: Row[], dayKey: string, seriesKey: string, valueKey: string): { data: Row[]; keys: { key: string; name: string }[] } {
  const days = new Map<string, Row>();
  const names = new Set<string>();
  for (const r of rows ?? []) {
    const day = String(r[dayKey]).slice(0, 10);
    const s = String(r[seriesKey]);
    names.add(s);
    const row = days.get(day) ?? { day: day.slice(5) };
    row[s] = (Number(row[s] ?? 0) as number) + Number(r[valueKey] ?? 0);
    days.set(day, row);
  }
  return { data: [...days.entries()].sort(([a], [b]) => a.localeCompare(b)).map(([, v]) => v), keys: [...names].map((k) => ({ key: k, name: k })) };
}
