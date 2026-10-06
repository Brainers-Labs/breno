'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { ArrowDown, ArrowUp, Check, Cpu, KeyRound, Layers, Plus, Star, Trash2 } from 'lucide-react';
import {
  Button, Card, Field, IconBubble, Modal, Notice, Pill, SectionCard, Select, SkeletonRows, Toggle, api, inputClass,
} from '@/components/page/primitives';

/* ------------------------------------------------------------------ types */

type ProviderKind = 'anthropic' | 'openai' | 'openai_compatible';

interface Account {
  id: string;
  provider: ProviderKind;
  label: string;
  base_url: string;
  model: string;
  key_hint: string;
  position: number;
  enabled: boolean;
  last_used_at?: string;
  last_error?: string;
  last_error_at?: string;
  created_at: string;
}

interface AIConfig {
  provider?: string;
  api_base?: string;
  model?: string;
  embedding_model?: string;
  top_k?: number;
  min_confidence?: number;
  api_key_set?: boolean;
}

interface RegistryProvider {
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

type Msg = { kind: 'error' | 'success'; text: string } | null;
const errText = (e: unknown, f: string) => (e instanceof Error ? e.message : f);

const KINDS: Record<ProviderKind, { name: string; blurb: string; console: string; consoleUrl: string; placeholder: string; mark: string }> = {
  anthropic: {
    name: 'Claude',
    blurb: 'Use your own Claude account with a Claude API key. Usage bills to your Anthropic account.',
    console: 'Claude console',
    consoleUrl: 'https://console.anthropic.com/settings/keys',
    placeholder: 'sk-ant-api03-…',
    mark: 'C',
  },
  openai: {
    name: 'ChatGPT',
    blurb: 'Use your own OpenAI account with an API key. Usage bills to your OpenAI account.',
    console: 'OpenAI dashboard',
    consoleUrl: 'https://platform.openai.com/api-keys',
    placeholder: 'sk-proj-…',
    mark: 'G',
  },
  openai_compatible: {
    name: 'Other API key',
    blurb: 'Any OpenAI-compatible endpoint: Gemini, Mistral, Groq, Together, Azure OpenAI or your own gateway.',
    console: 'provider’s dashboard',
    consoleUrl: '',
    placeholder: 'API key',
    mark: 'API',
  },
};

/* -------------------------------------------------------------- main tab */

export function AIAccountsTab() {
  const [accounts, setAccounts] = useState<Account[] | null>(null);
  const [msg, setMsg] = useState<Msg>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [addOpen, setAddOpen] = useState(false);
  const [addKind, setAddKind] = useState<ProviderKind>('anthropic');

  const load = useCallback(async () => {
    try {
      setAccounts(await api<Account[]>('/api/ai-accounts'));
    } catch (e) {
      setAccounts([]);
      setMsg({ kind: 'error', text: errText(e, 'Could not load AI accounts.') });
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const run = async (key: string, fn: () => Promise<void>) => {
    setBusy(key);
    setMsg(null);
    try {
      await fn();
    } catch (e) {
      setMsg({ kind: 'error', text: errText(e, 'Something went wrong.') });
    } finally {
      setBusy(null);
    }
  };

  const move = (idx: number, dir: -1 | 1) =>
    run(`move-${idx}`, async () => {
      if (!accounts) return;
      const ids = accounts.map((a) => a.id);
      const j = idx + dir;
      [ids[idx], ids[j]] = [ids[j], ids[idx]];
      setAccounts(await api<Account[]>('/api/ai-accounts/order', { method: 'PUT', body: JSON.stringify({ ids }) }));
    });

  const setEnabled = (a: Account, on: boolean) =>
    run(`enable-${a.id}`, async () => {
      const updated = await api<Account>(`/api/ai-accounts/${a.id}/enabled`, { method: 'PUT', body: JSON.stringify({ enabled: on }) });
      setAccounts((prev) => prev?.map((x) => (x.id === a.id ? updated : x)) ?? null);
    });

  const remove = (a: Account) => {
    if (!window.confirm(`Remove ${a.label}? Breno stops using this key right away.`)) return;
    run(`delete-${a.id}`, async () => {
      await api(`/api/ai-accounts/${a.id}`, { method: 'DELETE' });
      await load();
      setMsg({ kind: 'success', text: `${a.label} removed.` });
    });
  };

  const onConnected = async (a: Account) => {
    setAddOpen(false);
    await load();
    setMsg({ kind: 'success', text: `${a.label} connected. Breno tries it before workspace credits.` });
  };

  const active = (accounts ?? []).filter((a) => a.enabled);

  return (
    <div className="space-y-4">
      <p className="text-[13px] text-secondary">Connect Claude, ChatGPT, and API keys. Breno tries them in order, then workspace credits.</p>
      {msg && <Notice kind={msg.kind}>{msg.text}</Notice>}

      <Card className="flex items-start gap-3 p-5">
        <span className="mt-1.5 inline-block h-2 w-2 shrink-0 rounded-full bg-hairline-strong" aria-hidden />
        <div>
          <p className="text-sm font-semibold text-primary">
            {accounts === null ? 'Checking…' : active.length > 0 ? `Using your AI accounts first (${active.length} on)` : 'Using Breno credits'}
          </p>
          <p className="text-xs text-secondary">
            {active.length > 0
              ? `Breno starts with ${active[0].label}. When an account fails or hits its limit, it moves to the next, then to workspace credits.`
              : 'Workspace-wide default. Add an account below to have usage bill to your own provider instead.'}
          </p>
        </div>
      </Card>

      <SectionCard
        title="Your AI accounts"
        description="Breno tries these from the top. When one hits its limit, it uses the next, then Breno credits."
        actions={<Button size="sm" variant="secondary" icon={<Plus size={13} />} onClick={() => setAddOpen(true)}>Add</Button>}
      >
        {accounts === null ? (
          <SkeletonRows rows={1} />
        ) : accounts.length === 0 ? (
          <div className="rounded-[10px] bg-surface-subtle px-4 py-4">
            <p className="flex items-center gap-2 text-[13px] font-semibold text-primary"><Layers size={14} /> No accounts yet</p>
            <p className="mt-0.5 text-xs text-secondary">Add one with the Add button. Until then, Breno uses workspace credits.</p>
          </div>
        ) : (
          <ul className="divide-y divide-hairline">
            {accounts.map((a, i) => (
              <li key={a.id} className="flex flex-wrap items-center gap-3 py-3 first:pt-0 last:pb-0">
                <span className="w-5 text-center text-xs font-semibold text-secondary">{i + 1}</span>
                <IconBubble className="text-[11px] font-bold">{KINDS[a.provider]?.mark ?? 'AI'}</IconBubble>
                <div className="min-w-0 flex-1">
                  <p className="text-[13px] font-semibold text-primary">
                    {a.label}
                    {!a.enabled && <Pill className="ml-2 align-middle">Off</Pill>}
                  </p>
                  <p className="truncate text-xs text-secondary">
                    {KINDS[a.provider]?.name ?? a.provider} · key {a.key_hint}
                    {a.model && ` · ${a.model}`}
                    {a.last_used_at && ` · used ${new Date(a.last_used_at).toLocaleDateString()}`}
                  </p>
                  {a.last_error && (
                    <p className="mt-0.5 text-xs text-primary">
                      <span className="font-semibold">! Last error</span>
                      {a.last_error_at && ` (${new Date(a.last_error_at).toLocaleString()})`}: {a.last_error}
                    </p>
                  )}
                </div>
                <div className="flex items-center gap-1">
                  <button type="button" aria-label="Move up" disabled={i === 0 || !!busy} onClick={() => move(i, -1)}
                    className="flex h-7 w-7 items-center justify-center rounded-full text-secondary hover:bg-surface-subtle hover:text-primary disabled:opacity-30">
                    <ArrowUp size={13} />
                  </button>
                  <button type="button" aria-label="Move down" disabled={i === accounts.length - 1 || !!busy} onClick={() => move(i, 1)}
                    className="flex h-7 w-7 items-center justify-center rounded-full text-secondary hover:bg-surface-subtle hover:text-primary disabled:opacity-30">
                    <ArrowDown size={13} />
                  </button>
                  <Toggle checked={a.enabled} onChange={(v) => setEnabled(a, v)} label={`Use ${a.label}`} disabled={busy === `enable-${a.id}`} />
                  <button type="button" aria-label={`Remove ${a.label}`} onClick={() => remove(a)}
                    className="ml-1 flex h-7 w-7 items-center justify-center rounded-full text-secondary hover:bg-surface-subtle hover:text-primary">
                    <Trash2 size={13} />
                  </button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </SectionCard>

      {(['anthropic', 'openai'] as ProviderKind[]).map((k) => (
        <Card key={k} className="p-5">
          <ConnectForm kind={k} onConnected={onConnected} />
        </Card>
      ))}

      <Modal open={addOpen} onClose={() => setAddOpen(false)} title="Add an AI account" icon={<KeyRound size={15} />} width="max-w-[560px]">
        <div className="space-y-5">
          <Field label="Provider">
            <Select
              ariaLabel="Provider"
              value={addKind}
              onChange={(v) => setAddKind(v as ProviderKind)}
              options={(Object.keys(KINDS) as ProviderKind[]).map((k) => ({ value: k, label: KINDS[k].name }))}
            />
          </Field>
          <ConnectForm key={addKind} kind={addKind} onConnected={onConnected} compact />
        </div>
      </Modal>

      <DefaultModelCard />
      <ModelEndpointsCard />
    </div>
  );
}

/* --------------------------------------------------- connect one account */

function ConnectForm({ kind, onConnected, compact }: { kind: ProviderKind; onConnected: (a: Account) => void; compact?: boolean }) {
  const meta = KINDS[kind];
  const [key, setKey] = useState('');
  const [show, setShow] = useState(false);
  const [label, setLabel] = useState('');
  const [baseUrl, setBaseUrl] = useState('');
  const [model, setModel] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  const submit = async () => {
    setBusy(true);
    setError('');
    try {
      const a = await api<Account>('/api/ai-accounts', {
        method: 'POST',
        body: JSON.stringify({ provider: kind, api_key: key.trim(), label: label.trim(), base_url: baseUrl.trim(), model: model.trim() }),
      });
      setKey('');
      setLabel('');
      setBaseUrl('');
      setModel('');
      onConnected(a);
    } catch (e) {
      setError(errText(e, 'Could not connect this account.'));
    } finally {
      setBusy(false);
    }
  };

  const compat = kind === 'openai_compatible';
  const ready = key.trim() && (!compat || (baseUrl.trim().startsWith('https://') && model.trim()));

  return (
    <div className="space-y-4">
      {!compact && (
        <div className="flex items-start gap-3 border-b border-hairline pb-4">
          <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-[10px] bg-primary text-sm font-bold text-canvas">{meta.mark}</span>
          <div>
            <p className="text-sm font-semibold text-primary">{meta.name}</p>
            <p className="text-xs text-secondary">{meta.blurb}</p>
          </div>
        </div>
      )}
      {compact && <p className="text-xs text-secondary">{meta.blurb}</p>}
      <ol className="space-y-1.5 text-[13px] text-primary">
        <li className="flex gap-2"><span className="text-secondary">1.</span>
          <span>Create a key in the{' '}
            {meta.consoleUrl ? <a href={meta.consoleUrl} target="_blank" rel="noreferrer" className="font-semibold underline">{meta.console}</a> : <span className="font-semibold">{meta.console}</span>}
            {' '}with the account Breno should use</span>
        </li>
        <li className="flex gap-2"><span className="text-secondary">2.</span><span>Paste it below and click <span className="font-semibold">Connect {meta.name}</span></span></li>
        <li className="flex gap-2"><span className="text-secondary">3.</span><span>Breno tests it, stores it encrypted and never shows it again. Usage bills to your provider, not Breno credits.</span></li>
      </ol>
      {error && <Notice kind="error">{error}</Notice>}
      {compat && (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Field label="Base URL"><input className={inputClass} value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} placeholder="https://api.example.com/v1" /></Field>
          <Field label="Model ID"><input className={inputClass} value={model} onChange={(e) => setModel(e.target.value)} placeholder="gemini-2.5-pro" /></Field>
        </div>
      )}
      {compact && (
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
          <Field label="Label (optional)"><input className={inputClass} value={label} onChange={(e) => setLabel(e.target.value)} placeholder={meta.name} maxLength={60} /></Field>
          {!compat && <Field label="Model (optional)"><input className={inputClass} value={model} onChange={(e) => setModel(e.target.value)} placeholder="Provider default" /></Field>}
        </div>
      )}
      <div className="relative">
        <input
          type={show ? 'text' : 'password'}
          className={`${inputClass} pr-16`}
          value={key}
          onChange={(e) => setKey(e.target.value)}
          placeholder={meta.placeholder}
          autoComplete="off"
          aria-label={`${meta.name} API key`}
        />
        <button type="button" onClick={() => setShow(!show)} className="absolute right-3 top-1/2 -translate-y-1/2 text-xs font-semibold text-secondary hover:text-primary">
          {show ? 'Hide' : 'Show'}
        </button>
      </div>
      <Button className="w-full" size="lg" loading={busy} disabled={!ready} onClick={submit}>
        Connect {meta.name}
      </Button>
    </div>
  );
}

/* ------------------------------------------- workspace default (settings/ai) */

function DefaultModelCard() {
  const [ai, setAI] = useState<AIConfig | null>(null);
  const [key, setKey] = useState('');
  const [busy, setBusy] = useState<'save' | 'test' | null>(null);
  const [msg, setMsg] = useState<Msg>(null);

  useEffect(() => {
    api<AIConfig>('/api/settings/ai').then(setAI).catch(() => setAI({}));
  }, []);

  if (!ai) return null;

  const save = async () => {
    setBusy('save');
    setMsg(null);
    try {
      await api('/api/settings/ai', { method: 'PUT', body: JSON.stringify({ ...ai, api_key: key }) });
      setAI({ ...ai, api_key_set: ai.api_key_set || key.length > 0 });
      setKey('');
      setMsg({ kind: 'success', text: 'Saved and applied.' });
    } catch (e) {
      setMsg({ kind: 'error', text: errText(e, 'Save failed.') });
    } finally {
      setBusy(null);
    }
  };

  const test = async () => {
    setBusy('test');
    setMsg(null);
    try {
      const r = await api<{ ok: boolean; message?: string }>('/api/settings/ai/test', {
        method: 'POST',
        body: JSON.stringify({ api_key: key, api_base: ai.api_base || '' }),
      });
      setMsg(r.ok ? { kind: 'success', text: 'Connection works.' } : { kind: 'error', text: r.message || 'Connection failed.' });
    } catch (e) {
      setMsg({ kind: 'error', text: errText(e, 'Connection failed.') });
    } finally {
      setBusy(null);
    }
  };

  const num = (v: string, f: (s: string) => number) => (v === '' ? undefined : f(v));

  return (
    <SectionCard
      icon={<Cpu size={15} />}
      title="Knowledge processing model"
      description="The provider Breno uses to read, embed and connect what you add to your knowledge, plus retrieval tuning."
    >
      <div className="space-y-4">
        {msg && <Notice kind={msg.kind}>{msg.text}</Notice>}
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          <Field label="Provider">
            <Select
              ariaLabel="Provider"
              value={ai.provider || 'qwen'}
              onChange={(v) => setAI({ ...ai, provider: v })}
              options={[
                { value: 'qwen', label: 'Qwen (DashScope)' },
                { value: 'glm', label: 'GLM (Zhipu)' },
                { value: 'openai', label: 'ChatGPT (OpenAI)' },
                { value: 'gemini', label: 'Gemini (OpenAI-compatible endpoint)' },
                { value: 'openai-compatible', label: 'OpenAI-compatible (custom)' },
              ]}
            />
          </Field>
          <Field label="Generation model"><input className={inputClass} value={ai.model || ''} onChange={(e) => setAI({ ...ai, model: e.target.value })} placeholder="qwen-plus" /></Field>
          <Field label="API base URL"><input className={inputClass} value={ai.api_base || ''} onChange={(e) => setAI({ ...ai, api_base: e.target.value })} placeholder="https://dashscope-intl.aliyuncs.com/compatible-mode/v1" /></Field>
          <Field label="Embedding model"><input className={inputClass} value={ai.embedding_model || ''} onChange={(e) => setAI({ ...ai, embedding_model: e.target.value })} placeholder="text-embedding-v3" /></Field>
          <Field label="Retrieval top-K"><input type="number" className={inputClass} value={ai.top_k ?? ''} onChange={(e) => setAI({ ...ai, top_k: num(e.target.value, (s) => parseInt(s, 10) || 0) })} placeholder="8" /></Field>
          <Field label="Minimum confidence (0–1)"><input type="number" step="0.05" min="0" max="1" className={inputClass} value={ai.min_confidence ?? ''} onChange={(e) => setAI({ ...ai, min_confidence: num(e.target.value, (s) => parseFloat(s) || 0) })} placeholder="0.3" /></Field>
          <Field label="API key" hint={ai.api_key_set ? 'A key is saved. Enter a new one to replace it.' : 'Stored on the server; never shown again.'} className="md:col-span-2">
            <input type="password" className={inputClass} value={key} onChange={(e) => setKey(e.target.value)} placeholder={ai.api_key_set ? '•••••••••• (saved)' : 'sk-…'} autoComplete="off" />
          </Field>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button loading={busy === 'save'} onClick={save}>Save and apply</Button>
          <Button variant="secondary" loading={busy === 'test'} onClick={test}>Test connection</Button>
        </div>
      </div>
    </SectionCard>
  );
}

/* ------------------------------------------------- provider registry */

const EMPTY: RegistryProvider = {
  provider_name: '', endpoint: '', model_name: '', embedding_model_name: '',
  temperature: 0.7, max_tokens: 2048, enabled: true, priority: 1, is_default: false, api_key: '',
};

function ModelEndpointsCard() {
  const [list, setList] = useState<RegistryProvider[] | null>(null);
  const [editing, setEditing] = useState<RegistryProvider | null>(null);
  const [isNew, setIsNew] = useState(false);
  const [busy, setBusy] = useState<string | null>(null);
  const [msg, setMsg] = useState<Msg>(null);
  const [modalMsg, setModalMsg] = useState<Msg>(null);

  const load = useCallback(async () => {
    try {
      const d = await api<RegistryProvider[]>('/api/providers');
      setList(Array.isArray(d) ? d : []);
    } catch {
      setList([]);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const save = async () => {
    if (!editing?.provider_name.trim()) {
      setModalMsg({ kind: 'error', text: 'Provider name is required.' });
      return;
    }
    setBusy('save');
    setModalMsg(null);
    try {
      await api('/api/providers', { method: 'POST', body: JSON.stringify(editing) });
      setEditing(null);
      setMsg({ kind: 'success', text: 'Model endpoint saved.' });
      load();
    } catch (e) {
      setModalMsg({ kind: 'error', text: errText(e, 'Save failed.') });
    } finally {
      setBusy(null);
    }
  };

  const test = async () => {
    if (!editing) return;
    setBusy('test');
    setModalMsg(null);
    try {
      const body = editing.api_key
        ? { api_key: editing.api_key, endpoint: editing.endpoint }
        : { provider_name: editing.provider_name, endpoint: editing.endpoint };
      const r = await api<{ ok: boolean; message?: string }>('/api/providers/test', { method: 'POST', body: JSON.stringify(body) });
      setModalMsg(r.ok ? { kind: 'success', text: 'Connection works.' } : { kind: 'error', text: r.message || 'Connection failed.' });
    } catch (e) {
      setModalMsg({ kind: 'error', text: errText(e, 'Connection failed.') });
    } finally {
      setBusy(null);
    }
  };

  const remove = async (name: string) => {
    if (!window.confirm(`Delete the "${name}" endpoint?`)) return;
    setBusy(`delete-${name}`);
    try {
      await api(`/api/providers/${encodeURIComponent(name)}`, { method: 'DELETE' });
      setMsg({ kind: 'success', text: `${name} deleted.` });
      load();
    } catch (e) {
      setMsg({ kind: 'error', text: errText(e, 'Delete failed.') });
    } finally {
      setBusy(null);
    }
  };

  const set = <K extends keyof RegistryProvider>(k: K, v: RegistryProvider[K]) => editing && setEditing({ ...editing, [k]: v });

  return (
    <SectionCard
      icon={<Layers size={15} />}
      title="Model endpoints"
      description="Bring your own models from any OpenAI-compatible endpoint (OpenAI, Azure, Ollama, Qwen, GLM). Mark one as the default; lower priority is tried first."
      actions={<Button size="sm" variant="secondary" icon={<Plus size={13} />} onClick={() => { setEditing({ ...EMPTY }); setIsNew(true); setModalMsg(null); }}>Add endpoint</Button>}
    >
      {msg && <Notice kind={msg.kind} className="mb-3">{msg.text}</Notice>}
      {list === null ? (
        <SkeletonRows rows={1} />
      ) : list.length === 0 ? (
        <p className="text-xs text-secondary">No endpoints yet. The server&apos;s configured default is used until you add one.</p>
      ) : (
        <ul className="divide-y divide-hairline">
          {list.map((p) => (
            <li key={p.provider_name} className="flex flex-wrap items-center gap-3 py-3 first:pt-0 last:pb-0">
              <div className="min-w-0 flex-1">
                <p className="flex items-center gap-2 text-[13px] font-semibold text-primary">
                  {p.provider_name}
                  {p.is_default && <Pill><Star size={10} /> Default</Pill>}
                  <Pill>{p.enabled ? <><Check size={10} /> On</> : 'Off'}</Pill>
                </p>
                <p className="truncate text-xs text-secondary">
                  {p.model_name || 'no model'} · {p.api_key_set ? 'key saved' : 'no key'} · priority {p.priority}
                </p>
              </div>
              <Button size="sm" variant="secondary" onClick={() => { setEditing({ ...p, api_key: '' }); setIsNew(false); setModalMsg(null); }}>Edit</Button>
              <Button size="sm" variant="ghost" icon={<Trash2 size={12} />} loading={busy === `delete-${p.provider_name}`} onClick={() => remove(p.provider_name)}>Delete</Button>
            </li>
          ))}
        </ul>
      )}

      <Modal
        open={!!editing}
        onClose={() => setEditing(null)}
        title={isNew ? 'Add model endpoint' : `Edit ${editing?.provider_name}`}
        icon={<Cpu size={15} />}
        width="max-w-[640px]"
        footer={
          <>
            <Button variant="secondary" loading={busy === 'test'} onClick={test}>Test connection</Button>
            <Button loading={busy === 'save'} onClick={save}>Save endpoint</Button>
          </>
        }
      >
        {editing && (
          <div className="space-y-4">
            {modalMsg && <Notice kind={modalMsg.kind}>{modalMsg.text}</Notice>}
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <Field label="Name" hint="e.g. openai, ollama, qwen">
                <input className={inputClass} value={editing.provider_name} disabled={!isNew} onChange={(e) => set('provider_name', e.target.value)} placeholder="openai" />
              </Field>
              <Field label="Model"><input className={inputClass} value={editing.model_name} onChange={(e) => set('model_name', e.target.value)} placeholder="gpt-4o" /></Field>
              <Field label="API base URL"><input className={inputClass} value={editing.endpoint} onChange={(e) => set('endpoint', e.target.value)} placeholder="https://api.openai.com/v1" /></Field>
              <Field label="Embedding model"><input className={inputClass} value={editing.embedding_model_name} onChange={(e) => set('embedding_model_name', e.target.value)} placeholder="text-embedding-3-small" /></Field>
              <Field label="API key" hint={editing.api_key_set ? 'A key is saved. Enter a new one to replace it.' : 'Stored encrypted; never shown after saving.'}>
                <input type="password" className={inputClass} value={editing.api_key || ''} onChange={(e) => set('api_key', e.target.value)} placeholder={editing.api_key_set ? '•••••••• (saved)' : 'sk-…'} autoComplete="off" />
              </Field>
              <Field label="Temperature"><input type="number" step="0.1" min="0" max="2" className={inputClass} value={editing.temperature} onChange={(e) => set('temperature', parseFloat(e.target.value) || 0)} /></Field>
              <Field label="Max tokens"><input type="number" className={inputClass} value={editing.max_tokens} onChange={(e) => set('max_tokens', parseInt(e.target.value, 10) || 0)} /></Field>
              <Field label="Priority" hint="Lower is tried first"><input type="number" className={inputClass} value={editing.priority} onChange={(e) => set('priority', parseInt(e.target.value, 10) || 1)} /></Field>
            </div>
            <div className="flex flex-wrap items-center gap-6">
              <label className="flex items-center gap-2 text-[13px] text-primary">
                <Toggle checked={editing.enabled} onChange={(v) => set('enabled', v)} label="Enabled" /> Enabled
              </label>
              <label className="flex items-center gap-2 text-[13px] text-primary">
                <Toggle checked={editing.is_default} onChange={(v) => set('is_default', v)} label="Default endpoint" /> Default endpoint
              </label>
            </div>
          </div>
        )}
      </Modal>
    </SectionCard>
  );
}
