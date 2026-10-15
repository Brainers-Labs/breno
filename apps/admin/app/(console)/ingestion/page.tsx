import Link from "next/link";
import { Badge, Card, PageHeader, Stat, Table, Unavailable, statusTone } from "@/components/ui";
import { page } from "@/lib/server/api";
import { ago, n } from "@/lib/format";

export const dynamic = "force-dynamic";
type Row = Record<string, unknown>;
const err = (r: Row) => <span className="text-xs text-danger">{String(r.error ?? "")}</span>;
const ws = (r: Row) => <Link className="font-mono text-xs hover:underline" href={`/workspaces/${r.org_id}`}>{String(r.org_id).slice(0, 8)}</Link>;

export default async function Ingestion() {
  const r = await page<Record<string, Row[]>>("/ingestion");
  if (!r.ok) return <><PageHeader title="Ingestion" /><Unavailable message={r.message} /></>;
  const d = r.data;
  return (
    <>
      <PageHeader title="Ingestion" sub="What is failing or stuck between a source and a stored item." />
      <div className="mb-6 grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Stat label="Unhealthy sources" value={n(d.unhealthy_connectors?.length)} tone={d.unhealthy_connectors?.length ? "warn" : undefined} />
        <Stat label="Failed syncs, 24h" value={n(d.failed_syncs?.length)} tone={d.failed_syncs?.length ? "warn" : undefined} />
        <Stat label="Stuck document jobs" value={n(d.stuck_processing?.length)} tone={d.stuck_processing?.length ? "bad" : undefined} />
        <Stat label="Dead-letter types, 7d" value={n(d.dead_letters?.length)} />
      </div>
      <div className="space-y-6">
        <Card title="By app" sub="How many connections each app has and how many are healthy">
          <Table<Row> rows={d.by_provider} empty="No sources connected yet." columns={[{ key: "provider_name", label: "App" }, { key: "connections", label: "Connections", align: "right", render: (x) => n(x.connections) }, { key: "healthy", label: "Healthy", align: "right", render: (x) => n(x.healthy) }, { key: "failing", label: "Failing", align: "right", render: (x) => (Number(x.failing) ? <Badge tone="bad">{n(x.failing)}</Badge> : "0") }]} />
        </Card>
        <Card title="Sources needing attention" sub="Failing, never synced, or not synced for 48 hours">
          <Table<Row> rows={d.unhealthy_connectors} empty="Every enabled source is syncing." columns={[{ key: "org_name", label: "Workspace", render: (x) => <Link className="hover:underline" href={`/workspaces/${x.org_id}`}>{String(x.org_name)}</Link> }, { key: "provider_name", label: "App" }, { key: "state", label: "State", render: (x) => <Badge tone={statusTone(x.state)}>{String(x.state)}</Badge> }, { key: "sync_failures", label: "Failures", align: "right", render: (x) => n(x.sync_failures) }, { key: "last_sync_at", label: "Last sync", render: (x) => ago(x.last_sync_at) }]} />
        </Card>
        <Card title="Failed syncs, last 24 hours">
          <Table<Row> rows={d.failed_syncs} empty="No failed syncs." columns={[{ key: "provider", label: "App" }, { key: "org_id", label: "Workspace", render: ws }, { key: "attempts", label: "Attempts", align: "right", render: (x) => n(x.attempts) }, { key: "error", label: "Error", render: err }, { key: "created_at", label: "When", render: (x) => ago(x.created_at) }]} />
        </Card>
        <Card title="Document jobs stuck for over an hour" sub="Neither finished nor failed">
          <Table<Row> rows={d.stuck_processing} empty="Nothing stuck." columns={[{ key: "org_id", label: "Workspace", render: ws }, { key: "status", label: "Status" }, { key: "attempts", label: "Attempts", align: "right", render: (x) => n(x.attempts) }, { key: "updated_at", label: "Last moved", render: (x) => ago(x.updated_at) }]} />
        </Card>
        <Card title="Document jobs that failed, 24 hours">
          <Table<Row> rows={d.failed_processing} empty="No failures." columns={[{ key: "org_id", label: "Workspace", render: ws }, { key: "attempts", label: "Attempts", align: "right", render: (x) => n(x.attempts) }, { key: "error", label: "Error", render: err }, { key: "updated_at", label: "When", render: (x) => ago(x.updated_at) }]} />
        </Card>
        <Card title="Dead letters, 7 days" sub="Events that failed all their retries">
          <Table<Row> rows={d.dead_letters} empty="None." columns={[{ key: "event_type", label: "Event" }, { key: "count", label: "Count", align: "right", render: (x) => n(x.count) }, { key: "sample", label: "Example error", render: (x) => <span className="text-xs text-danger">{String(x.sample ?? "")}</span> }, { key: "latest", label: "Latest", render: (x) => ago(x.latest) }]} />
        </Card>
        <Card title="Failed exports, 7 days">
          <Table<Row> rows={d.failed_exports} empty="None." columns={[{ key: "org_id", label: "Workspace", render: ws }, { key: "scope", label: "Scope" }, { key: "error", label: "Error", render: err }, { key: "created_at", label: "When", render: (x) => ago(x.created_at) }]} />
        </Card>
      </div>
    </>
  );
}
