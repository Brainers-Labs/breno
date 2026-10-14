'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { Info, RefreshCw, Trash2 } from 'lucide-react';
import { Button, Card, Field, Modal, Notice, Pill, inputClass } from '@/components/page/primitives';
import { cn } from '@/lib/utils';

interface Brain {
  id: string;
  name: string;
  base_url: string;
  model_id: string;
  agent_ids: string[];
  status: 'ok' | 'failing';
  last_tested_at?: string;
  last_error?: string;
}
interface AgentLite {
  id: string;
  name: string;
  avatar: string;
}

const empty = { name: '', base_url: '', model_id: '', api_key: '', agent_ids: [] as string[] };

// Settings for business brains: external OpenAI-compatible experts that
// selected agents consult during their runs (internal/businessbrain).
export function BusinessBrains({ canManage }: { canManage: boolean }) {
  const [brains, setBrains] = useState<Brain[]>([]);
  const [agents, setAgents] = useState<AgentLite[]>([]);
  const [open, setOpen] = useState(false);
  const [editID, setEditID] = useState<string | null>(null);
  const [form, setForm] = useState(empty);
  const [models, setModels] = useState<string[]>([]);
  const [saving, setSaving] = useState(false);
  const [msg, setMsg] = useState<{ kind: 'error' | 'success'; text: string } | null>(null);

  const load = useCallback(() => {
    fetch('/api/business-brains').then((r) => r.json()).then((d) => setBrains(d.data ?? [])).catch(() => {});
    fetch('/api/agents/definitions').then((r) => r.json()).then((d) => setAgents(d.data ?? [])).catch(() => {});
  }, []);
  useEffect(load, [load]);

  const discover = async () => {
    if (!form.base_url || !form.api_key) return;
    const res = await fetch('/api/business-brains/models', {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ base_url: form.base_url, api_key: form.api_key }),
    });
    const d = await res.json().catch(() => ({}));
    setModels(res.ok ? d.data ?? [] : []);
  };

  const save = async () => {
    setSaving(true);
    setMsg(null);
    const res = await fetch(editID ? `/api/business-brains/${editID}` : '/api/business-brains', {
      method: editID ? 'PUT' : 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(form),
    });
    const d = await res.json().catch(() => ({}));
    setSaving(false);
    if (!res.ok) return setMsg({ kind: 'error', text: d.error?.message || 'Couldn’t connect' });
    setOpen(false);
    setMsg({ kind: 'success', text: `${form.name} is connected and passed its test.` });
    load();
  };

  const act = async (path: string, method: 'POST' | 'DELETE' | 'PUT', body?: unknown) => {
    const res = await fetch(`/api/business-brains/${path}`, { method, headers: { 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined });
    const d = await res.json().catch(() => ({}));
    if (!res.ok) setMsg({ kind: 'error', text: d.error?.message || 'That didn’t work' });
    load();
  };

  const startNew = () => {
    setEditID(null);
    setForm(empty);
    setModels([]);
    setOpen(true);
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-start justify-between gap-3 border-b border-hairline pb-3">
        <div className="max-w-[640px]">
          <p className="flex items-center gap-1.5 text-[14px] font-semibold text-primary">Business brain <Info size={13} className="text-secondary" /></p>
          <p className="mt-1 text-[12px] text-secondary">
            Give selected agents a private expert to consult in your own chats and workflows. Agent tools and approvals stay governed by workspace policy.
          </p>
        </div>
        {canManage && <Button onClick={startNew}>Connect business brain</Button>}
      </div>
      {msg && <Notice kind={msg.kind}>{msg.text}</Notice>}
      {brains.length === 0 ? (
        <Card className="px-4 py-3.5">
          <p className="text-sm font-semibold text-primary">No business brain connected</p>
          <p className="mt-1 text-[12px] text-secondary">Connect an HTTPS API base URL, test its key and model, then choose the agents that may consult it.</p>
          {canManage && <Button variant="secondary" size="sm" className="mt-3" onClick={startNew}>Connect business brain</Button>}
        </Card>
      ) : (
        brains.map((b) => (
          <Card key={b.id} className="p-4">
            <div className="flex flex-wrap items-start gap-3">
              <div className="min-w-0 flex-1">
                <p className="text-sm font-semibold text-primary">{b.name}</p>
                <p className="mt-0.5 truncate text-xs text-secondary">{b.base_url} · {b.model_id}</p>
                <div className="mt-2 flex flex-wrap gap-1.5">
                  <Pill>{b.status === 'ok' ? '✓ Passing' : '! Failing'}</Pill>
                  {b.last_tested_at && <Pill>Tested {new Date(b.last_tested_at).toLocaleString()}</Pill>}
                </div>
                {b.last_error && <p className="mt-1.5 text-xs text-secondary">Last error: {b.last_error}</p>}
              </div>
              {canManage && (
                <div className="flex gap-1.5">
                  <Button size="sm" variant="secondary" icon={<RefreshCw size={12} />} onClick={() => act(`${b.id}/test`, 'POST')}>Test</Button>
                  <Button size="sm" variant="secondary" onClick={() => { setEditID(b.id); setForm({ name: b.name, base_url: b.base_url, model_id: b.model_id, api_key: '', agent_ids: b.agent_ids }); setOpen(true); }}>Edit</Button>
                  <Button size="sm" variant="ghost" aria-label="Disconnect" icon={<Trash2 size={13} />} onClick={() => act(b.id, 'DELETE')} />
                </div>
              )}
            </div>
            <div className="mt-3 border-t border-hairline pt-3">
              <p className="text-xs font-semibold text-secondary">Agents that may consult it</p>
              <div className="mt-2 flex flex-wrap gap-1.5">
                {agents.length === 0 && <span className="text-xs text-secondary">No agents yet.</span>}
                {agents.map((a) => {
                  const on = b.agent_ids.includes(a.id);
                  return (
                    <button key={a.id} type="button" disabled={!canManage} aria-pressed={on}
                      onClick={() => act(`${b.id}/agents`, 'PUT', { agent_ids: on ? b.agent_ids.filter((x) => x !== a.id) : [...b.agent_ids, a.id] })}
                      className={cn('rounded-full border px-2.5 py-1 text-xs', on ? 'border-action-primary bg-surface-subtle font-semibold text-primary' : 'border-hairline text-secondary')}>
                      {a.avatar} {a.name}
                    </button>
                  );
                })}
              </div>
            </div>
          </Card>
        ))
      )}

      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title={editID ? 'Edit business brain' : 'Connect a business brain'}
        description="This connection answers questions for assigned agents. It does not replace their main model or grant permission to take actions."
        footer={<><Button variant="ghost" onClick={() => setOpen(false)}>Cancel</Button><Button onClick={save} loading={saving} disabled={!form.name || !form.base_url || !form.model_id || (!editID && !form.api_key)}>Save and test</Button></>}
      >
        <div className="space-y-4">
          {msg?.kind === 'error' && <Notice kind="error">{msg.text}</Notice>}
          <Field label="Connection name"><input value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} placeholder="Company expertise" className={inputClass} /></Field>
          <Field label="API base URL" hint={<>Use the public HTTPS base URL. The connection checks <code>/models</code> and <code>/chat/completions</code> under it.</>}>
            <input value={form.base_url} onChange={(e) => setForm({ ...form, base_url: e.target.value })} placeholder="https://api.example.com/v1" className={inputClass} />
          </Field>
          <Field label="Model ID" hint="Choose a discovered model or enter its exact ID. If model discovery is unavailable, the test checks this ID directly.">
            <input value={form.model_id} onChange={(e) => setForm({ ...form, model_id: e.target.value })} onFocus={discover} list="brain-models" placeholder="company-model-v1" className={inputClass} />
            <datalist id="brain-models">{models.map((m) => <option key={m} value={m} />)}</datalist>
          </Field>
          <Field label="API key" hint="Stored securely. The key is never shown after saving. Changing the URL requires the key again.">
            <input type="password" value={form.api_key} onChange={(e) => setForm({ ...form, api_key: e.target.value })} placeholder={editID ? 'Leave blank to keep the saved key' : 'Paste API key'} autoComplete="off" className={inputClass} />
          </Field>
          {agents.length > 0 && (
            <Field label="Agents that may consult it">
              <div className="flex flex-wrap gap-1.5">
                {agents.map((a) => {
                  const on = form.agent_ids.includes(a.id);
                  return (
                    <button key={a.id} type="button" aria-pressed={on} onClick={() => setForm({ ...form, agent_ids: on ? form.agent_ids.filter((x) => x !== a.id) : [...form.agent_ids, a.id] })}
                      className={cn('rounded-full border px-2.5 py-1 text-xs', on ? 'border-action-primary bg-surface-subtle font-semibold text-primary' : 'border-hairline text-secondary')}>
                      {a.avatar} {a.name}
                    </button>
                  );
                })}
              </div>
            </Field>
          )}
        </div>
      </Modal>
    </div>
  );
}
