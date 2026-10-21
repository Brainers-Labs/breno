import Link from "next/link";
import clsx from "clsx";
import { AlertTriangle, CheckCircle2, Info, OctagonAlert, XCircle } from "lucide-react";
import type { ReactNode } from "react";
import { DownloadCsv } from "@/components/download-csv";

export function PageHeader({ title, sub, actions }: { title: string; sub?: string; actions?: ReactNode }) {
  return (
    <header className="mb-7 flex flex-wrap items-end justify-between gap-3">
      <div>
        <h1 className="font-display text-[1.65rem] font-bold leading-tight tracking-[-0.03em]">{title}</h1>
        {sub && <p className="mt-1.5 max-w-2xl text-sm text-secondary">{sub}</p>}
      </div>
      {actions}
    </header>
  );
}

export function Card({ title, sub, children, className, right }: { title?: string; sub?: string; children: ReactNode; className?: string; right?: ReactNode }) {
  return (
    <section className={clsx("min-w-0 rounded-2xl border border-hairline bg-surface shadow-card", className)}>
      {(title || right) && (
        <div className="flex items-start justify-between gap-3 border-b border-hairline px-5 py-3.5">
          <div>
            <h2 className="font-display text-[0.95rem] font-semibold tracking-[-0.01em]">{title}</h2>
            {sub && <p className="mt-0.5 text-xs text-muted">{sub}</p>}
          </div>
          {right}
        </div>
      )}
      <div className="p-5">{children}</div>
    </section>
  );
}

// A tone is shown as an icon and a word as well as a tint, never by colour alone.
const STAT_TONE = {
  warn: { icon: AlertTriangle, word: "Needs a look", box: "border-warning/40", chip: "text-warning" },
  bad: { icon: XCircle, word: "Action needed", box: "border-danger/40", chip: "text-danger" },
};

export function Stat({ label, value, note, href, tone }: { label: string; value: ReactNode; note?: ReactNode; href?: string; tone?: "warn" | "bad" }) {
  const t = tone ? STAT_TONE[tone] : null;
  const body = (
    <div className={clsx("h-full rounded-2xl border bg-surface p-5 shadow-card transition-colors", t ? t.box : "border-hairline", href && "hover:border-hairline-strong")}>
      <div className="flex items-start justify-between gap-2">
        <p className="text-xs font-medium text-secondary">{label}</p>
        {t && <span className={clsx("inline-flex shrink-0 items-center gap-1 text-[0.6875rem] font-semibold", t.chip)}><t.icon size={12} aria-hidden />{t.word}</span>}
      </div>
      <p className="mt-2 font-display text-[1.75rem] font-bold leading-none tracking-[-0.03em] tabular-nums">{value}</p>
      {note && <p className="mt-2 text-xs text-muted">{note}</p>}
    </div>
  );
  return href ? <Link href={href} className="block h-full rounded-2xl">{body}</Link> : body;
}

const BADGES = {
  ok: { cls: "bg-success-soft text-success", icon: CheckCircle2 },
  warn: { cls: "bg-warning-soft text-warning", icon: AlertTriangle },
  bad: { cls: "bg-danger-soft text-danger", icon: XCircle },
  info: { cls: "bg-accent-soft text-accent", icon: Info },
  mute: { cls: "bg-surface-subtle text-secondary", icon: null },
};

export function Badge({ tone = "mute", children }: { tone?: keyof typeof BADGES; children: ReactNode }) {
  const b = BADGES[tone];
  return (
    <span className={clsx("inline-flex items-center gap-1 whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-medium", b.cls)}>
      {b.icon && <b.icon size={12} aria-hidden />}{children}
    </span>
  );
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

// CSV cells that a spreadsheet would run as a formula get a leading quote; plain negative numbers do not.
function csvCell(v: unknown): string {
  let s = v == null ? "" : typeof v === "object" ? JSON.stringify(v) : String(v);
  if (/^[=+\-@\t\r]/.test(s) && !/^-?\d+(\.\d+)?$/.test(s)) s = `'${s}`;
  return /[",\n\r]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
}

/**
 * `exportName` adds an "Export CSV" button with the table's raw values. Leave it off for tables with
 * personal data (users, security, inbox): those pages are audited when opened, and an export is not.
 */
export function Table<T extends Record<string, unknown>>({ columns, rows, empty = "Nothing to show.", exportName }: { columns: Column<T>[]; rows: T[]; empty?: string; exportName?: string }) {
  if (!rows?.length) return <p className="py-8 text-center text-sm text-muted">{empty}</p>;
  const csv = exportName ? [columns.map((c) => csvCell(c.label)).join(","), ...rows.map((r) => columns.map((c) => csvCell(r[c.key])).join(","))].join("\r\n") : null;
  return (
    <div>
      {csv && <div className="-mt-1 mb-3 flex justify-end"><DownloadCsv filename={`${exportName}.csv`} csv={csv} count={rows.length} /></div>}
      <div className="-mx-5 overflow-x-auto">
        <table className="data-table w-full min-w-[640px] text-left text-sm">
          <thead>
            <tr className="border-b border-hairline">
              {columns.map((c) => (
                <th key={c.key} className={clsx(c.align === "right" && "text-right")}>{c.label}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((r, i) => (
              <tr key={String(r.id ?? i)} className="border-b border-hairline last:border-0 hover:bg-surface-subtle">
                {columns.map((c) => (
                  <td key={c.key} className={clsx("align-top", c.align === "right" && "text-right tabular-nums", c.className)}>
                    {c.render ? c.render(r) : ((r[c.key] as ReactNode) ?? "—")}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}

const NOTICE = {
  info: { cls: "bg-accent-soft", icon: Info },
  warn: { cls: "bg-warning-soft", icon: AlertTriangle },
  bad: { cls: "bg-danger-soft", icon: OctagonAlert },
};

export function Notice({ kind = "info", children }: { kind?: "info" | "warn" | "bad"; children: ReactNode }) {
  const n = NOTICE[kind];
  return (
    <div role={kind === "bad" ? "alert" : "status"} className={clsx("flex items-start gap-2.5 rounded-xl px-4 py-3 text-sm text-primary", n.cls)}>
      <n.icon size={16} className="mt-0.5 shrink-0" aria-hidden />
      <div className="min-w-0">{children}</div>
    </div>
  );
}

export function Unavailable({ message }: { message: string }) {
  return <Notice kind="bad">{message}</Notice>;
}
