'use client';

import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import React, { Suspense, useCallback, useEffect, useMemo, useState } from 'react';
import { ChevronRight, Link2, Plus, Search, Unplug } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, Chip, EmptyCard, IconBubble, Modal, Notice, PageContainer, PageHeader, PillTabs, Select, SkeletonRows, inputClass,
} from '@/components/page/primitives';
import { Logo, LogoBanner, Provider, ProviderRow, RequestIntegrationModal } from '@/components/integrations/catalog';
import { BusinessBrains } from '@/components/integrations/business-brain';
import { McpServers, SignInConnection } from '@/components/integrations/mcp-servers';
import { ConnectionSync, SyncInfo } from '@/components/integrations/connection-sync';
import { cn } from '@/lib/utils';

type Tab = 'browse' | 'installed' | 'mcps' | 'brain';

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

function IntegrationsInner() {
  const params = useSearchParams();
  const initialTab = (params?.get('tab') as Tab) || 'browse';
  const [tab, setTab] = useState<Tab>(['browse', 'installed', 'mcps', 'brain'].includes(initialTab) ? initialTab : 'browse');
  const [providers, setProviders] = useState<Provider[] | null>(null);
  const [nangoReady, setNangoReady] = useState(true);
  const [canManage, setCanManage] = useState(false);
  const [integrations, setIntegrations] = useState<Integration[]>([]);
  const [category, setCategory] = useState('All');
  const [status, setStatus] = useState('all');
  const [q, setQ] = useState('');
  const [open, setOpen] = useState<Provider | null>(null);
  const [request, setRequest] = useState<{ name: string; key: string } | null>(null);
  const [requestOpen, setRequestOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState<{ kind: 'error' | 'success'; text: string } | null>(null);

  const load = useCallback(() => {
    fetch('/api/integrations/providers')
      .then((r) => r.json())
      .then((d) => {
        setProviders(d.data?.providers ?? []);
        setNangoReady(!!d.data?.nango_configured);
        setCanManage(!!d.data?.can_manage);
      })
      .catch(() => setProviders([]));
    fetch('/api/integrations')
      .then((r) => r.json())
      .then((d) => setIntegrations(d.data?.integrations ?? []))
      .catch(() => {});
  }, []);
  useEffect(load, [load]);

  const total = providers?.length ?? 0;
  const filtered = useMemo(() => {
    const term = q.trim().toLowerCase();
    return (providers ?? []).filter(
      (p) =>
        (category === 'All' || p.category === category) &&
        (status === 'all' || p.status === status) &&
        (!term || p.name.toLowerCase().includes(term) || p.key.includes(term) || p.category.toLowerCase().includes(term)),
    );
  }, [providers, category, status, q]);
  const popular = filtered.filter((p) => p.popular);
  const bannerPool = useMemo(() => {
    const src = filtered.length >= 12 ? filtered : providers ?? [];
    return [...src.filter((p) => p.popular), ...src.filter((p) => !p.popular)];
  }, [filtered, providers]);

  const connections = integrations.flatMap((i) => i.connections.filter((c) => c.state !== 'Disconnected').map((c) => ({ ...c, display: i.display_name, logo: i.logo })));
  const signIns: SignInConnection[] = connections.map((c) => ({ id: c.id, label: `${c.display} · connected ${new Date(c.created_at).toLocaleDateString()}` }));

  const connect = async (p: Provider) => {
    if (!p.integration_key) return;
    setBusy(true);
    setMsg(null);
    const popup = window.open('', 'breno-connect', 'width=520,height=720');
    try {
      const res = await fetch(`/api/integrations/${encodeURIComponent(p.integration_key)}/connect`, { method: 'POST' });
      const d = await res.json();
      if (!res.ok || !d.data?.connect_link) throw new Error(d.error?.message || 'Could not start connecting.');
      if (!popup) throw new Error('Allow pop-ups for Breno to connect, then try again.');
      popup.location.href = d.data.connect_link;
      const timer = setInterval(async () => {
        if (popup.closed) {
          clearInterval(timer);
          await fetch('/api/integrations/sync', { method: 'POST' });
          load();
          setOpen(null);
          setBusy(false);
        }
      }, 800);
    } catch (e) {
      popup?.close();
      setMsg({ kind: 'error', text: (e as Error).message });
      setBusy(false);
    }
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

  const filters = (
    <div className="mb-5 flex flex-wrap items-center gap-2">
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
        title="Integrations"
        description="Connect apps your agents can read from or act in."
        actions={
          <div className="relative w-[300px] max-w-full">
            <Search size={15} className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-secondary" />
            <input value={q} onChange={(e) => { setQ(e.target.value); if (tab !== 'browse' && tab !== 'installed') setTab('browse'); }}
              placeholder={`Search ${total.toLocaleString()} integrations…`} aria-label="Search integrations" className={cn(inputClass, 'h-11 rounded-[12px] pl-9')} />
          </div>
        }
      />
      <PillTabs className="mb-5" value={tab} onChange={setTab}
        items={[{ value: 'browse', label: 'Browse' }, { value: 'installed', label: 'Installed' }, { value: 'mcps', label: 'MCPs' }, { value: 'brain', label: 'Business brain' }]} />
      {msg && <Notice kind={msg.kind} className="mb-4">{msg.text}</Notice>}
      {!nangoReady && tab === 'browse' && (
        <Notice kind="info" className="mb-4">This server’s connection service (Nango) isn’t configured yet, so apps can be browsed and requested but not connected.</Notice>
      )}

      {tab === 'browse' && (
        <>
          {filters}
          <LogoBanner providers={bannerPool} />
          {providers === null ? (
            <SkeletonRows rows={4} />
          ) : filtered.length === 0 ? (
            <EmptyCard icon={<Search size={17} />} title="No integrations found"
              description={`Nothing matches “${q}”. Try a shorter word, or clear the search to see every app.`}
              actions={<Button variant="secondary" onClick={() => { setQ(''); setCategory('All'); setStatus('all'); }}>Clear search</Button>} />
          ) : (
            <>
              {popular.length > 0 && !q && (
                <>
                  <h2 className="mb-1 text-sm font-semibold text-primary">Popular</h2>
                  <div className="mb-6 grid grid-cols-1 gap-x-6 md:grid-cols-2">
                    {popular.map((p) => <ProviderRow key={p.key} p={p} onOpen={() => setOpen(p)} />)}
                  </div>
                  <h2 className="mb-1 text-sm font-semibold text-primary">All apps</h2>
                </>
              )}
              <div className="grid grid-cols-1 gap-x-6 md:grid-cols-2">
                {filtered.slice(0, 400).map((p) => <ProviderRow key={p.key} p={p} onOpen={() => setOpen(p)} />)}
              </div>
              {filtered.length > 400 && <p className="mt-4 text-center text-xs text-secondary">Showing 400 of {filtered.length}. Search or pick a category to narrow it down.</p>}
            </>
          )}
          {requestCard}
        </>
      )}

      {tab === 'installed' && (
        <>
          {filters}
          <LogoBanner providers={bannerPool} />
          {connections.length === 0 ? (
            <EmptyCard icon={<Link2 size={17} />} title="No connected apps yet"
              description="Nothing is connected to this workspace. Open Browse, pick an app, and connect the account your agents should use."
              actions={<Button variant="secondary" onClick={() => setTab('browse')}>Browse integrations</Button>} />
          ) : (
            <div className="space-y-3">
              {connections.map((c) => (
                <Card key={c.id} className="p-4">
                  <div className="flex flex-wrap items-center gap-3">
                    <Logo p={{ name: c.display, logo_url: c.logo || (providers ?? []).find((p) => p.key === c.provider)?.logo_url || '' }} />
                    <div className="min-w-0 flex-1">
                      <p className="text-sm font-semibold text-primary">{c.display}</p>
                      <p className="text-xs text-secondary">{c.state === 'Expired' ? 'Needs reconnecting — its sign-in expired' : `Connected since ${new Date(c.created_at).toLocaleDateString()}`}</p>
                    </div>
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

      {tab === 'mcps' && (
        <>
          <div className="flex flex-wrap items-start justify-between gap-3 border-b border-hairline pb-3">
            <div>
              <p className="text-[15px] font-semibold text-primary">Your MCPs</p>
              <p className="text-xs text-secondary">Connect a tool from its secure website, then choose which agents can use it.</p>
            </div>
          </div>
          <div className="mt-3">
            <McpServers connections={signIns} onMessage={(text, ok) => setMsg({ kind: ok ? 'success' : 'error', text })} />
          </div>
          {requestCard}
        </>
      )}

      {tab === 'brain' && (
        <>
          <BusinessBrains canManage={canManage} />
          {requestCard}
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
              <p className="text-xs text-secondary">
                {open.status === 'connected'
                  ? '✓ Connected to this workspace. Agents act through it under each agent’s approval policy.'
                  : open.status === 'available'
                    ? 'Ready to connect. You’ll sign in to the app in a secure window; Breno never sees your password.'
                    : 'Not set up on this server yet. Request it and we’ll add it — usually within a few days.'}
              </p>
            </div>
          </div>
        )}
      </Modal>
      <RequestIntegrationModal open={requestOpen} onClose={() => setRequestOpen(false)} initial={request ?? undefined} />
    </PageContainer>
  );
}

export default function IntegrationsPage() {
  return (
    <DashboardLayout title="Integrations" bare>
      <Suspense fallback={<PageContainer><SkeletonRows rows={4} /></PageContainer>}>
        <IntegrationsInner />
      </Suspense>
    </DashboardLayout>
  );
}
