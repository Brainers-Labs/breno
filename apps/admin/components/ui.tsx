import Link from "next/link";
import clsx from "clsx";
import type { ReactNode } from "react";

export function PageHeader({ title, sub, actions }: { title: string; sub?: string; actions?: ReactNode }) {
  return (
    <header className="mb-6 flex flex-wrap items-end justify-between gap-3">
      <div>
        <h1 className="text-2xl font-semibold tracking-tight">{title}</h1>
        {sub && <p className="mt-1 max-w-2xl text-sm text-secondary">{sub}</p>}
      </div>
      {actions}
    </header>
  );
}

export function Card({ title, sub, children, className, right }: { title?: string; sub?: string; children: ReactNode; className?: string; right?: ReactNode }) {
  return (
    <section className={clsx("min-w-0 rounded-lg border border-hairline bg-surface shadow-card", className)}>
      {(title || right) && (
        <div className="flex items-start justify-between gap-3 border-b border-hairline px-4 py-3">
          <div>
            <h2 className="text-sm font-semibold">{title}</h2>
            {sub && <p className="mt-0.5 text-xs text-muted">{sub}</p>}
          </div>
          {right}
        </div>
      )}
      <div className="p-4">{children}</div>
    </section>
  );
}

export function Stat({ label, value, note, href, tone }: { label: string; value: ReactNode; note?: ReactNode; href?: string; tone?: "warn" | "bad" }) {
  const body = (
    <div className={clsx("rounded-lg border bg-surface p-4 shadow-card transition", tone === "bad" ? "border-danger/40" : tone === "warn" ? "border-warning/40" : "border-hairline", href && "hover:border-hairline-strong")}>
      <p className="text-xs font-medium text-secondary">{label}</p>
      <p className="mt-1 text-2xl font-semibold tracking-tight">{value}</p>
      {note && <p className="mt-1 text-xs text-muted">{note}</p>}
    </div>
  );
  return href ? <Link href={href}>{body}</Link> : body;
}

const BADGES = {
  ok: "bg-success-soft text-success",
  warn: "bg-warning-soft text-warning",
  bad: "bg-danger-soft text-danger",
  info: "bg-accent-soft text-accent",
  mute: "bg-surface-subtle text-secondary",
};

export function Badge({ tone = "mute", children }: { tone?: keyof typeof BADGES; children: ReactNode }) {
  return <span className={clsx("inline-flex items-center whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-medium", BADGES[tone])}>{children}</span>;
}

/** Status is always shown as a word in a badge; the tint only reinforces it. */
export function statusTone(s: unknown): keyof typeof BADGES {
  const v = String(s ?? "").toLowerCase();
  if (v.startsWith("up")) return "ok";
  if (["active", "completed", "up", "healthy", "success", "ok", "true"].includes(v)) return "ok";
  if (["suspended", "failed", "down", "degraded", "error", "locked"].includes(v)) return "bad";
  if (["deleting", "pending", "queued", "warning"].includes(v)) return "warn";
  return "mute";
}

export type Column<T> = { key: string; label: string; render?: (row: T) => ReactNode; align?: "right"; className?: string };

export function Table<T extends Record<string, unknown>>({ columns, rows, empty = "Nothing to show." }: { columns: Column<T>[]; rows: T[]; empty?: string }) {
  if (!rows?.length) return <p className="py-6 text-center text-sm text-muted">{empty}</p>;
  return (
    <div className="-mx-4 overflow-x-auto">
      <table className="w-full min-w-[640px] text-left text-sm">
        <thead>
          <tr className="border-b border-hairline text-xs text-muted">
            {columns.map((c) => (
              <th key={c.key} className={clsx("px-4 py-2 font-medium", c.align === "right" && "text-right")}>{c.label}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((r, i) => (
            <tr key={String(r.id ?? i)} className="border-b border-hairline last:border-0 hover:bg-surface-subtle">
              {columns.map((c) => (
                <td key={c.key} className={clsx("px-4 py-2 align-top", c.align === "right" && "text-right tabular-nums", c.className)}>
                  {c.render ? c.render(r) : ((r[c.key] as ReactNode) ?? "—")}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function Notice({ kind = "info", children }: { kind?: "info" | "warn" | "bad"; children: ReactNode }) {
  const t = { info: "bg-accent-soft text-primary", warn: "bg-warning-soft text-primary", bad: "bg-danger-soft text-primary" }[kind];
  return <div role={kind === "bad" ? "alert" : "status"} className={clsx("rounded-lg px-4 py-3 text-sm", t)}>{children}</div>;
}

export function Unavailable({ message }: { message: string }) {
  return <Notice kind="bad">{message}</Notice>;
}
