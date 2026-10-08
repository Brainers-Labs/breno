'use client';

import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import React, { Suspense, useCallback, useEffect, useRef, useState } from 'react';
import { ChevronRight, History, KeyRound, Link2, Plus, Search, Unplug } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, Chip, EmptyCard, IconBubble, Modal, Notice, PageContainer, PageHeader, PillTabs, Select, SkeletonRows, inputClass,
} from '@/components/page/primitives';
import { Logo, LogoBanner, Provider, ProviderRow, RequestIntegrationModal, ingestKindsText } from '@/components/integrations/catalog';
import { ConnectionSync, SyncInfo } from '@/components/integrations/connection-sync';
import { ActivityDrawer, ActivitySource, SyncStatus, needsReconnect } from '@/components/integrations/sync-activity';
import { cn } from '@/lib/utils';

// MCP tool servers and business brains feed agents, which the MVP hides; their
// components stay in components/integrations for when agents return.
type Tab = 'browse' | 'installed';

interface Connection {
  id: string;
  integration: string;
  provider: string;
  name: string;
  state: string;
  created_at: string;
  sync?: SyncInfo;
}
interface Integration {
  unique_key: string;
  provider: string;
  display_name: string;
  logo?: string;
  connections: Connection[];
}

const CHIPS = ['All', 'CRM', 'Communication', 'Development', 'Email', 'Finance', 'Marketing', 'Productivity', 'Analytics'];
const MORE = ['Support', 'HR', 'E-commerce', 'Design', 'Legal', 'Security', 'Other'];
const PAGE = 60;

interface CatalogPage {
  providers: Provider[];
  total: number;
  total_all: number;
  ingests_all: number;
  next_offset: number | null;
  nango_configured: boolean;
  can_manage: boolean;
}

function catalogUrl(params: Record<string, string | number | undefined>) {
  const q = new URLSearchParams();
  Object.entries(params).forEach(([k, v]) => {
    if (v !== undefined && v !== '' && v !== 'All' && v !== 'all') q.set(k, String(v));
  });
  return `/api/integrations/providers?${q.toString()}`;
}

const nangoLogo = (provider: string) => `https://app.nango.dev/images/template-logos/${provider}.svg`;

function IntegrationsInner() {
  const params = useSearchParams();
  const initialTab = (params?.get('tab') as Tab) || 'browse';
  const [tab, setTab] = useState<Tab>(initialTab === 'installed' ? 'installed' : 'browse');
  const [providers, setProviders] = useState<Provider[] | null>(null);
  const [popularList, setPopularList] = useState<Provider[]>([]);
  const [total, setTotal] = useState(0);
  const [totalAll, setTotalAll] = useState(0);
  const [ingestsAll, setIngestsAll] = useState(0);
  const [nextOffset, setNextOffset] = useState<number | null>(null);
  const [loadingMore, setLoadingMore] = useState(false);
  const [nangoReady, setNangoReady] = useState(true);
  const [canManage, setCanManage] = useState(false);
  const [integrations, setIntegrations] = useState<Integration[]>([]);
  const [category, setCategory] = useState('All');
  const [status, setStatus] = useState('all');
  const [ingestsOnly, setIngestsOnly] = useState(false);
  const [q, setQ] = useState('');
  const [term, setTerm] = useState('');
  const [open, setOpen] = useState<Provider | null>(null);
  const [request, setRequest] = useState<{ name: string; key: string } | null>(null);
  const [requestOpen, setRequestOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ kind: 'error' | 'success'; text: string } | null>(null);
  const [activity, setActivity] = useState<ActivitySource | null>(null);
  const closeActivity = useCallback(() => setActivity(null), []);
  const seq = useRef(0);

  // Search as you type, without a request per keystroke.
  useEffect(() => {
    const t = setTimeout(() => setTerm(q.trim()), 250);
    return () => clearTimeout(t);
  }, [q]);

  const filters = { q: term, category, status, ingests: ingestsOnly ? 'true' : undefined };
  const filterKey = JSON.stringify(filters);

  // The catalog is searched, filtered and paged on the server; a newer
  // request always wins over a slower older one.
  const loadPage = useCallback(async (offset: number) => {
    const mine = ++seq.current;
    const res = await fetch(catalogUrl({ ...JSON.parse(filterKey), limit: PAGE, offset }));
    const d: { data?: CatalogPage } = await res.json().catch(() => ({}));
    if (mine !== seq.current) return;
    const pg = d.data;
    setProviders((prev) => (offset === 0 ? pg?.providers ?? [] : [...(prev ?? []), ...(pg?.providers ?? [])]));
    setTotal(pg?.total ?? 0);
    setTotalAll(pg?.total_all ?? 0);
    setIngestsAll(pg?.ingests_all ?? 0);
    setNextOffset(pg?.next_offset ?? null);
    setNangoReady(!!pg?.nango_configured);
    setCanManage(!!pg?.can_manage);
  }, [filterKey]);

  useEffect(() => {
    loadPage(0).catch(() => setProviders([]));
  }, [loadPage]);

  const loadMore = async () => {
    if (nextOffset === null) return;
    setLoadingMore(true);
    await loadPage(nextOffset).catch(() => {});
    setLoadingMore(false);
  };

  const loadConnections = useCallback(() => {
    fetch(catalogUrl({ popular: 'true', limit: 60 }))
      .then((r) => r.json())
      .then((d) => setPopularList(d.data?.providers ?? []))
      .catch(() => {});
    fetch('/api/integrations')
      .then((r) => r.json())
      .then((d) => setIntegrations(d.data?.integrations ?? []))
      .catch(() => {});
  }, []);
  useEffect(loadConnections, [loadConnections]);

  const load = useCallback(() => {
    loadConnections();
    loadPage(0).catch(() => {});
  }, [loadConnections, loadPage]);

  const unfiltered = !term && category === 'All' && status === 'all' && !ingestsOnly;
  const popular = unfiltered ? popularList : [];
  const bannerPool = popularList.length > 0 ? popularList : providers ?? [];

  const connections = integrations.flatMap((i) => i.connections.filter((c) => c.state !== 'Disconnected').map((c) => ({ ...c, display: i.display_name, logo: i.logo })));

  // Runs Nango's Connect UI in a popup; when it closes, Breno records the
  // result (a new connection, or the same one re-authorized).
  const runConnectUI = async (start: () => Promise<Response>, done: () => void) => {
    setBusy(true);
    setMsg(null);
    const popup = window.open('', 'breno-connect', 'width=520,height=720');
    try {
      const res = await start();
      const d = await res.json();
      if (!res.ok || !d.data?.connect_link) throw new Error(d.error?.message || 'Could not start connecting.');
      if (!popup) throw new Error('Allow pop-ups for Breno to connect, then try again.');
      popup.location.href = d.data.connect_link;
      const timer = setInterval(async () => {
        if (popup.closed) {
          clearInterval(timer);
          await fetch('/api/integrations/sync', { method: 'POST' });
          load();
          done();
          setBusy(false);
        }
      }, 800);
    } catch (e) {
      popup?.close();
      setMsg({ kind: 'error', text: (e as Error).message });
      setBusy(false);
    }
  };

  // Reconnect re-authorizes the SAME connection: its sync settings, history
  // and synced items stay attached to it.
  const reconnect = (id: string, name: string) =>
    runConnectUI(
      () => fetch(`/api/integrations/connections/${id}/reconnect`, { method: 'POST' }),
      () => setMsg({ kind: 'success', text: `${name}: if you signed in again, it's reconnected with its sync settings and items kept.` }),
    );

  const connect = async (p: Provider) => {
    if (!p.integration_key) return;
    await runConnectUI(() => fetch(`/api/integrations/${encodeURIComponent(p.integration_key!)}/connect`, { method: 'POST' }), () => setOpen(null));
  };

  const disconnect = async (id: string, name: string) => {
    setBusy(true);
    const res = await fetch(`/api/integrations/connections/${id}`, { method: 'DELETE' });
    const d = await res.json().catch(() => ({}));
    setBusy(false);
    setMsg(res.ok ? { kind: 'success', text: `Disconnected ${name}. Its stored tokens were removed.` } : { kind: 'error', text: d.error?.message || 'Could not disconnect.' });
    setOpen(null);
    load();
  };

  const filterBar = (
    <div className="mb-5 flex flex-wrap items-center gap-2">
      <Chip active={ingestsOnly} onClick={() => setIngestsOnly(!ingestsOnly)} count={ingestsAll || undefined}>
        <span aria-hidden className={ingestsOnly ? '' : 'text-intelligence-accent'}>✦</span> Brings knowledge in
      </Chip>
      {CHIPS.map((c) => (
        <Chip key={c} active={category === c} onClick={() => setCategory(c)}>{c}</Chip>
      ))}
      <Select className="w-36" ariaLabel="More categories" value={MORE.includes(category) ? category : ''} onChange={(v) => setCategory(v || 'All')}
        options={[{ value: '', label: CHIPS.includes(category) ? 'More' : category }, ...MORE.map((m) => ({ value: m, label: m }))]} />
      <Select className="w-40" ariaLabel="Status" value={status} onChange={setStatus}
        options={[{ value: 'all', label: 'All status' }, { value: 'connected', label: 'Connected' }, { value: 'available', label: 'Ready to connect' }, { value: 'setup_required', label: 'Needs setup' }]} />
    </div>
  );

  const requestCard = (
    <Card className="mt-6 px-5 py-5 text-center">
      <p className="text-sm text-secondary">Don’t see your tool here? <span className="font-semibold text-primary">We can connect to any tool that exists.</span></p>
      <button type="button" onClick={() => { setRequest(null); setRequestOpen(true); }}
        className="mt-3 inline-flex h-10 w-full items-center justify-center gap-1 rounded-full border border-hairline text-sm font-semibold text-primary hover:bg-surface-subtle">
        Request integration <ChevronRight size={15} />
      </button>
    </Card>
  );

  return (
    <PageContainer width="wide">
      <PageHeader
        title="Sources"
        description="Connect the tools where your knowledge lives. Breno keeps it, with a record of where every piece came from."
        actions={
          <div className="relative w-[300px] max-w-full">
            <Search size={15} className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-secondary" />
            <input value={q} onChange={(e) => { setQ(e.target.value); if (tab !== 'browse' && tab !== 'installed') setTab('browse'); }}
              placeholder={`Search ${(totalAll || total).toLocaleString()} sources…`} aria-label="Search sources" className={cn(inputClass, 'h-11 rounded-[12px] pl-9')} />
          </div>
        }
      />
      <PillTabs className="mb-5" value={tab} onChange={setTab}
        items={[{ value: 'browse', label: 'Browse' }, { value: 'installed', label: 'Connected' }]} />
      {msg && <Notice kind={msg.kind} className="mb-4">{msg.text}</Notice>}
      {!nangoReady && tab === 'browse' && (
        <Notice kind="info" className="mb-4">This server’s connection service (Nango) isn’t configured yet, so apps can be browsed and requested but not connected.</Notice>
      )}

      {tab === 'browse' && (
        <>
          {filterBar}
          <LogoBanner providers={bannerPool} />
          {providers === null ? (
            <SkeletonRows rows={4} />
          ) : providers.length === 0 ? (
            <EmptyCard icon={<Search size={17} />} title="No sources found"
              description={term ? `Nothing matches “${term}”. Try a shorter word, or clear the search to see every app.` : 'Nothing matches these filters.'}
              actions={<Button variant="secondary" onClick={() => { setQ(''); setCategory('All'); setStatus('all'); setIngestsOnly(false); }}>Clear filters</Button>} />
          ) : (
            <>
              {popular.length > 0 && (
                <>
                  <h2 className="mb-1 text-sm font-semibold text-primary">Popular</h2>
                  <div className="mb-6 grid grid-cols-1 gap-x-6 md:grid-cols-2">
                    {popular.map((p) => <ProviderRow key={p.key} p={p} onOpen={() => setOpen(p)} />)}
                  </div>
                  <h2 className="mb-1 text-sm font-semibold text-primary">All apps</h2>
                </>
              )}
              <div className="grid grid-cols-1 gap-x-6 md:grid-cols-2">
                {providers.map((p) => <ProviderRow key={p.key} p={p} onOpen={() => setOpen(p)} />)}
              </div>
              <div className="mt-4 flex flex-col items-center gap-2">
                <p className="text-xs text-secondary" aria-live="polite">Showing {providers.length.toLocaleString()} of {total.toLocaleString()}</p>
                {nextOffset !== null && (
                  <button type="button" onClick={loadMore} disabled={loadingMore}
                    className="inline-flex h-10 items-center justify-center gap-1 rounded-full border border-hairline px-6 text-sm font-semibold text-primary hover:bg-surface-subtle disabled:opacity-50">
                    {loadingMore ? 'Loading…' : 'Load more'}
                  </button>
                )}
              </div>
            </>
          )}
          {requestCard}
        </>
      )}

      {tab === 'installed' && (
        <>
          <LogoBanner providers={bannerPool} />
          {connections.length === 0 ? (
            <EmptyCard icon={<Link2 size={17} />} title="No connected sources yet"
              description="Nothing is connected to this workspace. Open Browse, pick an app, and connect the account whose knowledge Breno should keep."
              actions={<Button variant="secondary" onClick={() => setTab('browse')}>Browse sources</Button>} />
          ) : (
            <div className="space-y-3">
              {connections.map((c) => (
                <Card key={c.id} className="p-4">
                  <div className="flex flex-wrap items-center gap-3">
                    <Logo p={{ name: c.display, logo_url: c.logo || nangoLogo(c.provider) }} />
                    <div className="min-w-0 flex-1">
                      <p className="flex flex-wrap items-center gap-2 text-sm font-semibold text-primary">
                        {c.display}
                        <SyncStatus state={c.state} />
                      </p>
                      <p className="text-xs text-secondary">{needsReconnect(c.state) ? 'Its sign-in expired or was revoked. Reconnect to keep syncing — settings and synced items are kept.' : `Connected since ${new Date(c.created_at).toLocaleDateString()}`}</p>
                    </div>
                    <Button size="sm" variant="ghost" icon={<History size={12} />} onClick={() => setActivity({ kind: 'nango', id: c.id, name: c.display })}>View activity</Button>
                    {canManage && needsReconnect(c.state) && (
                      <Button size="sm" icon={<KeyRound size={12} />} loading={busy} onClick={() => reconnect(c.id, c.display)}>Reconnect</Button>
                    )}
                    {canManage && <Button size="sm" variant="secondary" icon={<Unplug size={12} />} loading={busy} onClick={() => disconnect(c.id, c.display)}>Disconnect</Button>}
                  </div>
                  <div className="mt-3 border-t border-hairline pt-3">
                    <ConnectionSync key={`${c.id}-${c.sync?.policy}`} connectionId={c.id} sync={c.sync} canManage={canManage} onMessage={(text, ok) => setMsg({ kind: ok ? "success" : "error", text })} />
                  </div>
                </Card>
              ))}
            </div>
          )}
          <Card className="mt-4 flex flex-wrap items-center gap-3 p-4">
            <IconBubble><Link2 size={15} /></IconBubble>
            <div className="min-w-0 flex-1">
              <p className="text-sm font-semibold text-primary">Knowledge sync sources</p>
              <p className="text-xs text-secondary">Native connectors that keep documents from Drive, Notion, Confluence and more in your knowledge.</p>
            </div>
            <Link href="/integrations/sources" className="text-[13px] font-semibold text-primary hover:underline">Manage sources ›</Link>
          </Card>
        </>
      )}

      <Modal open={!!open} onClose={() => setOpen(null)} title={open?.name} width="max-w-[520px]"
        footer={
          open && (open.status === 'connected' ? (
            canManage && open.connection_id ? <Button variant="secondary" icon={<Unplug size={13} />} loading={busy} onClick={() => disconnect(open.connection_id!, open.name)}>Disconnect</Button> : null
          ) : open.status === 'available' ? (
            canManage ? <Button icon={<Plus size={14} />} loading={busy} onClick={() => connect(open)}>Connect {open.name}</Button> : <span className="text-xs text-secondary">Ask a workspace owner or admin to connect it.</span>
          ) : (
            <Button onClick={() => { setRequest({ name: open.name, key: open.key }); setRequestOpen(true); setOpen(null); }}>Request this integration</Button>
          ))
        }>
        {open && (
          <div className="flex items-start gap-4">
            <Logo p={open} size={56} />
            <div className="space-y-2 text-sm">
              <p className="text-primary">{open.description}</p>
              <p className="text-xs text-secondary">
                {open.category} · {open.auth_mode === 'OAUTH2' ? 'Sign in with OAuth' : open.auth_mode === 'API_KEY' ? 'Connect with an API key' : open.auth_mode || 'Connection'}
              </p>
              <p className="flex items-start gap-1.5 text-xs text-primary">
                <span aria-hidden className={open.ingests ? 'text-intelligence-accent' : 'text-secondary'}>{open.ingests ? '✦' : '○'}</span>
                <span>
                  {open.ingests
                    ? `Brings knowledge into Breno: its ${ingestKindsText(open.ingest_kinds)} are synced into your knowledge, with a record of where each came from.`
                    : 'Connects, but doesn’t bring knowledge into Breno yet.'}
                </span>
              </p>
              <p className="text-xs text-secondary">
                {open.status === 'connected'
                  ? '✓ Connected to this workspace. Sync settings and status are on the Connected tab.'
                  : open.status === 'available'
                    ? 'Ready to connect. You’ll sign in to the app in a secure window; Breno never sees your password.'
                    : 'Not set up on this server yet. Request it and we’ll add it — usually within a few days.'}
              </p>
            </div>
          </div>
        )}
      </Modal>
      <ActivityDrawer source={activity} onClose={closeActivity} />
      <RequestIntegrationModal open={requestOpen} onClose={() => setRequestOpen(false)} initial={request ?? undefined} />
    </PageContainer>
  );
}

export default function IntegrationsPage() {
  return (
    <DashboardLayout title="Sources" bare>
      <Suspense fallback={<PageContainer><SkeletonRows rows={4} /></PageContainer>}>
        <IntegrationsInner />
      </Suspense>
    </DashboardLayout>
  );
}
