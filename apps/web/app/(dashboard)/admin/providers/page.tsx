'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Card } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Cpu, Plus, Trash2, CheckCircle2, XCircle, Star, Bot } from 'lucide-react';

interface Provider {
  provider_name: string;
  endpoint: string;
  model_name: string;
  embedding_model_name: string;
  temperature: number;
  max_tokens: number;
  enabled: boolean;
  priority: number;
  is_default: boolean;
  api_key_set?: boolean;
  api_key?: string;
}
interface Binding { agent_name: string; provider_name: string; model_override: string; }
interface AgentInfo { name: string; role: string; }

const EMPTY: Provider = {
  provider_name: '', endpoint: '', model_name: '', embedding_model_name: '',
  temperature: 0.7, max_tokens: 2048, enabled: true, priority: 1, is_default: false, api_key: '',
};

const inputCls = 'w-full bg-surface border border-hairline focus:border-action-primary text-primary px-3 py-2 rounded-xl text-sm outline-none transition';

function Field({ label, children, hint }: { label: string; children: React.ReactNode; hint?: string }) {
  return (
    <label className="flex flex-col gap-1.5">
      <span className="text-[11px] font-bold uppercase tracking-wider text-secondary">{label}</span>
      {children}
      {hint && <span className="text-[11px] text-secondary">{hint}</span>}
    </label>
  );
}

export default function AdminProvidersPage() {
  const [providers, setProviders] = useState<Provider[]>([]);
  const [editing, setEditing] = useState<Provider | null>(null);
  const [agents, setAgents] = useState<AgentInfo[]>([]);
  const [bindings, setBindings] = useState<Record<string, Binding>>({});
  const [toast, setToast] = useState<{ ok: boolean; text: string } | null>(null);
  const [busy, setBusy] = useState<string | null>(null);

  const notify = (ok: boolean, text: string) => { setToast({ ok, text }); setTimeout(() => setToast(null), 3500); };

  const load = useCallback(async () => {
    try {
      const pr = await (await fetch('/api/providers')).json();
      setProviders(Array.isArray(pr.data) ? pr.data : Array.isArray(pr) ? pr : []);
    } catch { /* ignore */ }
    try {
      const ag = await (await fetch('/api/agents')).json();
      setAgents(Array.isArray(ag.data) ? ag.data : []);
    } catch { /* ignore */ }
    try {
      const bd = await (await fetch('/api/providers/bindings')).json();
      const list: Binding[] = Array.isArray(bd.data) ? bd.data : [];
      setBindings(Object.fromEntries(list.map(b => [b.agent_name, b])));
    } catch { /* ignore */ }
  }, []);

  useEffect(() => { load(); }, [load]);

  const saveProvider = async () => {
    if (!editing || !editing.provider_name) { notify(false, 'Provider name is required'); return; }
    setBusy('save');
    try {
      const res = await fetch('/api/providers', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(editing),
      });
      const d = await res.json();
      if (res.ok && (d.success ?? d.data?.success)) { notify(true, 'Provider saved'); setEditing(null); load(); }
      else notify(false, d.error?.message || 'Save failed');
    } catch { notify(false, 'Network error'); }
    finally { setBusy(null); }
  };

  const testProvider = async () => {
    if (!editing) return;
    setBusy('test');
    try {
      const body = editing.api_key
        ? { api_key: editing.api_key, endpoint: editing.endpoint }
        : { provider_name: editing.provider_name, endpoint: editing.endpoint };
      const res = await fetch('/api/providers/test', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
      });
      const d = await res.json(); const r = d.data || d;
      notify(!!r.ok, r.ok ? 'Connection successful' : (r.message || 'Connection failed'));
    } catch { notify(false, 'Network error'); }
    finally { setBusy(null); }
  };

  const removeProvider = async (name: string) => {
    if (!confirm(`Delete provider "${name}"?`)) return;
    try {
      await fetch(`/api/providers/${encodeURIComponent(name)}`, { method: 'DELETE' });
      notify(true, 'Provider deleted'); if (editing?.provider_name === name) setEditing(null); load();
    } catch { notify(false, 'Failed to delete'); }
  };

  const setBinding = async (agentName: string, providerName: string, modelOverride: string) => {
    setBindings(prev => ({ ...prev, [agentName]: { agent_name: agentName, provider_name: providerName, model_override: modelOverride } }));
    try {
      await fetch('/api/providers/bindings', {
        method: 'PUT', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ agent_name: agentName, provider_name: providerName, model_override: modelOverride }),
      });
    } catch { notify(false, 'Failed to save routing'); }
  };

  return (
    <DashboardLayout title="AI Providers">
      <div className="max-w-6xl mx-auto space-y-6">
        <div className="flex items-start justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold text-primary tracking-tight">LLM Provider Registry</h2>
            <p className="text-sm text-secondary mt-1">Bring your own models — any OpenAI-compatible endpoint (OpenAI, Azure, Ollama, Qwen, GLM). Set a default and route agents to specific models.</p>
          </div>
          <Button variant="primary" onClick={() => setEditing({ ...EMPTY })}><Plus size={16} /> Add Provider</Button>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-3 gap-6">
          {/* Provider list */}
          <div className="space-y-2">
            {providers.length === 0 && <p className="text-sm text-secondary p-4">No providers yet. The env-configured default is used until you add one.</p>}
            {providers.map(p => (
              <button key={p.provider_name} onClick={() => setEditing({ ...p, api_key: '' })}
                className={`w-full text-left p-4 rounded-xl border transition ${editing?.provider_name === p.provider_name && editing !== null
                  ? 'border-action-primary/50 bg-action-primary/5'
                  : 'border-hairline bg-surface hover:border-hairline-strong'}`}>
                <div className="flex items-center justify-between">
                  <span className="font-semibold text-sm text-primary flex items-center gap-1.5">
                    <Cpu size={14} className="text-action-primary" />{p.provider_name}
                    {p.is_default && <Star size={12} className="text-intelligence-accent fill-intelligence-accent" />}
                  </span>
                  <span className={`text-[9px] font-bold px-2 py-0.5 rounded ${p.enabled ? 'bg-surface-subtle text-secondary' : 'bg-surface-subtle text-secondary'}`}>
                    {p.enabled ? 'ENABLED' : 'OFF'}
                  </span>
                </div>
                <p className="text-xs text-secondary mt-1 truncate">{p.model_name} · {p.api_key_set ? 'key set' : 'no key'}</p>
              </button>
            ))}
          </div>

          {/* Editor */}
          <div className="lg:col-span-2">
            {editing ? (
              <Card className="space-y-4">
                <div className="flex items-center justify-between border-b border-hairline pb-3">
                  <h3 className="font-bold text-primary text-sm">{editing.provider_name || 'New provider'}</h3>
                  {editing.provider_name && (
                    <button onClick={() => removeProvider(editing.provider_name)} className="text-secondary hover:text-primary flex items-center gap-1 text-xs"><Trash2 size={13} /> Delete</button>
                  )}
                </div>
                <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
                  <Field label="Provider Name" hint="e.g. openai, anthropic, ollama, qwen"><input className={inputCls} value={editing.provider_name} onChange={e => setEditing({ ...editing, provider_name: e.target.value })} placeholder="openai" /></Field>
                  <Field label="Model" hint="chat/generation model"><input className={inputCls} value={editing.model_name} onChange={e => setEditing({ ...editing, model_name: e.target.value })} placeholder="gpt-4o" /></Field>
                  <Field label="API Base URL"><input className={inputCls} value={editing.endpoint} onChange={e => setEditing({ ...editing, endpoint: e.target.value })} placeholder="https://api.openai.com/v1" /></Field>
                  <Field label="Embedding Model"><input className={inputCls} value={editing.embedding_model_name} onChange={e => setEditing({ ...editing, embedding_model_name: e.target.value })} placeholder="text-embedding-3-small" /></Field>
                  <Field label="API Key" hint={editing.api_key_set ? 'A key is saved. Enter a new one to replace.' : 'Stored encrypted; never shown after saving.'}><input type="password" className={inputCls} value={editing.api_key || ''} onChange={e => setEditing({ ...editing, api_key: e.target.value })} placeholder={editing.api_key_set ? '•••••••• (saved)' : 'sk-…'} /></Field>
                  <Field label="Temperature"><input type="number" step="0.1" min="0" max="2" className={inputCls} value={editing.temperature} onChange={e => setEditing({ ...editing, temperature: parseFloat(e.target.value) || 0 })} /></Field>
                  <Field label="Max Tokens"><input type="number" className={inputCls} value={editing.max_tokens} onChange={e => setEditing({ ...editing, max_tokens: parseInt(e.target.value) || 0 })} /></Field>
                  <Field label="Priority" hint="lower = tried first for fallback"><input type="number" className={inputCls} value={editing.priority} onChange={e => setEditing({ ...editing, priority: parseInt(e.target.value) || 1 })} /></Field>
                </div>
                <div className="flex flex-wrap items-center gap-4 pt-1">
                  <label className="flex items-center gap-2 text-sm text-secondary">
                    <input type="checkbox" checked={editing.enabled} onChange={e => setEditing({ ...editing, enabled: e.target.checked })} className="accent-action-primary" /> Enabled
                  </label>
                  <label className="flex items-center gap-2 text-sm text-secondary">
                    <input type="checkbox" checked={editing.is_default} onChange={e => setEditing({ ...editing, is_default: e.target.checked })} className="accent-action-primary" /> Default provider
                  </label>
                </div>
                <div className="flex flex-wrap items-center gap-3 pt-3 border-t border-hairline">
                  <Button variant="primary" loading={busy === 'save'} onClick={saveProvider}>Save Provider</Button>
                  <Button variant="outline" loading={busy === 'test'} onClick={testProvider}>Test Connection</Button>
                  <Button variant="ghost" onClick={() => setEditing(null)}>Cancel</Button>
                </div>
              </Card>
            ) : (
              <Card className="flex items-center justify-center py-16 text-center text-sm text-secondary">
                Select a provider to edit, or add a new one.
              </Card>
            )}
          </div>
        </div>

        {/* Agent routing */}
        <Card className="space-y-4">
          <div className="flex items-center gap-2 border-b border-hairline pb-3">
            <Bot size={18} className="text-action-primary" />
            <div>
              <h3 className="font-bold text-primary text-sm">Agent Model Routing</h3>
              <p className="text-xs text-secondary mt-0.5">Point each agent at a provider. Unset agents use the default provider.</p>
            </div>
          </div>
          {agents.length === 0 ? (
            <p className="text-sm text-secondary py-4">No agents registered.</p>
          ) : (
            <div className="space-y-2">
              {agents.map(a => {
                const b = bindings[a.name];
                return (
                  <div key={a.name} className="grid grid-cols-1 sm:grid-cols-[1fr_180px_180px] gap-3 items-center p-3 rounded-xl border border-hairline">
                    <div><p className="text-sm font-semibold text-primary">{a.name}</p><p className="text-xs text-secondary">{a.role}</p></div>
                    <select className={inputCls} value={b?.provider_name || ''} onChange={e => setBinding(a.name, e.target.value, b?.model_override || '')}>
                      <option value="">Default provider</option>
                      {providers.map(p => <option key={p.provider_name} value={p.provider_name}>{p.provider_name}</option>)}
                    </select>
                    <input className={inputCls} placeholder="model override (optional)" value={b?.model_override || ''}
                      onChange={e => setBindings(prev => ({ ...prev, [a.name]: { agent_name: a.name, provider_name: b?.provider_name || '', model_override: e.target.value } }))}
                      onBlur={e => b?.provider_name && setBinding(a.name, b.provider_name, e.target.value)} />
                  </div>
                );
              })}
            </div>
          )}
        </Card>
      </div>

      {toast && (
        <div className={`fixed bottom-6 right-6 z-50 flex items-center gap-2 px-5 py-3.5 rounded-xl border shadow-elevated text-sm font-medium ${
          toast.ok ? 'bg-surface-elevated border-hairline text-primary'
                   : 'bg-surface-elevated border-hairline text-primary'}`}>
          {toast.ok ? <CheckCircle2 size={16} /> : <XCircle size={16} />}{toast.text}
        </div>
      )}
    </DashboardLayout>
  );
}
