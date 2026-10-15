import Link from "next/link";
import { Card, PageHeader, Table, Unavailable } from "@/components/ui";
import { TimeBars } from "@/components/charts";
import { pivot } from "@/lib/pivot";
import { page } from "@/lib/server/api";
import { n } from "@/lib/format";

export const dynamic = "force-dynamic";
type Row = Record<string, unknown>;

export default async function Usage() {
  const r = await page<Record<string, any>>("/usage");
  if (!r.ok) return <><PageHeader title="Usage" /><Unavailable message={r.message} /></>;
  const d = r.data;
  const metrics = pivot(d.daily ?? [], "day", "metric", "quantity");
  const q = pivot(((d.daily as Row[]) ?? []).filter((x) => x.metric === "rag_query"), "day", "metric", "quantity");
  const t = pivot(((d.daily as Row[]) ?? []).filter((x) => x.metric === "llm_tokens"), "day", "metric", "quantity");
  const top = (rows: Row[], label: string) => (
    <Table<Row> rows={rows} empty="No activity." columns={[{ key: "name", label: "Workspace", render: (x) => <Link className="hover:underline" href={`/workspaces/${x.org_id}`}>{String(x.name)}</Link> }, { key: "quantity", label: label, align: "right", render: (x) => n(x.quantity) }]} />
  );
  return (
    <>
      <PageHeader title="Usage" sub="What workspaces use Breno for, and who is signing up." />
      <div className="grid gap-4 lg:grid-cols-2">
        <Card title="Sign-ups per day, 30 days"><TimeBars data={(d.signups_by_day ?? []).map((x: Row) => ({ day: String(x.day).slice(5, 10), signups: Number(x.signups) }))} keys={[{ key: "signups", name: "Sign-ups" }]} /></Card>
        <Card title="Questions asked per day"><TimeBars data={q.data} keys={q.keys} /></Card>
        <Card title="Model tokens per day" sub={d.note}><TimeBars data={t.data} keys={t.keys} /></Card>
        <Card title="Everything recorded, per day"><TimeBars data={metrics.data} keys={metrics.keys} stacked /></Card>
        <Card title="Top workspaces by questions, 7 days">{top(d.top_questions_7d ?? [], "Questions")}</Card>
        <Card title="Top workspaces by model tokens, 7 days">{top(d.top_tokens_7d ?? [], "Tokens")}</Card>
      </div>
    </>
  );
}
