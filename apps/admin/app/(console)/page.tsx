import { PageHeader, Unavailable } from "@/components/ui";
import { page } from "@/lib/server/api";
import { LiveOverview, type OverviewData } from "./live-overview";

export const dynamic = "force-dynamic";

export default async function OverviewPage() {
  const r = await page<OverviewData>("/overview");
  return (
    <>
      <PageHeader title="Overview" sub="Is it up, is it healthy, and what changed." />
      {r.ok ? <LiveOverview initial={r.data} /> : <Unavailable message={r.message} />}
    </>
  );
}
