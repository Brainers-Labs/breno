'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Card } from '@/components/ui/card';
import {
  Key, Plus, Trash2, Shield, Copy, Check, X, Loader2, AlertTriangle, XCircle,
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
      <div className="space-y-8 max-w-5xl mx-auto font-sans text-secondary">

        {/* Header */}
        <div className="flex items-end justify-between gap-4 flex-wrap">
          <div className="flex flex-col gap-2">
            <h2 className="font-display text-2xl font-bold text-primary tracking-tight">API Keys</h2>
            <p className="text-sm text-secondary max-w-xl">
              Manage external API access tokens for this organization. Keys are scoped to specific capabilities and can be revoked at any time.
            </p>
          </div>
          <button
            onClick={() => setShowCreate(true)}
            className="flex items-center gap-2 px-4 py-2 rounded-xl bg-gradient-intelligence hover:scale-[1.03] text-action-primary-text text-xs font-bold transition shadow-sm dark:shadow-action-glow"
          >
            <Plus size={14} /> Create Key
          </button>
        </div>

        {/* Revealed token banner */}
        {revealedToken && (
          <div className="p-5 bg-surface-subtle border border-hairline rounded-2xl space-y-3">
            <div className="flex items-start gap-3">
              <AlertTriangle size={18} className="text-secondary flex-shrink-0 mt-0.5" />
              <div className="flex-1 space-y-2">
                <p className="text-sm font-bold text-primary">
                  Copy your API key now — it won't be shown again.
                </p>
                <div className="flex items-center gap-2">
                  <code className="flex-1 px-3 py-2 bg-surface rounded-lg text-xs font-mono text-secondary border border-hairline break-all">
                    {revealedToken}
                  </code>
                  <button
                    onClick={copyToken}
                    className="flex items-center gap-1.5 px-3 py-2 rounded-lg bg-surface border border-hairline text-xs font-bold text-secondary hover:bg-surface-subtle transition"
                  >
                    {copied ? <Check size={13} className="text-secondary" /> : <Copy size={13} />}
                    {copied ? 'Copied' : 'Copy'}
                  </button>
                </div>
              </div>
              <button onClick={() => setRevealedToken(null)} className="text-secondary hover:text-primary transition">
                <X size={16} />
              </button>
            </div>
          </div>
        )}

        {error && (
          <div className="p-4 border border-hairline bg-surface-subtle rounded-xl text-sm text-secondary flex items-start gap-2">
            <XCircle size={16} className="mt-0.5 shrink-0" />
            <span>{error}</span>
          </div>
        )}

        {/* Key list */}
        <Card className="p-0 overflow-hidden">
          {loading && (
            <div className="flex items-center justify-center py-12 text-secondary">
              <Loader2 size={20} className="animate-spin mr-2" />
              Loading API keys...
            </div>
          )}

          {!loading && keys.length === 0 && (
            <div className="py-12 text-center text-sm text-secondary">
              <Key size={32} className="mx-auto mb-3 text-secondary/50" />
              <p>No API keys created yet.</p>
              <p className="text-xs text-secondary/70 mt-1">Create a key to allow external tools to access your organization&apos;s knowledge.</p>
            </div>
          )}

          {!loading && keys.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-hairline text-[11px] uppercase font-bold tracking-wider text-secondary bg-surface-subtle">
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
                        className={`border-b border-hairline last:border-0 transition-colors ${
                          expired
                            ? 'opacity-50 bg-surface-subtle'
                            : 'hover:bg-surface-subtle'
                        }`}
                      >
                        <td className="px-5 py-3">
                          <div className="flex items-center gap-2">
                            <Key size={13} className={expired ? 'text-secondary' : 'text-action-primary'} />
                            <span className="font-bold text-primary">{k.name}</span>
                          </div>
                        </td>
                        <td className="px-4 py-3 text-secondary">
                          {k.owner_email || '—'}
                        </td>
                        <td className="px-4 py-3">
                          <div className="flex flex-wrap gap-1">
                            {k.scopes.map(s => (
                              <span
                                key={s}
                                className="inline-block px-2 py-0.5 rounded-full bg-action-primary/15 text-[11px] font-bold text-action-primary"
                              >
                                {SCOPE_LABELS[s] || s}
                              </span>
                            ))}
                          </div>
                        </td>
                        <td className="px-4 py-3 text-secondary">
                          {new Date(k.created_at).toLocaleDateString()}
                        </td>
                        <td className="px-4 py-3">
                          {!k.expires_at ? (
                            <span className="text-secondary">Never</span>
                          ) : expired ? (
                            <span className="text-secondary font-semibold">Expired</span>
                          ) : expiringSoon ? (
                            <span className="text-secondary font-semibold flex items-center gap-1">
                              <AlertTriangle size={11} />
                              {new Date(k.expires_at).toLocaleDateString()}
                            </span>
                          ) : (
                            <span className="text-secondary">
                              {new Date(k.expires_at).toLocaleDateString()}
                            </span>
                          )}
                        </td>
                        <td className="px-4 py-3 text-secondary">
                          {k.last_used_at
                            ? new Date(k.last_used_at).toLocaleDateString()
                            : <span className="text-secondary/70 italic">Never</span>
                          }
                        </td>
                        <td className="px-4 py-3 text-right">
                          {!expired && (
                            <button
                              onClick={() => handleRevoke(k.id, k.name)}
                              className="flex items-center gap-1 px-2.5 py-1 rounded-lg border border-hairline text-secondary hover:bg-surface-subtle text-[11px] font-bold transition ml-auto"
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
          <h3 className="font-display font-bold text-primary text-sm flex items-center gap-2">
            <Shield size={14} className="text-action-primary" /> API Key Scopes
          </h3>
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
            {Object.entries(SCOPE_LABELS).map(([scope, label]) => (
              <div key={scope} className="p-3 bg-surface-subtle rounded-xl">
                <span className="text-[11px] uppercase font-bold text-secondary block mb-1">{label}</span>
                <p className="text-[11px] text-secondary">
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
            <div className="w-full max-w-md bg-surface-elevated dark:backdrop-blur-xl border border-hairline rounded-2xl shadow-elevated p-6 space-y-5">
              <div className="flex items-center justify-between">
                <h3 className="font-display text-lg font-bold text-primary">Create API Key</h3>
                <button onClick={() => setShowCreate(false)} className="text-secondary hover:text-primary transition">
                  <X size={18} />
                </button>
              </div>

              <div className="space-y-3">
                <div>
                  <label className="text-[11px] uppercase font-bold text-secondary mb-1 block">Key Name</label>
                  <input
                    type="text"
                    value={newName}
                    onChange={e => setNewName(e.target.value)}
                    placeholder="e.g. CI pipeline, analytics tool"
                    className="w-full px-3 py-2 rounded-xl border border-hairline bg-surface-subtle text-sm text-primary focus:outline-none focus:ring-2 focus:ring-action-primary/40"
                  />
                </div>

                <div>
                  <label className="text-[11px] uppercase font-bold text-secondary mb-1 block">Scopes</label>
                  <div className="flex gap-2 flex-wrap">
                    {Object.entries(SCOPE_LABELS).map(([scope, label]) => (
                      <button
                        key={scope}
                        onClick={() => setNewScopes(prev => prev.includes(scope) ? prev.filter(s => s !== scope) : [...prev, scope])}
                        className={`px-3 py-1.5 rounded-lg text-[11px] font-bold transition border ${
                          newScopes.includes(scope)
                            ? 'bg-action-primary border-action-primary text-action-primary-text'
                            : 'border-hairline text-secondary hover:text-primary'
                        }`}
                      >
                        {label}
                      </button>
                    ))}
                  </div>
                </div>

                <div>
                  <label className="text-[11px] uppercase font-bold text-secondary mb-1 block">Expiry (days, 0 = never)</label>
                  <input
                    type="number"
                    value={newTTLDays}
                    onChange={e => setNewTTLDays(parseInt(e.target.value) || 0)}
                    min={0}
                    className="w-full px-3 py-2 rounded-xl border border-hairline bg-surface-subtle text-sm text-primary focus:outline-none focus:ring-2 focus:ring-action-primary/40"
                  />
                </div>
              </div>

              <div className="flex justify-end gap-2 pt-2">
                <button
                  onClick={() => setShowCreate(false)}
                  className="px-4 py-2 rounded-xl border border-hairline text-xs font-bold text-secondary hover:bg-surface-subtle transition"
                >
                  Cancel
                </button>
                <button
                  onClick={handleCreate}
                  disabled={creating || !newName.trim() || newScopes.length === 0}
                  className="flex items-center gap-2 px-4 py-2 rounded-xl bg-gradient-intelligence hover:scale-[1.03] text-action-primary-text text-xs font-bold transition shadow-sm dark:shadow-action-glow disabled:opacity-50 disabled:hover:scale-100"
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
