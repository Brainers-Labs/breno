import { Badge, Card, PageHeader, Unavailable } from "@/components/ui";
import { page } from "@/lib/server/api";
import { ago } from "@/lib/format";
import { HandledButton } from "./handled-button";

export const dynamic = "force-dynamic";
type Row = Record<string, unknown>;

export default async function Inbox() {
  const r = await page<Row[]>("/inbox?limit=100");
  return (
    <>
      <PageHeader title="Inbox" sub="Messages from the website's contact form, saved here as well as emailed, so none is lost. Opening this page is recorded in the admin audit." />
      {!r.ok ? <Unavailable message={r.message} /> : !r.data.length ? <Card><p className="py-6 text-center text-sm text-muted">No messages yet.</p></Card> : (
        <ul className="space-y-3">
          {r.data.map((m) => (
            <li key={String(m.id)}>
              <Card>
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div>
                    <p className="text-sm font-medium">{String(m.name || "No name")} <span className="font-normal text-secondary">&lt;{String(m.email)}&gt;</span></p>
                    <p className="text-xs text-muted">{m.topic ? `${m.topic} · ` : ""}{ago(m.created_at)}</p>
                  </div>
                  {m.handled_at ? <Badge tone="ok">Handled by {String(m.handled_by ?? "someone")}</Badge> : <HandledButton id={String(m.id)} />}
                </div>
                <p className="mt-3 whitespace-pre-wrap text-sm">{String(m.message)}</p>
                <p className="mt-3 text-sm"><a className="text-accent underline" href={`mailto:${m.email}?subject=Re: ${encodeURIComponent(String(m.topic || "your message to Breno"))}`}>Reply by email</a></p>
              </Card>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
