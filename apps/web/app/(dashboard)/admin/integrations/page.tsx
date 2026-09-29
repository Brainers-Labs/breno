'use client';

import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import Link from 'next/link';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Loader2, Plug, RefreshCw, Search, Unplug } from 'lucide-react';
import { McpServers, SignInConnection } from '@/components/integrations/mcp-servers';
import { ConnectionSync, SyncInfo } from '@/components/integrations/connection-sync';

// Integrations run on self-hosted Nango (ADR-015): Nango's Connect window
// handles the OAuth or API-key flow and keeps the tokens; Breno records which
// workspace owns each connection and acts through it under governance.

interface Connection {
  id: string;
  integration: string;
  provider: string;
  name: string;
  state: string;
  connection_id: string;
  connected_by?: string;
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

interface Envelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
}

const live = (c: Connection) => c.state !== 'Disconnected';

function when(iso: string): string {
  return new Date(iso).toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' });
}

export default function IntegrationsPage() {
  const [items, setItems] = useState<Integration[]>([]);
  const [canManage, setCanManage] = useState(false);
  const [loading, setLoading] = useState(true);
  const [unavailable, setUnavailable] = useState<string | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [query, setQuery] = useState('');
  const [message, setMessage] = useState<{ text: string; ok: boolean } | null>(null);
  const poll = useRef<ReturnType<typeof setInterval> | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await fetch('/api/integrations');
      const json: Envelope<{ integrations: Integration[]; can_manage: boolean }> = await res.json();
      if (res.status === 503) {
        setUnavailable(json.error?.message || 'Connections are not configured on this server.');
        return;
      }
      if (!res.ok || !json.success) throw new Error(json.error?.message);
      setUnavailable(null);
      setItems(json.data?.integrations || []);
      setCanManage(!!json.data?.can_manage);
    } catch (e) {
      setMessage({ text: (e as Error).message || 'Could not load integrations.', ok: false });
    } finally {
      setLoading(false);
    }
  }, []);

  // sync records what changed in Nango (a new connection, a removed one).
  const sync = useCallback(
    async (quiet = false) => {
      const before = new Set(items.flatMap((i) => i.connections.filter(live).map((c) => c.id)));
      try {
        const res = await fetch('/api/integrations/sync', { method: 'POST' });
        const json: Envelope<Connection[]> = await res.json();
        if (!res.ok || !json.success) throw new Error(json.error?.message);
        const added = (json.data || []).filter((c) => live(c) && !before.has(c.id));
        if (added.length) setMessage({ text: `Connected: ${added.map((c) => c.name).join(', ')}`, ok: true });
        else if (!quiet) setMessage({ text: 'Connections are up to date.', ok: true });
      } catch (e) {
        setMessage({ text: (e as Error).message || 'Could not refresh connections.', ok: false });
      }
      await load();
    },
    [items, load]
  );

  useEffect(() => {
    load();
    return () => {
      if (poll.current) clearInterval(poll.current);
    };
  }, [load]);

  const connect = async (key: string) => {
    setMessage(null);
    setBusy(key);
    // Open the window inside the click so popup blockers allow it.
    const popup = window.open('', 'breno-connect', 'width=520,height=720');
    try {
      const res = await fetch(`/api/integrations/${encodeURIComponent(key)}/connect`, { method: 'POST' });
      const json: Envelope<{ connect_link: string }> = await res.json();
      if (!res.ok || !json.success || !json.data?.connect_link) throw new Error(json.error?.message || 'Could not start connecting.');
      if (!popup) {
        setMessage({ text: 'Allow pop-ups for Breno to connect, then try again.', ok: false });
        setBusy(null);
        return;
      }
      popup.location.href = json.data.connect_link;
      if (poll.current) clearInterval(poll.current);
      poll.current = setInterval(() => {
        if (popup.closed) {
          if (poll.current) clearInterval(poll.current);
          setBusy(null);
          sync(true);
        }
      }, 800);
    } catch (e) {
      popup?.close();
      setMessage({ text: (e as Error).message, ok: false });
      setBusy(null);
    }
  };

  const disconnect = async (c: Connection) => {
    setBusy(c.id);
    try {
      const res = await fetch(`/api/integrations/connections/${c.id}`, { method: 'DELETE' });
      const json: Envelope<unknown> = await res.json();
      setMessage(res.ok ? { text: `Disconnected ${c.name}. Its stored tokens were removed.`, ok: true } : { text: json.error?.message || 'Could not disconnect.', ok: false });
      await load();
    } finally {
      setBusy(null);
    }
  };

  // Live connections an MCP server can sign in with.
  const signIns = useMemo<SignInConnection[]>(
    () =>
      items.flatMap((i) =>
        i.connections.filter(live).map((c) => ({ id: c.id, label: `${i.display_name} · connected ${when(c.created_at)}` }))
      ),
    [items]
  );
  const onMcpMessage = useCallback((text: string, ok: boolean) => setMessage({ text, ok }), []);

  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    const filtered = q ? items.filter((i) => `${i.display_name} ${i.provider}`.toLowerCase().includes(q)) : items;
    // Connected first, then alphabetical.
    return [...filtered].sort(
      (a, b) =>
        Number(b.connections.some(live)) - Number(a.connections.some(live)) || a.display_name.localeCompare(b.display_name)
    );
  }, [items, query]);

  return (
    <DashboardLayout title="Integrations">
      <div className="space-y-6 max-w-4xl mx-auto font-sans text-slate-700 dark:text-slate-300 pb-16">
        <div className="flex items-center justify-between gap-4 flex-wrap pb-4 border-b border-slate-200 dark:border-slate-800">
          <div>
            <h1 className="text-2xl font-bold tracking-tight text-slate-900 dark:text-slate-100 flex items-center gap-2.5">
              <Plug className="text-brand-emerald dark:text-brand-mint" size={26} />
              Integrations
            </h1>
            <p className="text-sm text-slate-500 dark:text-slate-400 mt-1">
              Connect the tools this workspace works in. Anything Breno or an agent does in them goes through Approvals first.
            </p>
          </div>
          {!unavailable && (
            <button
              // Recording changes from Nango is a write; others just reload.
              onClick={() => (canManage ? sync() : load())}
              className="p-2 rounded-xl border border-slate-200 dark:border-slate-800"
              aria-label="Refresh"
              title="Refresh"
            >
              <RefreshCw size={16} className={loading ? 'animate-spin' : ''} />
            </button>
          )}
        </div>

        {message && (
          <div
            role="status"
            className={`p-3 rounded-2xl text-sm border ${
              message.ok
                ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                : 'border-rose-500/30 bg-rose-500/10 text-rose-700 dark:text-rose-300'
            }`}
          >
            {message.text}
          </div>
        )}

        {unavailable ? (
          <div className="py-16 text-center space-y-1">
            <p className="text-sm font-semibold text-slate-900 dark:text-slate-100">Integrations aren&apos;t available yet</p>
            <p className="text-xs text-slate-500">{unavailable} An operator needs to set NANGO_SERVER_URL and NANGO_SECRET_KEY.</p>
          </div>
        ) : loading && items.length === 0 ? (
          <div className="py-16 flex justify-center">
            <Loader2 className="animate-spin text-brand-emerald" />
          </div>
        ) : items.length === 0 ? (
          <div className="py-16 text-center space-y-1">
            <p className="text-sm font-semibold text-slate-900 dark:text-slate-100">No integrations set up</p>
            <p className="text-xs text-slate-500">An operator adds integrations (and their OAuth apps) in Nango; they appear here to connect.</p>
          </div>
        ) : (
          <>
            {items.length > 8 && (
              <label className="flex items-center gap-2 px-3 py-2 rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950">
                <Search size={14} className="text-slate-400" />
                <input
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="Search integrations"
                  className="flex-1 text-sm bg-transparent focus:outline-none"
                />
              </label>
            )}
            <ul className="divide-y divide-slate-200 dark:divide-slate-800 border border-slate-200 dark:border-slate-800 rounded-2xl bg-white dark:bg-slate-900/40">
              {shown.map((i) => {
                const conns = i.connections.filter(live);
                return (
                  <li key={i.unique_key} className="p-4 space-y-3">
                    <div className="flex items-center justify-between gap-3 flex-wrap">
                      <div className="flex items-center gap-3 min-w-0">
                        {i.logo ? (
                          // eslint-disable-next-line @next/next/no-img-element
                          <img src={i.logo} alt="" className="w-8 h-8 rounded-lg object-contain bg-white p-1 border border-slate-200 dark:border-slate-700" />
                        ) : (
                          <Plug size={20} className="text-slate-400" />
                        )}
                        <div className="min-w-0">
                          <p className="text-sm font-semibold text-slate-900 dark:text-slate-100 truncate">{i.display_name}</p>
                          <p className="text-xs text-slate-500">
                            {conns.length ? `${conns.length} connected account${conns.length === 1 ? '' : 's'}` : 'Not connected'}
                          </p>
                        </div>
                      </div>
                      {canManage && (
                        <button
                          onClick={() => connect(i.unique_key)}
                          disabled={busy !== null}
                          className={`px-4 py-2 rounded-xl text-xs font-semibold flex items-center gap-1.5 disabled:opacity-50 ${
                            conns.length
                              ? 'border border-slate-200 dark:border-slate-700 text-slate-700 dark:text-slate-300'
                              : 'bg-brand-emerald hover:bg-brand-emerald-hover text-white'
                          }`}
                        >
                          {busy === i.unique_key && <Loader2 size={12} className="animate-spin" />}
                          {busy === i.unique_key ? 'Waiting for the window…' : conns.length ? 'Add account' : 'Connect'}
                        </button>
                      )}
                    </div>
                    {conns.length > 0 && (
                      <ul className="pl-11 space-y-2">
                        {conns.map((c) => (
                          <li key={c.id} className="space-y-1.5">
                            <div className="flex items-center justify-between gap-3 text-xs">
                              <span className="flex items-center gap-2">
                                <span className={`w-1.5 h-1.5 rounded-full ${c.state === 'Expired' ? 'bg-amber-500' : 'bg-brand-mint'}`} aria-hidden />
                                {c.state === 'Expired' ? 'Needs reconnecting (its sign-in expired)' : `Connected · since ${when(c.created_at)}`}
                              </span>
                              {canManage && (
                                <button
                                  onClick={() => disconnect(c)}
                                  disabled={busy !== null}
                                  className="flex items-center gap-1 text-rose-600 dark:text-rose-400 font-semibold disabled:opacity-50"
                                >
                                  {busy === c.id ? <Loader2 size={12} className="animate-spin" /> : <Unplug size={12} />} Disconnect
                                </button>
                              )}
                            </div>
                            <ConnectionSync
                              key={`${c.id}-${c.sync?.policy}-${JSON.stringify(c.sync?.config)}`}
                              connectionId={c.id}
                              sync={c.sync}
                              canManage={canManage}
                              onMessage={(text, ok) => {
                                setMessage({ text, ok });
                                load();
                              }}
                            />
                          </li>
                        ))}
                      </ul>
                    )}
                  </li>
                );
              })}
            </ul>
            {!canManage && <p className="text-xs text-slate-500">Workspace owners and admins can connect and disconnect integrations.</p>}
          </>
        )}

        <div className="pt-4 border-t border-slate-200 dark:border-slate-800">
          <McpServers connections={signIns} onMessage={onMcpMessage} />
        </div>

        <p className="text-xs text-slate-500">
          Sources Breno reads and indexes on a schedule are managed under{' '}
          <Link href="/admin/connectors" className="font-semibold text-brand-emerald dark:text-brand-mint">
            Sync sources
          </Link>
          .
        </p>
      </div>
    </DashboardLayout>
  );
}
