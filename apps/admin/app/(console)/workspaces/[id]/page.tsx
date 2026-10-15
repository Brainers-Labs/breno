import Link from "next/link";
import { Badge, Card, Notice, PageHeader, Stat, Table, Unavailable, statusTone } from "@/components/ui";
import { TimeBars } from "@/components/charts";
import { pivot } from "@/lib/pivot";
import { page } from "@/lib/server/api";
import { ago, n, when } from "@/lib/format";
import { WorkspaceActions } from "./actions";

export const dynamic = "force-dynamic";
type Row = Record<string, unknown>;

export default async function Workspace({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const r = await page<Row>(`/workspaces/${id}`);
  if (!r.ok) return <><PageHeader title="Workspace" /><Unavailable message={r.status === 404 ? "No such workspace." : r.message} /></>;
  const w = r.data;
  const usage = pivot((w.usage as Row[]) ?? [], "day", "metric", "quantity");
  const status = String(w.status);
  return (
    <>
      <p className="mb-2 text-sm"><Link href="/workspaces" className="text-secondary hover:underline">← Workspaces</Link></p>
      <PageHeader title={String(w.name)} sub={`${w.account_type} · ${w.plan ?? "no plan"} · created ${when(w.created_at)}`} actions={<WorkspaceActions id={id} status={status} />} />
      {status === "suspended" && <div className="mb-4"><Notice kind="warn">Suspended {ago(w.suspended_at)}: {String(w.suspended_reason ?? "no reason recorded")}</Notice></div>}
      <div className="mb-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
        <Stat label="Status" value={<Badge tone={statusTone(status)}>{status}</Badge>} />
        <Stat label="Members" value={n(w.members)} />
        <Stat label="Documents" value={n(w.documents)} />
        <Stat label="Sources" value={n(w.sources)} />
        <Stat label="Coins" value={n(w.coin_balance)} note={`${n(w.coins_purchased)} purchased`} />
      </div>
      <div className="grid gap-4 lg:grid-cols-2">
        <Card title="Usage, last 14 days"><TimeBars data={usage.data} keys={usage.keys} stacked /></Card>
        <Card title="Members" sub="Email addresses: reading this is audited"><Table<Row> rows={(w.member_list as Row[]) ?? []} columns={[{ key: "email", label: "Email" }, { key: "name", label: "Name" }, { key: "role", label: "Role" }, { key: "created_at", label: "Joined", render: (m) => ago(m.created_at) }]} /></Card>
        <Card title="Sources"><Table<Row> rows={(w.connectors as Row[]) ?? []} empty="No sources connected." columns={[{ key: "provider_name", label: "App" }, { key: "state", label: "State", render: (c) => <Badge tone={statusTone(c.state)}>{String(c.state)}</Badge> }, { key: "last_sync_at", label: "Last sync", render: (c) => ago(c.last_sync_at) }, { key: "sync_failures", label: "Failures", align: "right", render: (c) => n(c.sync_failures) }]} /></Card>
        <Card title="Recent syncs"><Table<Row> rows={(w.sync_jobs as Row[]) ?? []} empty="No syncs yet." columns={[{ key: "provider", label: "App" }, { key: "state", label: "State", render: (j) => <Badge tone={statusTone(j.state)}>{String(j.state)}</Badge> }, { key: "items_processed", label: "Items", align: "right", render: (j) => n(j.items_processed) }, { key: "error", label: "Error", render: (j) => <span className="text-xs text-danger">{String(j.error ?? "")}</span> }, { key: "created_at", label: "When", render: (j) => ago(j.created_at) }]} /></Card>
        <Card title="Coin ledger" className="lg:col-span-2"><Table<Row> rows={(w.ledger as Row[]) ?? []} empty="No coin movements." columns={[{ key: "created_at", label: "When", render: (l) => when(l.created_at) }, { key: "kind", label: "Kind" }, { key: "amount", label: "Coins", align: "right", render: (l) => n(l.amount) }, { key: "provider", label: "Provider" }, { key: "reason", label: "Reason" }]} /></Card>
      </div>
    </>
  );
}
