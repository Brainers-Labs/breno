'use client';

import React, { useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Plug, Plus, Copy, Check, Trash2, KeyRound, Loader2, AlertCircle, ShieldCheck } from 'lucide-react';

interface Token {
  id: string;
  name: string;
  scopes: string[];
  created_at: string;
  expires_at?: string | null;
  last_used_at?: string | null;
  token?: string;
}

const SCOPES: { id: string; label: string; desc: string }[] = [
  { id: 'read', label: 'Read', desc: 'List and read your documents' },
  { id: 'ask', label: 'Ask', desc: 'Grounded Q&A over your knowledge' },
  { id: 'export', label: 'Export', desc: 'Download portable bundles' },
];
const TTL = [
  { label: 'Never expires', value: 0 },
  { label: '30 days', value: 30 },
  { label: '90 days', value: 90 },
];

export default function AIAccessPage() {
  const [tokens, setTokens] = useState<Token[]>([]);
  const [name, setName] = useState('');
  const [scopes, setScopes] = useState<string[]>(['read', 'ask']);
  const [ttl, setTtl] = useState(0);
  const [creating, setCreating] = useState(false);
  const [fresh, setFresh] = useState<string>('');
  const [err, setErr] = useState('');
  const [copied, setCopied] = useState<'token' | 'endpoint' | null>(null);

  const endpoint = typeof window !== 'undefined' ? `${window.location.origin}/api/v1/mcp/external` : '/api/v1/mcp/external';

  const load = () => {
    fetch('/api/mcp/tokens')
      .then((r) => r.json())
      .then((d) => {
        if (d.data?.tokens) setTokens(d.data.tokens);
      })
      .catch(() => {});
  };
  useEffect(load, []);

  const toggleScope = (s: string) =>
    setScopes((prev) => (prev.includes(s) ? prev.filter((x) => x !== s) : [...prev, s]));

  const create = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim() || scopes.length === 0) {
      setErr('Give the token a name and at least one scope.');
      return;
    }
    setCreating(true);
    setErr('');
    setFresh('');
    try {
      const res = await fetch('/api/mcp/tokens', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: name.trim(), scopes, ttl_days: ttl }),
      });
      const data = await res.json();
      if (res.ok && data.data?.token) {
        setFresh(data.data.token);
        setName('');
        load();
      } else {
        setErr(data.error?.message || 'Could not create the token.');
      }
    } catch {
      setErr('Network error.');
    } finally {
      setCreating(false);
    }
  };

  const revoke = async (id: string) => {
    await fetch(`/api/mcp/tokens/${id}`, { method: 'DELETE' });
    load();
  };

  const copy = (text: string, what: 'token' | 'endpoint') => {
    navigator.clipboard?.writeText(text);
    setCopied(what);
    setTimeout(() => setCopied(null), 1500);
  };

  const card = 'p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4';
  const input =
    'w-full bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 px-3 py-2 rounded-xl text-xs outline-none transition';

  const configSnippet = `{
  "mcpServers": {
    "sirmx": {
      "url": "${endpoint}",
      "headers": { "Authorization": "Bearer <your token>" }
    }
  }
}`;

  return (
    <DashboardLayout title="AI Access">
      <div className="space-y-8 max-w-4xl mx-auto font-sans text-slate-700 dark:text-slate-300">
        <div>
          <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight flex items-center gap-2">
            <Plug size={22} /> External AI Access
          </h2>
          <p className="text-sm text-slate-500 max-w-2xl mt-1">
            Connect an external AI client (Claude, an IDE, any MCP client) to this organization&apos;s knowledge over MCP.
            Tokens are scoped, revocable, and only ever reach the one organization they were created for.
          </p>
        </div>

        {/* Endpoint */}
        <div className={card}>
          <div className="flex items-center gap-2 font-bold text-slate-800 dark:text-slate-200 text-sm">
            <ShieldCheck size={16} /> Connection
          </div>
          <div className="flex items-center gap-2 p-2 bg-slate-100 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 rounded-lg">
            <span className="flex-1 truncate text-[11px] font-mono text-slate-500">{endpoint}</span>
            <button onClick={() => copy(endpoint, 'endpoint')} className="p-1.5 rounded-md hover:bg-slate-200 dark:hover:bg-slate-800 text-slate-500">
              {copied === 'endpoint' ? <Check size={13} className="text-emerald-500" /> : <Copy size={13} />}
            </button>
          </div>
          <pre className="text-[10px] leading-relaxed bg-slate-950 text-slate-300 rounded-lg p-3 overflow-x-auto">{configSnippet}</pre>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-8">
          {/* Create */}
          <div className={`${card} self-start`}>
            <div className="flex items-center gap-2 font-bold text-slate-800 dark:text-slate-200 text-sm">
              <Plus size={16} /> New Token
            </div>
            {fresh && (
              <div className="space-y-2">
                <div className="flex items-center gap-2 text-[11px] text-amber-600 dark:text-amber-400">
                  <KeyRound size={13} /> Copy it now — it won&apos;t be shown again.
                </div>
                <div className="flex items-center gap-2 p-2 bg-slate-100 dark:bg-slate-950 border border-slate-200 dark:border-slate-800 rounded-lg">
                  <span className="flex-1 truncate text-[11px] font-mono text-slate-700 dark:text-slate-200">{fresh}</span>
                  <button onClick={() => copy(fresh, 'token')} className="p-1.5 rounded-md hover:bg-slate-200 dark:hover:bg-slate-800 text-slate-500">
                    {copied === 'token' ? <Check size={13} className="text-emerald-500" /> : <Copy size={13} />}
                  </button>
                </div>
              </div>
            )}
            {err && (
              <div className="p-2.5 rounded-lg border border-rose-500/30 bg-rose-500/10 text-xs text-rose-500 flex items-center gap-2">
                <AlertCircle size={13} /> <span>{err}</span>
              </div>
            )}
            <form onSubmit={create} className="space-y-4">
              <div className="space-y-1.5">
                <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">Name</label>
                <input value={name} onChange={(e) => setName(e.target.value)} placeholder="Claude Desktop" className={input} />
              </div>
              <div className="space-y-1.5">
                <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">Scopes</label>
                <div className="space-y-1.5">
                  {SCOPES.map((s) => (
                    <label key={s.id} className="flex items-start gap-2 cursor-pointer">
                      <input type="checkbox" checked={scopes.includes(s.id)} onChange={() => toggleScope(s.id)} className="mt-0.5" />
                      <span>
                        <span className="text-xs font-semibold text-slate-700 dark:text-slate-200">{s.label}</span>
                        <span className="block text-[10px] text-slate-400">{s.desc}</span>
                      </span>
                    </label>
                  ))}
                </div>
              </div>
              <div className="space-y-1.5">
                <label className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">Expiry</label>
                <select value={ttl} onChange={(e) => setTtl(Number(e.target.value))} className={input}>
                  {TTL.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
              </div>
              <button
                type="submit"
                disabled={creating}
                className="w-full py-2.5 bg-slate-900 dark:bg-slate-100 text-white dark:text-slate-900 font-bold text-xs uppercase tracking-wider rounded-xl transition disabled:opacity-50 flex items-center justify-center gap-2"
              >
                {creating ? <Loader2 size={14} className="animate-spin" /> : <Plus size={14} />}
                Create token
              </button>
            </form>
          </div>

          {/* List */}
          <div className={`lg:col-span-2 ${card}`}>
            <div className="flex items-center gap-2 font-bold text-slate-800 dark:text-slate-200 text-sm">
              <KeyRound size={16} /> Active Tokens
            </div>
            {tokens.length === 0 ? (
              <p className="text-xs text-slate-400">No tokens yet. Create one to connect an AI client.</p>
            ) : (
              <div className="space-y-2">
                {tokens.map((t) => (
                  <div key={t.id} className="flex items-center gap-3 p-3 border border-slate-200 dark:border-slate-800 rounded-xl text-xs">
                    <span className="p-1.5 rounded-lg bg-indigo-500/10 text-indigo-400">
                      <KeyRound size={13} />
                    </span>
                    <div className="flex-1 min-w-0">
                      <div className="font-bold text-slate-700 dark:text-slate-200 truncate">{t.name}</div>
                      <div className="text-[10px] text-slate-400 flex flex-wrap gap-1.5 mt-0.5">
                        {t.scopes.map((s) => (
                          <span key={s} className="px-1.5 py-0.5 rounded bg-slate-100 dark:bg-slate-800 uppercase tracking-wide">
                            {s}
                          </span>
                        ))}
                        <span>· {t.last_used_at ? `used ${new Date(t.last_used_at).toLocaleDateString()}` : 'never used'}</span>
                        {t.expires_at && <span>· expires {new Date(t.expires_at).toLocaleDateString()}</span>}
                      </div>
                    </div>
                    <button
                      onClick={() => revoke(t.id)}
                      className="p-1.5 rounded-lg border border-slate-200 dark:border-slate-800 hover:border-rose-500/40 hover:text-rose-400 text-slate-400 transition"
                      title="Revoke"
                    >
                      <Trash2 size={13} />
                    </button>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      </div>
    </DashboardLayout>
  );
}
