'use client';

import React, { useEffect, useState } from 'react';
import Link from 'next/link';
import { useRouter } from 'next/navigation';
import { AlertTriangle, ArrowUp, CheckCircle2, ChevronRight, Download, Library, Plug, Upload } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { DailyBars, GrowthChart, OriginBars, ReadableRing, type DayPoint } from '@/components/charts/home-charts';
import {
  Button, Card, EmptyCard, LinkButton, Notice, PageContainer, PageHeader, SectionCard, SkeletonRows,
} from '@/components/page/primitives';
import { providerLabel } from '@/lib/source-provenance';
import { getStoredUser } from '@/lib/auth';
import { timeAgo } from '@/lib/utils';

// /home — is my knowledge safe, current and portable? Every number comes from
// GET /knowledge/overview, which the API computes under the read rule. This
// page does no counting of its own, and shows nothing it was not given.

interface Overview {
  items: { total: number; processing: number; failed: number; added_last_7_days: number };
  sources: {
    total: number;
    need_attention: number;
    last_sync_at?: string;
    attention: { id: string; name: string; provider: string; reason: string }[];
  };
  last_export: { id: string; scope: string; item_count: number; finished_at: string; downloadable: boolean } | null;
  recent: {
    id: string;
    title: string;
    created_at: string;
    provenance: { source_type?: string; provider?: string; connection_name?: string };
  }[];
  daily: DayPoint[];
  origins: { key: string; count: number }[];
}

export default function HomePage() {
  return (
    <DashboardLayout title="Home">
      <HomeInner />
    </DashboardLayout>
  );
}

// A request can lose a race with the session renewal that runs on page load,
// or hit the server while it is still starting. Neither means the data is
// unavailable, so ask a few times before saying so.
async function fetchOverview(): Promise<Overview> {
  let message = 'Could not load your overview.';
  for (let attempt = 0; attempt < 3; attempt++) {
    if (attempt > 0) await new Promise((r) => setTimeout(r, 700 * attempt));
    try {
      const res = await fetch('/api/knowledge/overview');
      const d = await res.json();
      if (d.success && d.data) return d.data as Overview;
      message = d.error?.message || message;
      if (res.status !== 401 && res.status < 500) break;
    } catch {
      /* network blip: try again */
    }
  }
  throw new Error(message);
}

function HomeInner() {
  const router = useRouter();
  const [data, setData] = useState<Overview | null>(null);
  const [error, setError] = useState('');
  // Read after mount: the profile lives in localStorage, which the server render cannot see.
  const [demoSandbox, setDemoSandbox] = useState(false);
  useEffect(() => setDemoSandbox(getStoredUser()?.demo_sandbox === true), []);
  const [draft, setDraft] = useState('');
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    let live = true;
    setError('');
    fetchOverview()
      .then((d) => live && setData(d))
      .catch((e: Error) => live && setError(e.message));
    return () => {
      live = false;
    };
  }, [attempt]);

  const ask = (e: React.FormEvent) => {
    e.preventDefault();
    const q = draft.trim();
    if (q) router.push(`/chat?q=${encodeURIComponent(q)}`);
  };

  return (
    <PageContainer width="narrow">
      <PageHeader title="Home" />

      {demoSandbox && (
        <Notice kind="info" className="mb-4">
          <span className="font-semibold">Demo workspace. </span>
          This account contains some demo data. Feel free to add anything you like. The account and everything in it
          will be deleted the moment you log out.
        </Notice>
      )}

      <form
        onSubmit={ask}
        className="mb-6 flex items-center gap-2 rounded-[16px] border border-hairline bg-surface p-2 shadow-card transition focus-within:border-hairline-strong"
      >
        <label htmlFor="home-ask" className="sr-only">
          Ask your knowledge
        </label>
        <input
          id="home-ask"
          value={draft}
          onChange={(e) => setDraft(e.target.value)}
          placeholder="Ask your knowledge"
          className="h-10 min-w-0 flex-1 bg-transparent px-2 text-sm text-primary outline-none placeholder:text-muted"
        />
        <button
          type="submit"
          disabled={!draft.trim()}
          aria-label="Ask"
          className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-action-primary text-action-primary-text transition hover:bg-action-primary-hover disabled:cursor-not-allowed disabled:opacity-40"
        >
          <ArrowUp size={16} />
        </button>
      </form>

      {error && (
        <div className="space-y-3">
          <Notice kind="error">{error}</Notice>
          <Button variant="secondary" size="sm" onClick={() => setAttempt((n) => n + 1)}>
            Try again
          </Button>
        </div>
      )}
      {!data && !error && <SkeletonRows rows={4} />}
      {data && <Body data={data} />}
    </PageContainer>
  );
}

function Body({ data }: { data: Overview }) {
  const { items, sources, last_export: lastExport, recent } = data;

  if (items.total === 0 && sources.total === 0) {
    return (
      <EmptyCard
        icon={<Library size={18} />}
        title="Start your knowledge"
        description="Add a file or connect a source."
        actions={
          <>
            <LinkButton href="/knowledge" icon={<Upload size={14} />}>Add knowledge</LinkButton>
            <LinkButton href="/integrations" variant="secondary" icon={<Plug size={14} />}>Connect a source</LinkButton>
          </>
        }
      />
    );
  }

  const problems = items.failed + sources.need_attention;

  return (
    <div className="space-y-6">
      <div className="grid gap-3 sm:grid-cols-3">
        <Stat
          label="Items kept"
          value={items.total.toLocaleString()}
          href="/knowledge"
          note={[
            items.added_last_7_days > 0 ? `${items.added_last_7_days.toLocaleString()} added this week` : '',
            items.processing > 0 ? `${items.processing.toLocaleString()} processing` : '',
          ].filter(Boolean).join(' · ') || 'Nothing new this week'}
        />
        <Stat
          label="Sources"
          value={sources.total.toLocaleString()}
          href="/integrations"
          note={sources.total === 0 ? 'None connected' : sources.last_sync_at ? `Last synced ${timeAgo(sources.last_sync_at)}` : 'Not synced yet'}
        />
        <Stat
          label="Last export"
          value={lastExport ? timeAgo(lastExport.finished_at) : 'Never'}
          href="/export"
          note={lastExport ? `${lastExport.item_count.toLocaleString()} items${lastExport.downloadable ? '' : ' · expired'}` : 'Export anytime'}
        />
      </div>

      <Charts data={data} />

      {problems === 0 ? (
        <p className="flex items-center gap-2 text-[12px] text-secondary">
          <CheckCircle2 size={14} /> Everything is syncing and readable.
        </p>
      ) : (
        <SectionCard icon={<AlertTriangle size={15} />} title="Needs attention" bodyClassName="p-0">
          <ul className="divide-y divide-hairline">
            {sources.attention.map((s) => (
              <Row key={s.id} href="/integrations" title={`${s.name || providerLabel(s.provider)}`} meta={s.reason} action="Fix" />
            ))}
            {items.failed > 0 && (
              <Row
                href="/knowledge"
                title={`${items.failed.toLocaleString()} ${items.failed === 1 ? 'item' : 'items'} failed processing`}
                meta="Still in your library."
                action="Review"
              />
            )}
          </ul>
        </SectionCard>
      )}

      <SectionCard
        title="Recently added"
        bodyClassName="p-0"
        actions={<Link href="/knowledge" className="text-xs font-semibold text-action-primary hover:underline">View all</Link>}
      >
        {recent.length === 0 ? (
          <p className="px-5 py-4 text-sm text-secondary">Nothing yet.</p>
        ) : (
          <ul className="divide-y divide-hairline">
            {recent.map((r) => (
              <Row
                key={r.id}
                href={`/knowledge/${encodeURIComponent(r.id)}`}
                title={r.title || 'Untitled'}
                meta={`${originOf(r.provenance)} · ${timeAgo(r.created_at)}`}
              />
            ))}
          </ul>
        )}
      </SectionCard>

      <div className="flex justify-end">
        <LinkButton href="/export" variant="secondary" icon={<Download size={14} />}>Export everything</LinkButton>
      </div>
    </div>
  );
}

const SOURCE_TYPES: Record<string, string> = {
  upload: 'Uploads', note: 'Notes', link: 'Links', voice: 'Voice', photo: 'Photos',
  meeting: 'Meetings', import: 'Imports', connector: 'Connected', other: 'Other',
};
const originLabel = (key: string) => SOURCE_TYPES[key] ?? providerLabel(key);

function Charts({ data }: { data: Overview }) {
  const { items, daily, origins } = data;
  const readable = Math.max(0, items.total - items.processing - items.failed);
  const addedIn30 = daily.reduce((n, d) => n + d.added, 0);
  return (
    <div className="grid gap-4 lg:grid-cols-3">
      <SectionCard title="Knowledge over time" className="lg:col-span-2" bodyClassName="pt-2">
        <GrowthChart data={daily} />
      </SectionCard>
      <SectionCard title="Read successfully">
        <ReadableRing readable={readable} total={items.total} processing={items.processing} failed={items.failed} />
        <p className="mt-3 text-center text-xs text-secondary">
          {items.processing > 0 ? `${items.processing.toLocaleString()} processing` : 'None processing'}
          {' · '}
          {items.failed > 0 ? `${items.failed.toLocaleString()} failed` : 'None failed'}
        </p>
      </SectionCard>
      <SectionCard title="Added per day" className="lg:col-span-2" bodyClassName="pt-2">
        {addedIn30 === 0 ? (
          <p className="py-10 text-center text-sm text-secondary">Nothing added in the last 30 days.</p>
        ) : (
          <DailyBars data={daily} />
        )}
      </SectionCard>
      <SectionCard title="Where it comes from" bodyClassName="pt-2">
        <OriginBars data={origins.map((o) => ({ label: originLabel(o.key), count: o.count }))} />
      </SectionCard>
    </div>
  );
}

function originOf(p: Overview['recent'][number]['provenance']): string {
  if (p.connection_name) return p.connection_name;
  if (p.provider) return providerLabel(p.provider);
  switch (p.source_type) {
    case 'upload': return 'Upload';
    case 'note': return 'Note';
    case 'link': return 'Link';
    case 'voice': return 'Voice';
    case 'photo': return 'Photo';
    case 'meeting': return 'Meeting';
    case 'import': return 'Import';
    default: return 'Added';
  }
}

function Stat({ label, value, note, href }: { label: string; value: string; note: string; href: string }) {
  return (
    <Link href={href} className="block">
      <Card className="h-full px-5 py-4 transition hover:border-hairline-strong">
        <p className="text-xs font-semibold text-secondary">{label}</p>
        <p className="mt-1 text-[24px] font-semibold tracking-tight text-primary">{value}</p>
        <p className="mt-1 text-xs text-secondary">{note}</p>
      </Card>
    </Link>
  );
}

function Row({ href, title, meta, action }: { href: string; title: string; meta?: string; action?: string }) {
  return (
    <li>
      <Link href={href} className="flex items-center gap-3 px-5 py-3 transition hover:bg-surface-subtle">
        <div className="min-w-0 flex-1">
          <p className="truncate text-sm font-medium text-primary">{title}</p>
          {meta && <p className="truncate text-xs text-secondary">{meta}</p>}
        </div>
        {action ? (
          <span className="text-xs font-semibold text-action-primary">{action}</span>
        ) : (
          <ChevronRight size={15} className="text-muted" />
        )}
      </Link>
    </li>
  );
}
