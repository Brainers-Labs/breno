'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { AlertTriangle, ChevronDown, ChevronRight, Loader2, Plus, RefreshCw, Server, Trash2 } from 'lucide-react';

// Governed MCP gateway (ADR-017): remote MCP servers for tools beyond the
// core integrations. Discovered tools are never exposed automatically — an
// owner or admin reviews each one and enables it with a risk level; a tool
// the server changes afterwards is switched off until reviewed again.

type Risk = 'low' | 'medium' | 'high' | 'critical';

interface Tool {
  id: string;
  name: string;
  title?: string;
  description: string;
  input_schema: unknown;
  annotations: { readOnlyHint?: boolean; destructiveHint?: boolean; openWorldHint?: boolean } | null;
  enabled: boolean;
  risk: Risk;
  reviewed_at?: string;
  changed_since_review: boolean;
  removed_at?: string;
}

interface McpServer {
  id: string;
  name: string;
  slug: string;
  url: string;
  auth_mode: 'none' | 'nango';
  status: 'active' | 'error' | 'disabled';
  last_error?: string;
  server_info: { name?: string; title?: string; version?: string };
  tools_refreshed_at?: string;
  tools: Tool[];
}

export interface SignInConnection {
  id: string;
  label: string;
}

interface Envelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
}

const risks: Risk[] = ['low', 'medium', 'high', 'critical'];

const riskStyles: Record<Risk, string> = {
  low: 'border-slate-300 dark:border-slate-700 text-slate-600 dark:text-slate-400',
  medium: 'border-amber-500/40 text-amber-700 dark:text-amber-400',
  high: 'border-rose-500/40 text-rose-700 dark:text-rose-400',
  critical: 'border-rose-700/60 bg-rose-500/10 text-rose-800 dark:text-rose-300',
};

function ToolRow({
  tool,
  slug,
  canManage,
  onChanged,
}: {
  tool: Tool;
  slug: string;
  canManage: boolean;
  onChanged: (msg: string, ok: boolean) => void;
}) {
  const [open, setOpen] = useState(false);
  const [risk, setRisk] = useState<Risk>(tool.risk);
  const [busy, setBusy] = useState(false);
  const removed = !!tool.removed_at;

  const save = async (enabled: boolean) => {
    setBusy(true);
    try {
      const res = await fetch(`/api/integrations/mcp/tools/${tool.id}`, {
        method: 'PATCH',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ enabled, risk }),
      });
      const json: Envelope<Tool> = await res.json();
      onChanged(
        res.ok ? (enabled ? `Enabled ${tool.name} at ${risk} risk.` : `Turned off ${tool.name}.`) : json.error?.message || 'That did not save.',
        res.ok
      );
    } finally {
      setBusy(false);
    }
  };

  const hints = [
    tool.annotations?.readOnlyHint && 'read-only',
    tool.annotations?.destructiveHint && 'destructive',
    tool.annotations?.openWorldHint && 'reaches outside systems',
  ].filter(Boolean) as string[];

  return (
    <li className={`py-3 space-y-2 ${removed ? 'opacity-60' : ''}`}>
      <div className="flex items-start justify-between gap-3 flex-wrap">
        <button onClick={() => setOpen(!open)} className="flex items-start gap-2 text-left min-w-0 flex-1" aria-expanded={open}>
          {open ? <ChevronDown size={14} className="mt-0.5 shrink-0" /> : <ChevronRight size={14} className="mt-0.5 shrink-0" />}
          <span className="min-w-0">
            <span className="text-sm font-semibold text-slate-900 dark:text-slate-100 font-mono">{tool.name}</span>
            <span className="block text-xs text-slate-500 line-clamp-2">{tool.description || 'No description.'}</span>
          </span>
        </button>
        <div className="flex items-center gap-2 flex-wrap">
          {removed ? (
            <span className="text-[11px] font-semibold text-slate-500">No longer offered</span>
          ) : tool.enabled ? (
            <span className="inline-flex items-center gap-1.5 text-[11px] font-semibold text-emerald-700 dark:text-brand-mint">
              <span className="w-1.5 h-1.5 rounded-full bg-brand-mint" aria-hidden /> On
            </span>
          ) : tool.changed_since_review ? (
            <span className="inline-flex items-center gap-1 text-[11px] font-semibold text-amber-700 dark:text-amber-400">
              <AlertTriangle size={12} /> Changed since review
            </span>
          ) : (
            <span className="text-[11px] font-semibold text-slate-500">Off</span>
          )}
          {canManage && !removed ? (
            <>
              <select
                value={risk}
                onChange={(e) => setRisk(e.target.value as Risk)}
                aria-label={`Risk for ${tool.name}`}
                className="px-2 py-1 text-xs rounded-lg border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950"
              >
                {risks.map((r) => (
                  <option key={r} value={r}>
                    {r} risk
                  </option>
                ))}
              </select>
              {tool.enabled ? (
                <div className="flex gap-1">
                  {risk !== tool.risk && (
                    <button
                      onClick={() => save(true)}
                      disabled={busy}
                      className="px-3 py-1 rounded-lg text-xs font-semibold bg-brand-emerald hover:bg-brand-emerald-hover text-white disabled:opacity-50"
                    >
                      Save
                    </button>
                  )}
                  <button
                    onClick={() => save(false)}
                    disabled={busy}
                    className="px-3 py-1 rounded-lg text-xs font-semibold border border-slate-200 dark:border-slate-700 disabled:opacity-50"
                  >
                    Turn off
                  </button>
                </div>
              ) : (
                <button
                  onClick={() => save(true)}
                  disabled={busy}
                  className="px-3 py-1 rounded-lg text-xs font-semibold border border-brand-emerald/40 text-brand-emerald dark:text-brand-mint disabled:opacity-50"
                >
                  {busy ? <Loader2 size={12} className="animate-spin" /> : 'Review & enable'}
                </button>
              )}
            </>
          ) : (
            !removed && <span className={`px-2 py-0.5 rounded-full border text-[10px] font-bold uppercase ${riskStyles[tool.risk]}`}>{tool.risk} risk</span>
          )}
        </div>
      </div>
      {open && (
        <div className="ml-6 p-3 rounded-xl bg-slate-50 dark:bg-slate-950/40 border border-slate-200 dark:border-slate-800 space-y-2 text-xs">
          <p className="text-slate-500">
            Runs as <span className="font-mono">mcp:{slug}/{tool.name}</span> — every call goes through Approvals and is audited.
            {hints.length > 0 && <> The server describes it as {hints.join(', ')} (its own claim, not verified).</>}
          </p>
          <p className="whitespace-pre-wrap text-slate-700 dark:text-slate-300">{tool.description || 'No description.'}</p>
          <pre className="overflow-x-auto whitespace-pre text-[11px] text-slate-600 dark:text-slate-400">{JSON.stringify(tool.input_schema, null, 2)}</pre>
        </div>
      )}
    </li>
  );
}

function AddServerForm({ connections, onAdded }: { connections: SignInConnection[]; onAdded: (msg: string, ok: boolean) => void }) {
  const [name, setName] = useState('');
  const [url, setUrl] = useState('');
  const [signIn, setSignIn] = useState('none');
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    try {
      const body = signIn === 'none' ? { name, url, auth_mode: 'none' } : { name, url, auth_mode: 'nango', connector_id: signIn };
      const res = await fetch('/api/integrations/mcp/servers', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      const json: Envelope<McpServer> = await res.json();
      if (!res.ok || !json.data) {
        onAdded(json.error?.message || 'Could not add that server.', false);
        return;
      }
      setName('');
      setUrl('');
      setSignIn('none');
      const s = json.data;
      onAdded(
        s.status === 'error'
          ? `Saved ${s.name}, but it couldn't be reached: ${s.last_error}`
          : `Added ${s.name}: ${s.tools.length} tool${s.tools.length === 1 ? '' : 's'} found, all off until reviewed.`,
        s.status !== 'error'
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="p-4 rounded-2xl border border-dashed border-slate-300 dark:border-slate-700 space-y-3">
      <p className="text-xs font-semibold text-slate-700 dark:text-slate-300">Add an MCP server</p>
      <div className="grid gap-2 sm:grid-cols-[1fr_2fr]">
        <input
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Name, e.g. Linear"
          required
          maxLength={80}
          className="px-3 py-2 text-sm rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950"
        />
        <input
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          placeholder="https://mcp.example.com/mcp"
          required
          type="url"
          className="px-3 py-2 text-sm rounded-xl border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950"
        />
      </div>
      <div className="flex items-center gap-2 flex-wrap">
        <label className="text-xs text-slate-500" htmlFor="mcp-signin">
          Sign in with
        </label>
        <select
          id="mcp-signin"
          value={signIn}
          onChange={(e) => setSignIn(e.target.value)}
          className="px-2 py-1.5 text-xs rounded-lg border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950"
        >
          <option value="none">No sign-in (public server)</option>
          {connections.map((c) => (
            <option key={c.id} value={c.id}>
              {c.label}
            </option>
          ))}
        </select>
        <button
          type="submit"
          disabled={busy || !name.trim() || !url.trim()}
          className="ml-auto px-4 py-2 bg-brand-emerald hover:bg-brand-emerald-hover text-white rounded-xl text-xs font-semibold flex items-center gap-1.5 disabled:opacity-50"
        >
          {busy ? <Loader2 size={12} className="animate-spin" /> : <Plus size={12} />} Add and discover tools
        </button>
      </div>
    </form>
  );
}

export function McpServers({ connections, onMessage }: { connections: SignInConnection[]; onMessage: (msg: string, ok: boolean) => void }) {
  const [servers, setServers] = useState<McpServer[]>([]);
  const [canManage, setCanManage] = useState(false);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState<string | null>(null);
  const [confirmRemove, setConfirmRemove] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await fetch('/api/integrations/mcp');
      const json: Envelope<{ servers: McpServer[]; can_manage: boolean }> = await res.json();
      if (res.ok && json.data) {
        setServers(json.data.servers);
        setCanManage(json.data.can_manage);
      }
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const changed = useCallback(
    (msg: string, ok: boolean) => {
      onMessage(msg, ok);
      load();
    },
    [load, onMessage]
  );

  const refresh = async (s: McpServer) => {
    setBusy(s.id);
    try {
      const res = await fetch(`/api/integrations/mcp/servers/${s.id}/refresh`, { method: 'POST' });
      const json: Envelope<{ server: McpServer; changes: { added: string[]; changed: string[]; removed: string[] } | null }> = await res.json();
      const c = json.data?.changes;
      if (!res.ok || !c) {
        changed(json.data?.server?.last_error || json.error?.message || 'Could not reach the server.', false);
      } else if (c.changed.length) {
        changed(`${c.changed.join(', ')} changed since review and ${c.changed.length === 1 ? 'was' : 'were'} turned off. Review before enabling again.`, false);
      } else {
        changed(
          c.added.length || c.removed.length
            ? `Tools updated: ${c.added.length} new, ${c.removed.length} no longer offered.`
            : `${s.name}: no changes.`,
          true
        );
      }
    } finally {
      setBusy(null);
    }
  };

  const remove = async (s: McpServer) => {
    setBusy(s.id);
    try {
      const res = await fetch(`/api/integrations/mcp/servers/${s.id}`, { method: 'DELETE' });
      changed(res.ok ? `Removed ${s.name} and its tools.` : 'Could not remove it.', res.ok);
      setConfirmRemove(null);
    } finally {
      setBusy(null);
    }
  };

  return (
    <section className="space-y-4" aria-labelledby="mcp-heading">
      <div>
        <h2 id="mcp-heading" className="text-lg font-bold text-slate-900 dark:text-slate-100 flex items-center gap-2">
          <Server size={18} className="text-brand-emerald dark:text-brand-mint" /> MCP servers
        </h2>
        <p className="text-sm text-slate-500 dark:text-slate-400 mt-1">
          Tools from other apps&apos; MCP servers. Nothing is on by default: review each tool, then enable it with a risk level. Enabled tools can
          be granted to custom agents.
        </p>
      </div>

      {loading ? (
        <div className="py-6 flex justify-center">
          <Loader2 className="animate-spin text-brand-emerald" />
        </div>
      ) : (
        <>
          {servers.length === 0 && <p className="text-sm text-slate-500">No MCP servers yet.</p>}
          {servers.map((s) => {
            const on = s.tools.filter((t) => t.enabled).length;
            const current = s.tools.filter((t) => !t.removed_at);
            return (
              <article key={s.id} className="p-4 bg-white dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-2">
                <header className="flex items-start justify-between gap-3 flex-wrap">
                  <div className="min-w-0">
                    <p className="text-sm font-semibold text-slate-900 dark:text-slate-100">
                      {s.name}
                      {s.server_info?.version && <span className="ml-2 text-xs font-normal text-slate-500">v{s.server_info.version}</span>}
                    </p>
                    <p className="text-xs text-slate-500 break-all">
                      {s.url} · {s.auth_mode === 'nango' ? 'signs in with a connection' : 'no sign-in'} · {on} of {current.length} tools on
                    </p>
                    {s.status === 'error' && (
                      <p className="mt-1 text-xs text-rose-600 dark:text-rose-400 flex items-center gap-1">
                        <AlertTriangle size={12} /> {s.last_error}
                      </p>
                    )}
                  </div>
                  {canManage && (
                    <div className="flex items-center gap-2">
                      <button
                        onClick={() => refresh(s)}
                        disabled={busy !== null}
                        className="px-3 py-1.5 rounded-lg border border-slate-200 dark:border-slate-700 text-xs font-semibold flex items-center gap-1.5 disabled:opacity-50"
                      >
                        <RefreshCw size={12} className={busy === s.id ? 'animate-spin' : ''} /> Refresh tools
                      </button>
                      {confirmRemove === s.id ? (
                        <>
                          <button
                            onClick={() => remove(s)}
                            disabled={busy !== null}
                            className="px-3 py-1.5 rounded-lg bg-rose-600 text-white text-xs font-semibold disabled:opacity-50"
                          >
                            Remove server
                          </button>
                          <button onClick={() => setConfirmRemove(null)} className="px-2 py-1.5 text-xs text-slate-500">
                            Cancel
                          </button>
                        </>
                      ) : (
                        <button
                          onClick={() => setConfirmRemove(s.id)}
                          aria-label={`Remove ${s.name}`}
                          className="p-1.5 rounded-lg text-rose-600 dark:text-rose-400"
                        >
                          <Trash2 size={14} />
                        </button>
                      )}
                    </div>
                  )}
                </header>
                {s.tools.length > 0 && (
                  <ul className="divide-y divide-slate-200 dark:divide-slate-800">
                    {s.tools.map((t) => (
                      <ToolRow key={t.id} tool={t} slug={s.slug} canManage={canManage} onChanged={changed} />
                    ))}
                  </ul>
                )}
              </article>
            );
          })}
          {canManage && <AddServerForm connections={connections} onAdded={changed} />}
        </>
      )}
    </section>
  );
}
