import { Badge, Card, PageHeader, Table, Unavailable, statusTone } from "@/components/ui";
import { page } from "@/lib/server/api";
import { ago, n } from "@/lib/format";

export const dynamic = "force-dynamic";
type Row = Record<string, unknown>;

export default async function Users({ searchParams }: { searchParams: Promise<{ q?: string }> }) {
  const sp = await searchParams;
  const r = await page<Row[]>(`/users?limit=100&q=${encodeURIComponent(sp.q ?? "")}`);
  return (
    <>
      <PageHeader title="Users" sub="Accounts across the platform. Email addresses are personal data, so opening this page is recorded in the admin audit." />
      <form className="mb-4 flex gap-2 text-sm">
        <input name="q" defaultValue={sp.q} placeholder="Search email or name" className="w-72 rounded-md border border-hairline-strong bg-surface px-3 py-2 outline-none focus:border-accent" />
        <button className="rounded-md border border-hairline-strong bg-surface px-4 py-2 hover:bg-surface-subtle">Search</button>
      </form>
      <Card>
        {r.ok ? (
          <Table<Row> rows={r.data} columns={[
            { key: "email", label: "Email" }, { key: "name", label: "Name" },
            { key: "status", label: "Status", render: (u) => <Badge tone={statusTone(u.status)}>{String(u.status)}</Badge> },
            { key: "email_verified", label: "Email verified", render: (u) => (u.email_verified ? "Yes" : <Badge tone="warn">No</Badge>) },
            { key: "mfa_enabled", label: "2FA", render: (u) => (u.mfa_enabled ? "On" : "Off") },
            { key: "workspaces", label: "Workspaces", align: "right", render: (u) => n(u.workspaces) },
            { key: "login_count", label: "Sign-ins", align: "right", render: (u) => n(u.login_count) },
            { key: "last_login", label: "Last sign-in", render: (u) => ago(u.last_login) },
            { key: "created_at", label: "Joined", render: (u) => ago(u.created_at) },
          ]} />
        ) : <Unavailable message={r.message} />}
      </Card>
    </>
  );
}
