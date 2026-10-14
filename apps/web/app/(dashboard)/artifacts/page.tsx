'use client';

import Link from 'next/link';
import React, { useEffect, useState } from 'react';
import { Check, Copy, ExternalLink, FileText, Globe, HelpCircle, LayoutDashboard, Lock, MessageSquare, Search, Send } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Card, Chip, HelpButton, LinkButton, PageContainer, PageHeader, Pill, SkeletonRows, inputClass } from '@/components/page/primitives';
import { HowItWorksModal, MockFlow, MockLine, MockPill, MockWindow, useHowItWorks } from '@/components/page/how-it-works';
import { cn } from '@/lib/utils';

interface Artifact {
  id: string;
  title: string;
  kind: 'page' | 'report' | 'dashboard';
  description: string;
  creator_name: string;
  agent_name: string;
  share_token?: string;
  view_count: number;
  size_bytes: number;
  created_at: string;
  updated_at: string;
}

const IDEAS = [
  { title: 'Live KPI Dashboard', prompt: 'Publish a live HTML status dashboard showing our weekly performance and stats.' },
  { title: 'Project Report', prompt: 'Build a standalone project progress report page with an executive summary.' },
  { title: 'Comparison Table', prompt: 'Create an interactive HTML table comparing our key metrics and trends.' },
];

const STEPS = [
  {
    title: 'Your AI employee makes a page',
    body: 'Ask for a dashboard, report, or HTML page. Each page gets its own link.',
    art: (
      <MockFlow
        left={
          <MockWindow label="Ask your agent">
            <div className="rounded-[8px] border border-hairline p-2.5 text-[11px] text-primary">Turn this week&apos;s results into a report with a chart.</div>
            <div className="mt-2.5 flex items-center justify-between text-[9px] text-secondary">From the work just done <MockPill dark><Send size={9} /> Send</MockPill></div>
          </MockWindow>
        }
        right={
          <MockWindow label="Artifact preview">
            <p className="text-[11.5px] font-semibold text-primary">Weekly report</p>
            <p className="text-[9px] text-secondary">Completed requests</p>
            <div className="mt-2 flex h-16 items-end gap-2">
              {[40, 62, 48, 75, 92].map((h, i) => (
                <div key={i} className={cn('w-5 rounded-t', i === 4 ? 'bg-action-primary' : 'bg-hairline-strong')} style={{ height: `${h}%` }} />
              ))}
            </div>
            <div className="mt-2 flex items-center justify-between border-t border-hairline pt-1.5 text-[9px]"><span className="flex items-center gap-1 text-primary"><Check size={9} /> Report created</span><span className="text-secondary">Open page ↗</span></div>
          </MockWindow>
        }
      />
    ),
  },
  {
    title: 'Private until you share it',
    body: 'Every artifact stays inside your workspace. Members can open it here; nobody outside can see it until someone shares it.',
    art: (
      <MockWindow label="Weekly report" className="w-[300px]">
        <div className="flex items-center gap-2 text-[11px] text-primary"><Lock size={12} /> Private to your workspace</div>
        <div className="mt-3 space-y-1.5"><MockLine w="w-4/5" strong /><MockLine /><MockLine w="w-3/5" /></div>
      </MockWindow>
    ),
  },
  {
    title: 'Share it with one link',
    body: 'Share creates an unguessable read-only link for clients or teammates outside Breno. Stop sharing any time and the link stops working at once.',
    art: (
      <MockWindow label="Share" className="w-[320px]">
        <div className="flex items-center gap-2 rounded-[8px] border border-hairline px-2 py-1.5 text-[10px] text-secondary"><Globe size={11} /> breno.app/a/7f3c…e91</div>
        <div className="mt-2.5 flex gap-1.5"><MockPill dark>Copy link</MockPill><MockPill>Stop sharing</MockPill></div>
      </MockWindow>
    ),
  },
  {
    title: 'Everything in one place',
    body: 'Pages, reports and dashboards from every agent land here, newest first, with who made them and how often they were opened.',
    art: (
      <div className="w-[340px] space-y-2">
        {['Weekly report', 'Pipeline dashboard', 'Vendor comparison'].map((t) => (
          <MockWindow key={t} label={t} className="w-full"><MockLine w="w-2/3" /></MockWindow>
        ))}
      </div>
    ),
  },
];

const KIND_ICON = { page: FileText, report: FileText, dashboard: LayoutDashboard };

export default function ArtifactsPage() {
  const how = useHowItWorks('artifacts');
  const [items, setItems] = useState<Artifact[] | null>(null);
  const [kind, setKind] = useState('');
  const [q, setQ] = useState('');
  const [copied, setCopied] = useState<string | null>(null);
  const [error, setError] = useState('');

  useEffect(() => {
    const h = setTimeout(() => {
      const qs = new URLSearchParams();
      if (kind) qs.set('kind', kind);
      if (q.trim()) qs.set('q', q.trim());
      fetch(`/api/artifacts?${qs}`)
        .then((r) => r.json())
        .then((d) => {
          if (d.success === false) throw new Error(d.error?.message);
          setItems(d.data ?? []);
        })
        .catch((e) => {
          setError(e.message || 'Could not load artifacts');
          setItems([]);
        });
    }, 200);
    return () => clearTimeout(h);
  }, [kind, q]);

  const copy = async (text: string, key: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(key);
      setTimeout(() => setCopied(null), 1500);
    } catch {
      /* clipboard unavailable */
    }
  };

  const empty = items !== null && items.length === 0 && !kind && !q;

  return (
    <DashboardLayout title="Artifacts" bare>
      <PageContainer width="default">
        <PageHeader
          title="Artifacts"
          description="Web pages, reports, and dashboards your agents publish. They are private to your workspace until you share them."
          actions={<HelpButton onClick={how.show} />}
        />
        {error && <p className="mb-3 text-sm text-primary"><span className="font-semibold">Error: </span>{error}</p>}

        {items === null ? (
          <SkeletonRows rows={3} />
        ) : empty ? (
          <Card className="flex flex-col items-center px-6 py-10 text-center">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img src="/illustrations/artifacts-empty.svg" alt="" aria-hidden className="h-[170px] w-[300px] rounded-[14px] border border-hairline" />
            <p className="mt-6 text-xl font-semibold text-primary">No published artifacts yet</p>
            <p className="mt-2 max-w-[340px] text-[14px] leading-relaxed text-secondary">
              When your agents publish dashboards, reports, or web pages, they appear here. Each one is private to your workspace until you choose to share it.
            </p>
            <div className="mt-5 flex flex-wrap justify-center gap-2">
              <LinkButton href="/agents" icon={<MessageSquare size={14} />}>Open your agents</LinkButton>
              <button type="button" onClick={how.show} className="inline-flex h-9 items-center gap-1.5 rounded-full border border-hairline px-4 text-[12px] font-semibold text-primary hover:bg-surface-subtle">
                <HelpCircle size={14} /> How artifacts work
              </button>
            </div>
            <p className="mt-8 text-xs font-medium text-secondary">Ideas your agent can build &amp; publish:</p>
            <div className="mt-3 grid w-full max-w-[540px] grid-cols-1 gap-2.5 sm:grid-cols-3">
              {IDEAS.map((idea) => (
                <button key={idea.title} type="button" onClick={() => copy(idea.prompt, idea.title)}
                  className="rounded-[12px] border border-hairline bg-surface-subtle p-3 text-left transition hover:border-hairline-strong">
                  <span className="flex items-center justify-between text-xs font-semibold text-primary">{idea.title}{copied === idea.title ? <Check size={12} /> : <Copy size={12} className="text-secondary" />}</span>
                  <span className="mt-1.5 block text-[11px] leading-snug text-secondary">“{idea.prompt}”</span>
                  <span className="mt-2 block text-[10px] text-secondary">{copied === idea.title ? 'Copied' : 'Click to copy prompt'}</span>
                </button>
              ))}
            </div>
          </Card>
        ) : (
          <>
            <div className="mb-4 flex flex-wrap items-center gap-2">
              <div className="relative w-full max-w-xs">
                <Search size={14} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-secondary" />
                <input value={q} onChange={(e) => setQ(e.target.value)} placeholder="Search artifacts…" aria-label="Search artifacts" className={cn(inputClass, 'h-9 rounded-full pl-8')} />
              </div>
              {[['', 'All'], ['page', 'Pages'], ['report', 'Reports'], ['dashboard', 'Dashboards']].map(([k, l]) => (
                <Chip key={k} active={kind === k} onClick={() => setKind(k)}>{l}</Chip>
              ))}
            </div>
            {items.length === 0 ? (
              <Card className="px-6 py-12 text-center text-sm text-secondary">Nothing matches.</Card>
            ) : (
              <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
                {items.map((a) => {
                  const Icon = KIND_ICON[a.kind] ?? FileText;
                  return (
                    <Link key={a.id} href={`/artifacts/${a.id}`} className="group">
                      <Card className="h-full p-4 transition group-hover:border-hairline-strong group-hover:shadow-card-hover">
                        <div className="flex items-start gap-3">
                          <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px] bg-surface-subtle text-primary"><Icon size={16} /></span>
                          <div className="min-w-0">
                            <p className="truncate text-sm font-semibold text-primary">{a.title}</p>
                            <p className="mt-0.5 line-clamp-2 text-xs text-secondary">{a.description || `${a.kind[0].toUpperCase()}${a.kind.slice(1)} by ${a.agent_name || a.creator_name || 'your workspace'}`}</p>
                          </div>
                        </div>
                        <div className="mt-3 flex flex-wrap items-center gap-1.5">
                          <Pill>{a.share_token ? <><Globe size={10} /> Shared</> : <><Lock size={10} /> Private</>}</Pill>
                          {a.agent_name && <Pill>{a.agent_name}</Pill>}
                          <span className="ml-auto flex items-center gap-1 text-[11px] text-secondary">
                            {new Date(a.created_at).toLocaleDateString()} <ExternalLink size={11} />
                          </span>
                        </div>
                      </Card>
                    </Link>
                  );
                })}
              </div>
            )}
          </>
        )}
      </PageContainer>
      <HowItWorksModal open={how.open} onClose={how.close} title="How artifacts work" subtitle="Pages, reports, and charts your agents make." steps={STEPS} />
    </DashboardLayout>
  );
}
