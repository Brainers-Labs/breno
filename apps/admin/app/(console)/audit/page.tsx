import { Badge, Card, PageHeader, Table, Unavailable } from "@/components/ui";
import { page } from "@/lib/server/api";
import { when } from "@/lib/format";

export const dynamic = "force-dynamic";
type Row = Record<string, unknown>;

export default async function Audit({ searchParams }: { searchParams: Promise<{ action?: string }> }) {
  const sp = await searchParams;
  const r = await page<Row[]>(`/audit?limit=200&action=${encodeURIComponent(sp.action ?? "")}`);
  return (
    <>
      <PageHeader title="Admin audit" sub="Everything administrators did, sign-ins included. The database refuses to edit or delete these rows." />
      <form className="mb-4 flex gap-2 text-sm">
        <input name="action" defaultValue={sp.action} placeholder="Filter by action, e.g. workspace" className="w-72 rounded-md border border-hairline-strong bg-surface px-3 py-2 outline-none focus:border-accent" />
        <button className="rounded-md border border-hairline-strong bg-surface px-4 py-2 hover:bg-surface-subtle">Filter</button>
      </form>
      <Card>
        {r.ok ? <Table<Row> rows={r.data} columns={[
          { key: "at", label: "When", render: (x) => when(x.at) },
          { key: "admin_email", label: "Who" },
          { key: "action", label: "Action", className: "font-mono text-xs" },
          { key: "outcome", label: "Outcome", render: (x) => <Badge tone={x.outcome === "ok" ? "ok" : "bad"}>{String(x.outcome)}</Badge> },
          { key: "target_id", label: "Target", render: (x) => <span className="font-mono text-xs">{x.target_type ? `${x.target_type} ${String(x.target_id).slice(0, 8)}` : "—"}</span> },
          { key: "detail", label: "Detail", render: (x) => <span className="text-xs text-secondary">{Object.keys((x.detail as object) ?? {}).length ? JSON.stringify(x.detail) : ""}</span> },
          { key: "ip", label: "IP", className: "font-mono text-xs" },
        ]} /> : <Unavailable message={r.message} />}
      </Card>
    </>
  );
}
