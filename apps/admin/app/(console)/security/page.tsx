import { Card, PageHeader, Table, Unavailable } from "@/components/ui";
import { TimeBars } from "@/components/charts";
import { page } from "@/lib/server/api";
import { ago, n } from "@/lib/format";

export const dynamic = "force-dynamic";
type Row = Record<string, unknown>;

export default async function Security() {
  const r = await page<Record<string, Row[]>>("/security");
  if (!r.ok) return <><PageHeader title="Security" /><Unavailable message={r.message} /></>;
  const d = r.data;
  const days = new Map<string, Row>();
  for (const x of d.successes_by_day ?? []) days.set(String(x.day).slice(5, 10), { day: String(x.day).slice(5, 10), successes: Number(x.successes), failures: 0 });
  for (const x of d.failures_by_day ?? []) { const k = String(x.day).slice(5, 10); days.set(k, { ...(days.get(k) ?? { day: k, successes: 0 }), failures: Number(x.failures) }); }
  return (
    <>
      <PageHeader title="Security" sub="Customer sign-in activity. It holds email addresses and IPs, so opening this page is recorded in the admin audit." />
      <div className="grid gap-4 lg:grid-cols-2">
        <Card title="Sign-ins per day, 14 days"><TimeBars data={[...days.values()].sort((a, b) => String(a.day).localeCompare(String(b.day)))} keys={[{ key: "successes", name: "Succeeded" }, { key: "failures", name: "Failed" }]} /></Card>
        <Card title="Noisy addresses, last 24 hours" sub="Three or more failures from one IP">
          <Table<Row> rows={d.noisy_ips ?? []} empty="No address stands out." columns={[{ key: "ip_address", label: "IP" }, { key: "failures", label: "Failures", align: "right", render: (x) => n(x.failures) }, { key: "accounts", label: "Accounts tried", align: "right", render: (x) => n(x.accounts) }, { key: "latest", label: "Latest", render: (x) => ago(x.latest) }]} />
        </Card>
        <Card title="Recent failed sign-ins" className="lg:col-span-2">
          <Table<Row> rows={d.recent_failures ?? []} empty="No failures recorded." columns={[{ key: "email", label: "Email" }, { key: "ip_address", label: "IP" }, { key: "event_type", label: "Event" }, { key: "device_details", label: "Device" }, { key: "created_at", label: "When", render: (x) => ago(x.created_at) }]} />
        </Card>
      </div>
    </>
  );
}
