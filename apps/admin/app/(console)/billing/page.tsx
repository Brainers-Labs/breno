import { Badge, Card, PageHeader, Stat, Table, Unavailable } from "@/components/ui";
import { TimeBars } from "@/components/charts";
import { page } from "@/lib/server/api";
import { ago, money, n, when } from "@/lib/format";

export const dynamic = "force-dynamic";
type Row = Record<string, unknown>;

export default async function Billing({ searchParams }: { searchParams: Promise<{ kind?: string }> }) {
  const sp = await searchParams;
  const [s, l] = await Promise.all([page<Row>("/billing"), page<Row[]>(`/billing/ledger?limit=100&kind=${sp.kind ?? ""}`)]);
  if (!s.ok) return <><PageHeader title="Billing" /><Unavailable message={s.message} /></>;
  const d = s.data;
  const byDay = new Map<string, Row>();
  for (const r of (d.revenue_by_day as Row[]) ?? []) {
    const day = String(r.day).slice(5, 10);
    const row = byDay.get(day) ?? { day };
    row[String(r.currency)] = Number(r.minor) / 100;
    byDay.set(day, row);
  }
  const currencies = [...new Set(((d.revenue_by_day as Row[]) ?? []).map((r) => String(r.currency)))];
  const coins = (d.coins_30d as Row) ?? {};
  const wallets = (d.wallets as Row) ?? {};
  return (
    <>
      <PageHeader title="Billing" sub="Coin purchases and spending over the last 30 days. Payments are recorded when Paystack confirms them; a payment that never reached us shows here only once it does." />
      <div className="mb-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {((d.revenue_30d as Row[]) ?? []).map((r) => <Stat key={String(r.currency)} label={`Revenue, ${String(r.currency).toUpperCase()}`} value={money(r.minor, r.currency)} note={`${n(r.payments)} payments · ${n(r.coins)} coins`} />)}
        {!((d.revenue_30d as Row[]) ?? []).length && <Stat label="Revenue, 30 days" value="None yet" note="No payment has been confirmed." />}
        <Stat label="Coins spent" value={n(coins.spent)} note={`${n(coins.purchased)} purchased · ${n(coins.granted)} granted`} />
        <Stat label="Wallets that have paid" value={n(wallets.paying_workspaces)} note={`${n(wallets.empty)} empty · ${n(wallets.low)} low`} tone={Number(wallets.empty) > 0 ? "warn" : undefined} />
      </div>
      <Card title="Revenue by day" sub="Major units of each currency" className="mb-6">
        <TimeBars data={[...byDay.values()].sort((a, b) => String(a.day).localeCompare(String(b.day)))} keys={currencies.map((c) => ({ key: c, name: c.toUpperCase() }))} />
      </Card>
      <Card title="Ledger" sub="Newest first" right={
        <form className="flex gap-2 text-sm"><select name="kind" defaultValue={sp.kind ?? ""} className="rounded-md border border-hairline-strong bg-surface px-2 py-1">
          <option value="">All</option>{["purchase", "usage", "grant", "refund", "reversal"].map((k) => <option key={k} value={k}>{k}</option>)}
        </select><button className="rounded-md border border-hairline-strong px-3 py-1 hover:bg-surface-subtle">Filter</button></form>}>
        {l.ok ? <Table<Row> rows={l.data} columns={[
          { key: "created_at", label: "When", render: (r) => when(r.created_at) },
          { key: "org_name", label: "Workspace" },
          { key: "kind", label: "Kind", render: (r) => <Badge tone={r.kind === "purchase" ? "ok" : r.kind === "grant" ? "info" : "mute"}>{String(r.kind)}</Badge> },
          { key: "amount", label: "Coins", align: "right", render: (r) => n(r.amount) },
          { key: "charged_minor", label: "Charged", align: "right", render: (r) => (r.charged_minor ? money(r.charged_minor, r.currency) : "—") },
          { key: "provider", label: "Provider" },
          { key: "reason", label: "Reason", render: (r) => <span className="text-xs text-secondary">{String(r.reason ?? "")}</span> },
        ]} /> : <Unavailable message={l.message} />}
      </Card>
    </>
  );
}
