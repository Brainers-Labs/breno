import Link from "next/link";
import { Badge, Card, PageHeader, Table, Unavailable, statusTone } from "@/components/ui";
import { page } from "@/lib/server/api";
import { ago, n } from "@/lib/format";

export const dynamic = "force-dynamic";
type Row = Record<string, unknown>;
const SORTS = [["created", "Newest"], ["active", "Recently active"], ["documents", "Most documents"], ["questions", "Most questions"], ["balance", "Coin balance"], ["name", "Name"]];

export default async function Workspaces({ searchParams }: { searchParams: Promise<{ q?: string; status?: string; sort?: string }> }) {
  const sp = await searchParams;
  const qs = new URLSearchParams({ q: sp.q ?? "", status: sp.status ?? "", sort: sp.sort ?? "created", limit: "100" });
  const r = await page<Row[]>(`/workspaces?${qs}`);
  return (
    <>
      <PageHeader title="Workspaces" sub="Every workspace with its size and activity. Counts only: the portal never shows what is inside one." />
      <form className="mb-4 flex flex-wrap gap-2 text-sm">
        <input name="q" defaultValue={sp.q} placeholder="Search by name" className="w-64 rounded-md border border-hairline-strong bg-surface px-3 py-2 outline-none focus:border-accent" />
        <select name="status" defaultValue={sp.status ?? ""} className="rounded-md border border-hairline-strong bg-surface px-3 py-2">
          <option value="">Any status</option><option value="active">Active</option><option value="suspended">Suspended</option><option value="deleting">Deleting</option>
        </select>
        <select name="sort" defaultValue={sp.sort ?? "created"} className="rounded-md border border-hairline-strong bg-surface px-3 py-2">
          {SORTS.map(([v, l]) => <option key={v} value={v}>{l}</option>)}
        </select>
        <button className="rounded-md border border-hairline-strong bg-surface px-4 py-2 hover:bg-surface-subtle">Apply</button>
      </form>
      <Card>
        {r.ok ? (
          <Table<Row>
            rows={r.data}
            columns={[
              { key: "name", label: "Workspace", render: (w) => <Link className="font-medium hover:underline" href={`/workspaces/${w.id}`}>{String(w.name)}</Link> },
              { key: "status", label: "Status", render: (w) => <Badge tone={statusTone(w.status)}>{String(w.status)}</Badge> },
              { key: "members", label: "Members", align: "right", render: (w) => n(w.members) },
              { key: "documents", label: "Documents", align: "right", render: (w) => n(w.documents) },
              { key: "sources", label: "Sources", align: "right", render: (w) => n(w.sources) },
              { key: "questions_30d", label: "Questions 30d", align: "right", render: (w) => n(w.questions_30d) },
              { key: "coin_balance", label: "Coins", align: "right", render: (w) => n(w.coin_balance) },
              { key: "last_active_at", label: "Last active", render: (w) => ago(w.last_active_at) },
              { key: "created_at", label: "Created", render: (w) => ago(w.created_at) },
            ]}
          />
        ) : <Unavailable message={r.message} />}
      </Card>
    </>
  );
}
