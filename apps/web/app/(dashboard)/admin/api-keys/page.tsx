'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Card } from '@/components/ui/card';
import {
  Key, Plus, Trash2, Shield, Copy, Check, X, Loader2, AlertTriangle,
} from 'lucide-react';

interface APIKey {
  id: string;
  name: string;
  scopes: string[];
  created_at: string;
  expires_at?: string | null;
  last_used_at?: string | null;
  owner_email?: string;
}

const SCOPE_LABELS: Record<string, string> = {
  read: 'Read',
  ask: 'Ask (Q&A)',
  export: 'Export',
};

export default function AdminAPIKeysPage() {
  const [keys, setKeys] = useState<APIKey[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Create modal state
  const [showCreate, setShowCreate] = useState(false);
  const [newName, setNewName] = useState('');
  const [newScopes, setNewScopes] = useState<string[]>(['read']);
  const [newTTLDays, setNewTTLDays] = useState(0);
  const [creating, setCreating] = useState(false);

  // Reveal state: token value shown once on creation
  const [revealedToken, setRevealedToken] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);

  const loadKeys = useCallback(() => {
    setLoading(true);
    setError(null);
    fetch('/api/api-keys')
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setError(d.error?.message || 'Failed to load API keys.');
          return;
        }
        setKeys(d.data?.tokens ?? d.tokens ?? []);
      })
      .catch(() => setError('Failed to reach the API keys service.'))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => { loadKeys(); }, [loadKeys]);

  const handleCreate = () => {
    if (!newName.trim() || newScopes.length === 0) return;
    setCreating(true);
    fetch('/api/api-keys', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: newName.trim(), scopes: newScopes, ttl_days: newTTLDays }),
    })
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setError(d.error?.message || 'Failed to create key.');
          return;
        }
        const tok = d.data?.token ?? d.token;
        if (tok) setRevealedToken(tok);
        setShowCreate(false);
        setNewName('');
        setNewScopes(['read']);
        setNewTTLDays(0);
        loadKeys();
      })
      .catch(() => setError('Failed to create key.'))
      .finally(() => setCreating(false));
  };

  const handleRevoke = (id: string, name: string) => {
    if (!window.confirm(`Revoke API key "${name}"? This cannot be undone.`)) return;
    fetch(`/api/api-keys/${id}`, { method: 'DELETE' })
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setError(d.error?.message || 'Failed to revoke key.');
          return;
        }
        loadKeys();
      })
      .catch(() => setError('Failed to revoke key.'));
  };

  const copyToken = () => {
    if (!revealedToken) return;
    navigator.clipboard.writeText(revealedToken).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 2000);
    });
  };

  const now = new Date();
  const isExpired = (k: APIKey) => k.expires_at && new Date(k.expires_at) < now;
  const isExpiringSoon = (k: APIKey) => {
    if (!k.expires_at) return false;
    const diff = new Date(k.expires_at).getTime() - now.getTime();
    return diff > 0 && diff < 7 * 24 * 60 * 60 * 1000;
  };

  return (
    <DashboardLayout title="API Keys">
      <div className="space-y-8 max-w-5xl mx-auto font-sans text-slate-700 dark:text-av-mist">

        {/* Header */}
        <div className="flex items-end justify-between gap-4 flex-wrap">
          <div className="flex flex-col gap-2">
            <h2 className="font-display text-2xl font-bold text-slate-800 dark:text-white tracking-tight">API Keys</h2>
            <p className="text-sm text-slate-500 dark:text-av-faint max-w-xl">
              Manage external API access tokens for this organization. Keys are scoped to specific capabilities and can be revoked at any time.
            </p>
          </div>
          <button
            onClick={() => setShowCreate(true)}
            className="flex items-center gap-2 px-4 py-2 rounded-xl electric-gradient hover:scale-[1.03] text-white text-xs font-bold transition shadow-sm dark:shadow-[0_0_28px_rgba(99,102,241,0.3)]"
          >
            <Plus size={14} /> Create Key
          </button>
        </div>

        {/* Revealed token banner */}
        {revealedToken && (
          <div className="p-5 bg-amber-50 dark:bg-av-amber/10 border border-amber-300 dark:border-av-amber/30 rounded-2xl space-y-3">
            <div className="flex items-start gap-3">
              <AlertTriangle size={18} className="text-amber-500 dark:text-av-amber flex-shrink-0 mt-0.5" />
              <div className="flex-1 space-y-2">
                <p className="text-sm font-bold text-amber-800 dark:text-av-amber">
                  Copy your API key now — it won't be shown again.
                </p>
                <div className="flex items-center gap-2">
                  <code className="flex-1 px-3 py-2 bg-white dark:bg-av-canvas rounded-lg text-xs font-mono text-slate-700 dark:text-av-mist border border-slate-200 dark:border-white/[0.08] break-all">
                    {revealedToken}
                  </code>
                  <button
                    onClick={copyToken}
                    className="flex items-center gap-1.5 px-3 py-2 rounded-lg bg-white dark:bg-white/[0.06] border border-slate-200 dark:border-white/[0.08] text-xs font-bold text-slate-600 dark:text-av-mist hover:bg-slate-50 dark:hover:bg-white/[0.1] transition"
                  >
                    {copied ? <Check size={13} className="text-green-500 dark:text-av-emerald" /> : <Copy size={13} />}
                    {copied ? 'Copied' : 'Copy'}
                  </button>
                </div>
              </div>
              <button onClick={() => setRevealedToken(null)} className="text-slate-400 dark:text-av-faint hover:text-slate-600 dark:hover:text-white transition">
                <X size={16} />
              </button>
            </div>
          </div>
        )}

        {error && (
          <div className="p-4 border border-red-500/30 bg-red-500/10 rounded-xl text-sm text-red-400">{error}</div>
        )}

        {/* Key list */}
        <Card className="p-0 overflow-hidden">
          {loading && (
            <div className="flex items-center justify-center py-12 text-slate-400 dark:text-av-faint">
              <Loader2 size={20} className="animate-spin mr-2" />
              Loading API keys...
            </div>
          )}

          {!loading && keys.length === 0 && (
            <div className="py-12 text-center text-sm text-slate-500 dark:text-av-faint">
              <Key size={32} className="mx-auto mb-3 text-slate-300 dark:text-white/20" />
              <p>No API keys created yet.</p>
              <p className="text-xs text-slate-400 dark:text-av-faint/70 mt-1">Create a key to allow external tools to access your organization&apos;s knowledge.</p>
            </div>
          )}

          {!loading && keys.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-slate-200 dark:border-white/[0.08] text-[11px] uppercase font-bold tracking-wider text-slate-500 dark:text-av-faint bg-slate-50 dark:bg-white/[0.02]">
                    <th className="px-5 py-3">Name</th>
                    <th className="px-4 py-3">Owner</th>
                    <th className="px-4 py-3">Scopes</th>
                    <th className="px-4 py-3">Created</th>
                    <th className="px-4 py-3">Expires</th>
                    <th className="px-4 py-3">Last Used</th>
                    <th className="px-4 py-3 text-right">Actions</th>
                  </tr>
                </thead>
                <tbody>
                  {keys.map(k => {
                    const expired = isExpired(k);
                    const expiringSoon = isExpiringSoon(k);
                    return (
                      <tr
                        key={k.id}
                        className={`border-b border-slate-200 dark:border-white/[0.06] last:border-0 transition-colors ${
                          expired
                            ? 'opacity-50 bg-slate-50 dark:bg-white/[0.02]'
                            : 'hover:bg-slate-50 dark:hover:bg-white/[0.03]'
                        }`}
                      >
                        <td className="px-5 py-3">
                          <div className="flex items-center gap-2">
                            <Key size={13} className={expired ? 'text-slate-400 dark:text-av-faint' : 'text-indigo-400 dark:text-electric'} />
                            <span className="font-bold text-slate-700 dark:text-white">{k.name}</span>
                          </div>
                        </td>
                        <td className="px-4 py-3 text-slate-500 dark:text-av-faint">
                          {k.owner_email || '—'}
                        </td>
                        <td className="px-4 py-3">
                          <div className="flex flex-wrap gap-1">
                            {k.scopes.map(s => (
                              <span
                                key={s}
                                className="inline-block px-2 py-0.5 rounded-full bg-indigo-50 dark:bg-electric/15 text-[11px] font-bold text-indigo-600 dark:text-electric"
                              >
                                {SCOPE_LABELS[s] || s}
                              </span>
                            ))}
                          </div>
                        </td>
                        <td className="px-4 py-3 text-slate-500 dark:text-av-faint">
                          {new Date(k.created_at).toLocaleDateString()}
                        </td>
                        <td className="px-4 py-3">
                          {!k.expires_at ? (
                            <span className="text-slate-400 dark:text-av-faint">Never</span>
                          ) : expired ? (
                            <span className="text-red-500 dark:text-red-400 font-semibold">Expired</span>
                          ) : expiringSoon ? (
                            <span className="text-amber-500 dark:text-av-amber font-semibold flex items-center gap-1">
                              <AlertTriangle size={11} />
                              {new Date(k.expires_at).toLocaleDateString()}
                            </span>
                          ) : (
                            <span className="text-slate-500 dark:text-av-faint">
                              {new Date(k.expires_at).toLocaleDateString()}
                            </span>
                          )}
                        </td>
                        <td className="px-4 py-3 text-slate-500 dark:text-av-faint">
                          {k.last_used_at
                            ? new Date(k.last_used_at).toLocaleDateString()
                            : <span className="text-slate-400 dark:text-av-faint/70 italic">Never</span>
                          }
                        </td>
                        <td className="px-4 py-3 text-right">
                          {!expired && (
                            <button
                              onClick={() => handleRevoke(k.id, k.name)}
                              className="flex items-center gap-1 px-2.5 py-1 rounded-lg border border-rose-300/50 dark:border-red-500/30 text-rose-500 dark:text-red-400 hover:bg-rose-50 dark:hover:bg-red-500/10 text-[11px] font-bold transition ml-auto"
                            >
                              <Trash2 size={11} /> Revoke
                            </button>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          )}
        </Card>

        {/* Reference info */}
        <Card className="p-5 space-y-3">
          <h3 className="font-display font-bold text-slate-800 dark:text-white text-sm flex items-center gap-2">
            <Shield size={14} className="text-indigo-400 dark:text-electric" /> API Key Scopes
          </h3>
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
            {Object.entries(SCOPE_LABELS).map(([scope, label]) => (
              <div key={scope} className="p-3 bg-slate-50 dark:bg-white/[0.04] rounded-xl">
                <span className="text-[11px] uppercase font-bold text-slate-500 dark:text-av-faint block mb-1">{label}</span>
                <p className="text-[11px] text-slate-600 dark:text-av-mist">
                  {scope === 'read' && 'List and read documents in the organization.'}
                  {scope === 'ask' && 'Run grounded Q&A queries against the knowledge base.'}
                  {scope === 'export' && 'Export knowledge bundles and data from the organization.'}
                </p>
              </div>
            ))}
          </div>
        </Card>

        {/* Create modal */}
        {showCreate && (
          <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 backdrop-blur-sm">
            <div className="w-full max-w-md bg-white dark:bg-av-surface-2 dark:backdrop-blur-xl border border-slate-200 dark:border-white/[0.08] rounded-2xl shadow-2xl dark:shadow-[0_4px_16px_rgba(0,0,0,0.35)] p-6 space-y-5">
              <div className="flex items-center justify-between">
                <h3 className="font-display text-lg font-bold text-slate-800 dark:text-white">Create API Key</h3>
                <button onClick={() => setShowCreate(false)} className="text-slate-400 dark:text-av-faint hover:text-slate-600 dark:hover:text-white transition">
                  <X size={18} />
                </button>
              </div>

              <div className="space-y-3">
                <div>
                  <label className="text-[11px] uppercase font-bold text-slate-500 dark:text-av-faint mb-1 block">Key Name</label>
                  <input
                    type="text"
                    value={newName}
                    onChange={e => setNewName(e.target.value)}
                    placeholder="e.g. CI pipeline, analytics tool"
                    className="w-full px-3 py-2 rounded-xl border border-slate-300 dark:border-white/[0.08] bg-slate-50 dark:bg-av-canvas text-sm text-slate-700 dark:text-white focus:outline-none focus:ring-2 focus:ring-electric/40"
                  />
                </div>

                <div>
                  <label className="text-[11px] uppercase font-bold text-slate-500 dark:text-av-faint mb-1 block">Scopes</label>
                  <div className="flex gap-2 flex-wrap">
                    {Object.entries(SCOPE_LABELS).map(([scope, label]) => (
                      <button
                        key={scope}
                        onClick={() => setNewScopes(prev => prev.includes(scope) ? prev.filter(s => s !== scope) : [...prev, scope])}
                        className={`px-3 py-1.5 rounded-lg text-[11px] font-bold transition border ${
                          newScopes.includes(scope)
                            ? 'bg-electric border-electric text-white'
                            : 'border-slate-300 dark:border-white/[0.08] text-slate-500 dark:text-av-faint hover:text-slate-700 dark:hover:text-av-mist'
                        }`}
                      >
                        {label}
                      </button>
                    ))}
                  </div>
                </div>

                <div>
                  <label className="text-[11px] uppercase font-bold text-slate-500 dark:text-av-faint mb-1 block">Expiry (days, 0 = never)</label>
                  <input
                    type="number"
                    value={newTTLDays}
                    onChange={e => setNewTTLDays(parseInt(e.target.value) || 0)}
                    min={0}
                    className="w-full px-3 py-2 rounded-xl border border-slate-300 dark:border-white/[0.08] bg-slate-50 dark:bg-av-canvas text-sm text-slate-700 dark:text-white focus:outline-none focus:ring-2 focus:ring-electric/40"
                  />
                </div>
              </div>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  onClick={() => setShowCreate(false)}
                  className="px-4 py-2 rounded-xl border border-slate-300 dark:border-white/[0.08] text-xs font-bold text-slate-500 dark:text-av-faint hover:bg-slate-50 dark:hover:bg-white/[0.05] transition"
                >
                  Cancel
                </button>
                <button
                  onClick={handleCreate}
                  disabled={creating || !newName.trim() || newScopes.length === 0}
                  className="flex items-center gap-2 px-4 py-2 rounded-xl electric-gradient hover:scale-[1.03] text-white text-xs font-bold transition shadow-sm dark:shadow-[0_0_28px_rgba(99,102,241,0.3)] disabled:opacity-50 disabled:hover:scale-100"
                >
                  {creating ? <Loader2 size={13} className="animate-spin" /> : <Key size={13} />}
                  Create
                </button>
              </div>
            </div>
          </div>
        )}
      </div>
    </DashboardLayout>
  );
}
