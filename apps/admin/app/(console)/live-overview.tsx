"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { AlertTriangle, CheckCircle2 } from "lucide-react";
import { Badge, Card, Notice, Stat, statusTone } from "@/components/ui";
import { TimeArea } from "@/components/charts";
import { ago, ms, n, pct } from "@/lib/format";

export type OverviewData = {
  health: { status?: string; version?: string; environment?: string; uptime?: string; git_commit?: string; dependencies?: Record<string, { status: string; latency?: string; version?: string }> };
  http: { since: string; requests: number; errors_5xx: number; error_rate: number; p50_ms: number; p95_ms: number };
  series: { t: string; requests: number; errors: number; p95_ms: number }[];
  rag: Record<string, number>;
  totals: Record<string, number>;
  queues: Record<string, number>;
  alerts: { severity: string; title: string; detail: string; where?: string }[];
  sampling: string;
};

export function LiveOverview({ initial }: { initial: OverviewData }) {
  const [d, setD] = useState(initial);
  // Set after mount: a time read during render differs between the server and the browser.
  const [stamp, setStamp] = useState<Date | null>(null);
  useEffect(() => setStamp(new Date()), []);
  const [stale, setStale] = useState(false);

  useEffect(() => {
    const id = setInterval(async () => {
      try {
        const res = await fetch("/api/admin/overview", { cache: "no-store" });
        if (!res.ok) throw new Error(String(res.status));
        const j = await res.json();
        setD(j.data ?? j); setStamp(new Date()); setStale(false);
      } catch { setStale(true); }
    }, 30_000);
    return () => clearInterval(id);
  }, []);

  const t = d.totals ?? {};
  const q = d.queues ?? {};
  const series = (d.series ?? []).map((p) => ({ label: new Date(p.t).toLocaleTimeString("en-GB", { hour: "2-digit", minute: "2-digit" }), requests: p.requests, errors: p.errors, p95: Math.round(p.p95_ms) }));
  const deps = Object.entries(d.health?.dependencies ?? {});
  const answered = d.rag?.answered ?? 0;
  const ragTotal = Object.values(d.rag ?? {}).reduce((a, b) => a + b, 0);

  return (
    <div className="space-y-6">
      {stale && <Notice kind="warn">Live refresh is failing; the numbers below may be out of date.</Notice>}

      {d.alerts?.length ? (
        <div className="space-y-2">
          {d.alerts.map((a, i) => (
            <Notice key={i} kind={a.severity === "critical" ? "bad" : "warn"}>
              <span className="flex items-start gap-2"><AlertTriangle size={16} className="mt-0.5 shrink-0" aria-hidden />
                <span><b>{a.title}.</b> {a.detail} {a.where && <Link className="underline" href={a.where === "overview" ? "/" : `/${a.where}`}>Look</Link>}</span></span>
            </Notice>
          ))}
        </div>
      ) : (
        <p className="flex items-center gap-2 text-sm text-secondary"><CheckCircle2 size={16} aria-hidden /> Nothing needs attention right now.</p>
      )}

      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Workspaces" value={n(t.workspaces)} note={`${n(t.workspaces_new_7d)} new this week · ${n(t.workspaces_active_7d)} active`} href="/workspaces" />
        <Stat label="Users" value={n(t.users)} note={`${n(t.users_new_7d)} new this week · ${n(t.users_active_7d)} signed in`} href="/users" />
        <Stat label="Questions, last 24h" value={n(t.questions_24h)} note={ragTotal ? `${pct(answered / ragTotal)} answered since start` : undefined} href="/usage" />
        <Stat label="Suspended" value={n(t.suspended)} tone={t.suspended ? "warn" : undefined} href="/workspaces?status=suspended" />
      </div>

      <div className="grid gap-4 lg:grid-cols-3">
        <Card title="Dependencies" sub={[d.health?.environment, d.health?.version, d.health?.uptime && `up ${d.health.uptime}`].filter(Boolean).join(" · ")} className="lg:col-span-1">
          <ul className="space-y-2 text-sm">
            <li className="flex items-center justify-between"><span>API</span><Badge tone={statusTone(d.health?.status)}>{d.health?.status ?? "unknown"}</Badge></li>
            {deps.map(([name, s]) => (
              <li key={name} className="flex items-center justify-between"><span className="capitalize">{name}</span>
                <span className="flex items-center gap-2 text-xs text-muted">{s.latency}<Badge tone={statusTone(s.status)}>{s.status}</Badge></span></li>
            ))}
          </ul>
        </Card>
        <Card title="Traffic" sub="Requests and server errors per minute" className="lg:col-span-2">
          <TimeArea data={series} keys={[{ key: "requests", name: "Requests" }, { key: "errors", name: "5xx errors" }]} />
        </Card>
      </div>

      <div className="grid gap-4 lg:grid-cols-3">
        <Card title="Latency, p95" sub="Per minute, milliseconds" className="lg:col-span-2">
          <TimeArea data={series} keys={[{ key: "p95", name: "p95 ms" }]} />
        </Card>
        <Card title="Since this process started" sub={`from ${ago(d.http?.since)}`}>
          <dl className="space-y-2 text-sm">
            <Row k="Requests" v={n(d.http?.requests)} />
            <Row k="Server errors" v={`${n(d.http?.errors_5xx)} (${pct(d.http?.error_rate ?? 0)})`} />
            <Row k="Median latency" v={ms(d.http?.p50_ms ?? 0)} />
            <Row k="p95 latency" v={ms(d.http?.p95_ms ?? 0)} />
            {Object.entries(d.rag ?? {}).map(([k, v]) => <Row key={k} k={`Answers: ${k}`} v={n(v)} />)}
          </dl>
        </Card>
      </div>

      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Document jobs open" value={n(q.processing_open)} note={`${n(q.processing_stuck)} stuck over an hour`} tone={q.processing_stuck ? "warn" : undefined} href="/ingestion" />
        <Stat label="Failed documents, 24h" value={n(q.processing_failed_24h)} href="/ingestion" />
        <Stat label="Source syncs failed, 24h" value={n(q.sync_failed_24h)} note={`${n(q.sync_queued)} queued`} tone={q.sync_failed_24h >= 5 ? "warn" : undefined} href="/ingestion" />
        <Stat label="Dead letters, 24h" value={n(q.dlq_24h)} tone={q.dlq_24h ? "warn" : undefined} href="/ingestion" />
      </div>

      <p className="text-xs text-muted">{d.sampling} Last refreshed {stamp ? stamp.toLocaleTimeString("en-GB") : "just now"}.</p>
    </div>
  );
}

function Row({ k, v }: { k: string; v: string }) {
  return <div className="flex justify-between gap-3"><dt className="text-secondary">{k}</dt><dd className="tabular-nums">{v}</dd></div>;
}
