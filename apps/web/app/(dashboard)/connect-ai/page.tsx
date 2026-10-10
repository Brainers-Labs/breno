'use client';

import Link from 'next/link';
import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { AppWindow, Check, Copy, KeyRound, Plug, Plus, ShieldCheck, Trash2, Users } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, Field, IconBubble, Modal, Notice, PageContainer, PageHeader, Pill, PillTabs, SectionCard, Select,
  SkeletonRows, Toggle, api, inputClass,
} from '@/components/page/primitives';
import { useAuth } from '@/contexts/auth-context';
import { isWorkspaceAdmin } from '@/lib/auth';

/* ------------------------------------------------------------------ types */

interface Token {
  id: string;
  name: string;
  scopes: string[];
  created_at: string;
  expires_at?: string | null;
  last_used_at?: string | null;
  owner_email?: string;
}

// An app the user authorized over OAuth (Claude.ai / ChatGPT connectors).
interface Grant {
  id: string;
  client_name: string;
  redirect_host: string;
  workspace_name: string;
  scopes: string[];
  created_at: string;
  last_used_at?: string | null;
}

type Msg = { kind: 'error' | 'success'; text: string } | null;
type Client = 'claude' | 'chatgpt' | 'claude-code' | 'cursor' | 'http';

const SCOPES = [
  { id: 'read', label: 'Read', desc: 'Search, read and list your knowledge and connected sources' },
  { id: 'ask', label: 'Ask', desc: 'Grounded answers with citations from your knowledge' },
  { id: 'export', label: 'Export', desc: 'Download portable knowledge bundles' },
  { id: 'write', label: 'Write', desc: 'Save notes and links into your knowledge, owned by you' },
];
const TTL = [
  { value: '0', label: 'Never expires' },
  { value: '30', label: '30 days' },
  { value: '90', label: '90 days' },
  { value: '365', label: '1 year' },
];
const PLACEHOLDER = '<your token>';

// Plain-language names for what an authorized app may do (matches the
// consent screen).
const GRANT_SCOPE_LABELS: Record<string, string> = {
  read: 'Search and read',
  ask: 'Ask questions',
  export: 'Export',
  write: 'Add notes and links',
};

const errText = (e: unknown, f: string) => (e instanceof Error ? e.message : f);

// The external MCP endpoint lives on the Go API. When the API is on its own
// origin (NEXT_PUBLIC_API_URL) clients must call it there; otherwise the app
// and API share an origin.
function apiOrigin(): string {
  const raw = (process.env.NEXT_PUBLIC_API_URL || '').trim().replace(/\/+$/, '').replace(/\/api\/v1$/, '');
  return raw || (typeof window !== 'undefined' ? window.location.origin : '');
}

function mcpEndpoint(): string {
  return `${apiOrigin()}/api/v1/mcp/external`;
}

// The URL Claude.ai / ChatGPT connectors take: the MCP endpoint at the API
// root. They discover Breno's OAuth sign-in from it, so no token is pasted.
function remoteMcpUrl(): string {
  return `${apiOrigin()}/mcp`;
}

/* ---------------------------------------------------------- small pieces */

function useCopy() {
  const [copied, setCopied] = useState<string | null>(null);
  const copy = (text: string, key: string) => {
    navigator.clipboard?.writeText(text);
    setCopied(key);
    setTimeout(() => setCopied(null), 1500);
  };
  return { copied, copy };
}

function CodeBlock({ code, label }: { code: string; label: string }) {
  const { copied, copy } = useCopy();
  return (
    <div className="overflow-hidden rounded-[10px] border border-hairline">
      <div className="flex items-center justify-between border-b border-hairline bg-surface-subtle px-3 py-1.5">
        <span className="text-[11px] font-medium text-secondary">{label}</span>
        <button type="button" onClick={() => copy(code, 'c')} className="flex items-center gap-1 text-[11px] font-semibold text-primary hover:opacity-80">
          {copied ? <Check size={12} /> : <Copy size={12} />}
          {copied ? 'Copied' : 'Copy'}
        </button>
      </div>
      <pre className="overflow-x-auto bg-surface px-3 py-3 font-mono text-[12px] leading-relaxed text-primary">{code}</pre>
    </div>
  );
}

function Steps({ items }: { items: React.ReactNode[] }) {
  return (
    <ol className="space-y-1.5 text-[13px] text-primary">
      {items.map((it, i) => (
        <li key={i} className="flex gap-2">
          <span className="text-secondary">{i + 1}.</span>
          <span>{it}</span>
        </li>
      ))}
    </ol>
  );
}

/* ------------------------------------------------------------------ page */

function ConnectAI() {
  const { user } = useAuth();
  const admin = isWorkspaceAdmin(user);
  const [endpoint, setEndpoint] = useState('/api/v1/mcp/external');
  const [remoteUrl, setRemoteUrl] = useState('/mcp');
  const [grants, setGrants] = useState<Grant[] | null>(null);
  const [tokens, setTokens] = useState<Token[] | null>(null);
  const [allKeys, setAllKeys] = useState<Token[] | null>(null);
  const [fresh, setFresh] = useState<{ name: string; token: string } | null>(null);
  const [msg, setMsg] = useState<Msg>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [client, setClient] = useState<Client>('claude');
  const { copied, copy } = useCopy();

  useEffect(() => {
    setEndpoint(mcpEndpoint());
    setRemoteUrl(remoteMcpUrl());
  }, []);

  const loadGrants = useCallback(async () => {
    try {
      const d = await api<{ grants: Grant[] }>('/api/oauth/grants');
      setGrants(d.grants ?? []);
    } catch {
      setGrants([]);
    }
  }, []);

  useEffect(() => {
    loadGrants();
  }, [loadGrants]);

  const revokeGrant = async (g: Grant) => {
    if (!window.confirm(`Disconnect "${g.client_name}"? It loses access to ${g.workspace_name} immediately.`)) return;
    setBusy(g.id);
    setMsg(null);
    try {
      await api(`/api/oauth/grants/${g.id}`, { method: 'DELETE' });
      setMsg({ kind: 'success', text: `"${g.client_name}" disconnected.` });
      await loadGrants();
    } catch (e) {
      setMsg({ kind: 'error', text: errText(e, 'Could not disconnect the app.') });
    } finally {
      setBusy(null);
    }
  };

  const loadMine = useCallback(async () => {
    try {
      const d = await api<{ tokens: Token[] }>('/api/mcp/tokens');
      setTokens(d.tokens ?? []);
    } catch (e) {
      setTokens([]);
      setMsg({ kind: 'error', text: errText(e, 'Could not load your tokens.') });
    }
  }, []);

  const loadAll = useCallback(async () => {
    if (!admin) return;
    try {
      const d = await api<{ tokens: Token[] }>('/api/api-keys');
      setAllKeys(d.tokens ?? []);
    } catch {
      setAllKeys([]);
    }
  }, [admin]);

  useEffect(() => {
    loadMine();
  }, [loadMine]);
  useEffect(() => {
    loadAll();
  }, [loadAll]);

  const revoke = async (t: Token, adminRevoke: boolean) => {
    if (!window.confirm(`Revoke "${t.name}"? Any tool using it loses access immediately.`)) return;
    setBusy(t.id);
    setMsg(null);
    try {
      await api(adminRevoke ? `/api/api-keys/${t.id}` : `/api/mcp/tokens/${t.id}`, { method: 'DELETE' });
      setMsg({ kind: 'success', text: `"${t.name}" revoked.` });
      await Promise.all([loadMine(), loadAll()]);
    } catch (e) {
      setMsg({ kind: 'error', text: errText(e, 'Could not revoke the token.') });
    } finally {
      setBusy(null);
    }
  };

  const token = fresh?.token ?? PLACEHOLDER;

  const snippets = useMemo(() => {
    const desktop = JSON.stringify(
      {
        mcpServers: {
          breno: {
            command: 'npx',
            args: ['-y', 'mcp-remote', endpoint, '--header', 'Authorization:${BRENO_AUTH}'],
            env: { BRENO_AUTH: `Bearer ${token}` },
          },
        },
      },
      null,
      2,
    );
    const cursor = JSON.stringify(
      { mcpServers: { breno: { url: endpoint, headers: { Authorization: `Bearer ${token}` } } } },
      null,
      2,
    );
    const code = `claude mcp add --transport http breno ${endpoint} \\\n  --header "Authorization: Bearer ${token}"`;
    const http = `curl -s ${endpoint} \\\n  -H "Authorization: Bearer ${token}" \\\n  -H "Content-Type: application/json" \\\n  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'`;
    return { desktop, cursor, code, http };
  }, [endpoint, token]);

  const isExpired = (t: Token) => !!t.expires_at && new Date(t.expires_at) < new Date();

  const tokenRow = (t: Token, adminRevoke: boolean) => (
    <li key={t.id} className="flex flex-wrap items-center gap-3 py-3 first:pt-0 last:pb-0">
      <IconBubble><KeyRound size={14} /></IconBubble>
      <div className="min-w-0 flex-1">
        <p className="flex flex-wrap items-center gap-1.5 text-[13px] font-semibold text-primary">
          {t.name}
          {t.scopes.map((s) => <Pill key={s}>{SCOPES.find((x) => x.id === s)?.label ?? s}</Pill>)}
          {isExpired(t) && <Pill>! Expired</Pill>}
        </p>
        <p className="text-xs text-secondary">
          {t.owner_email && `${t.owner_email} · `}
          created {new Date(t.created_at).toLocaleDateString()} ·{' '}
          {t.last_used_at ? `last used ${new Date(t.last_used_at).toLocaleDateString()}` : 'never used'}
          {t.expires_at && !isExpired(t) && ` · expires ${new Date(t.expires_at).toLocaleDateString()}`}
        </p>
      </div>
      <Button size="sm" variant="danger" icon={<Trash2 size={12} />} loading={busy === t.id} onClick={() => revoke(t, adminRevoke)}>
        Revoke
      </Button>
    </li>
  );

  const CLIENTS: { value: Client; label: string }[] = [
    { value: 'claude', label: 'Claude.ai & Desktop' },
    { value: 'chatgpt', label: 'ChatGPT' },
    { value: 'claude-code', label: 'Claude Code' },
    { value: 'cursor', label: 'Cursor' },
    { value: 'http', label: 'API' },
  ];
  const usesOAuth = client === 'claude' || client === 'chatgpt';

  return (
    <PageContainer width="narrow">
      <PageHeader
        title="Connect AI"
        description="Use your knowledge in Claude, ChatGPT, Cursor and any MCP-compatible tool."
        actions={<Button icon={<Plus size={14} />} onClick={() => setCreateOpen(true)}>New token</Button>}
      />

      <div className="space-y-4">
        {msg && <Notice kind={msg.kind}>{msg.text}</Notice>}

        {fresh && (
          <Card className="space-y-3 p-5">
            <Notice kind="success">
              &ldquo;{fresh.name}&rdquo; created. Copy it now: Breno never shows it again. The setup steps below already include it.
            </Notice>
            <div className="flex items-center gap-2 rounded-[10px] border border-hairline bg-surface-subtle px-3 py-2">
              <code className="flex-1 break-all font-mono text-[12px] text-primary">{fresh.token}</code>
              <Button size="sm" variant="secondary" icon={copied === 'fresh' ? <Check size={12} /> : <Copy size={12} />} onClick={() => copy(fresh.token, 'fresh')}>
                {copied === 'fresh' ? 'Copied' : 'Copy'}
              </Button>
            </div>
            <div className="flex justify-end">
              <Button size="sm" variant="ghost" onClick={() => setFresh(null)}>I&apos;ve saved it</Button>
            </div>
          </Card>
        )}

        <SectionCard
          icon={<Plug size={15} />}
          title="Your Breno MCP server"
          description="Any tool that speaks the Model Context Protocol over HTTP can read and ask your knowledge here. A token only ever reaches this workspace."
        >
          <div className="flex items-center gap-2 rounded-[10px] border border-hairline bg-surface-subtle px-3 py-2">
            <code className="flex-1 truncate font-mono text-[12px] text-primary">{endpoint}</code>
            <button type="button" onClick={() => copy(endpoint, 'endpoint')} className="text-secondary hover:text-primary" aria-label="Copy endpoint">
              {copied === 'endpoint' ? <Check size={14} /> : <Copy size={14} />}
            </button>
          </div>
        </SectionCard>

        <SectionCard
          icon={<ShieldCheck size={15} />}
          title="Set up your tool"
          description={
            usesOAuth
              ? 'Paste one URL and sign in with Breno. No token to copy.'
              : fresh
                ? 'Your new token is filled in below.'
                : 'Create a token first, then paste it where you see <your token>.'
          }
        >
          <PillTabs items={CLIENTS} value={client} onChange={setClient} className="mb-4" />
          {client === 'claude' && (
            <div className="space-y-3">
              <Steps
                items={[
                  <>In Claude (claude.ai or the desktop app), open <span className="font-semibold">Settings → Connectors</span> and choose <span className="font-semibold">Add custom connector</span>.</>,
                  <>Name it <span className="font-semibold">Breno</span> and paste this URL as the remote MCP server URL:</>,
                  <>Select <span className="font-semibold">Connect</span>. Sign in to Breno if asked, pick the workspace and what Claude may do, then approve.</>,
                ]}
              />
              <CodeBlock label="Remote MCP server URL" code={remoteUrl} />
              <p className="text-xs text-secondary">
                Connectors added on claude.ai also appear in Claude Desktop and mobile. You can disconnect Claude anytime under
                {' '}<span className="font-semibold text-primary">Apps you&apos;ve authorized</span> below.
              </p>
              <details className="rounded-[10px] border border-hairline px-3 py-2">
                <summary className="cursor-pointer text-[13px] font-semibold text-primary">Prefer a config file with a token?</summary>
                <div className="mt-3 space-y-3">
                  <Steps
                    items={[
                      <>Open <span className="font-semibold">Settings → Developer → Edit Config</span> in Claude Desktop.</>,
                      <>Add Breno to <code className="font-mono text-[12px]">claude_desktop_config.json</code> (needs Node.js for <code className="font-mono text-[12px]">npx</code>), then restart Claude Desktop.</>,
                    ]}
                  />
                  <CodeBlock label="claude_desktop_config.json" code={snippets.desktop} />
                </div>
              </details>
            </div>
          )}
          {client === 'chatgpt' && (
            <div className="space-y-3">
              <Steps
                items={[
                  <>In ChatGPT, open <span className="font-semibold">Settings → Apps &amp; Connectors</span>. If creating connectors is off, turn on <span className="font-semibold">Developer mode</span> under <span className="font-semibold">Advanced settings</span> (your plan or admin may need to allow it).</>,
                  <>Choose <span className="font-semibold">Create</span>, name it <span className="font-semibold">Breno</span>, paste this URL as the MCP server URL and pick <span className="font-semibold">OAuth</span> for authentication.</>,
                  <>Sign in to Breno when ChatGPT asks, choose the workspace and permissions, then approve.</>,
                ]}
              />
              <CodeBlock label="MCP server URL" code={remoteUrl} />
              <p className="text-[13px] text-secondary">
                Rather take a copy with you? Download your knowledge from{' '}
                <Link href="/export" className="font-semibold text-primary underline">Export</Link>.
              </p>
            </div>
          )}
          {client === 'claude-code' && (
            <div className="space-y-3">
              <Steps items={['Run this in your terminal.', <>Check it with <code className="font-mono text-[12px]">claude mcp list</code>.</>]} />
              <CodeBlock label="Terminal" code={snippets.code} />
            </div>
          )}
          {client === 'cursor' && (
            <div className="space-y-3">
              <Steps
                items={[
                  <>Open <span className="font-semibold">Cursor Settings → MCP → Add new global MCP server</span>, or edit <code className="font-mono text-[12px]">~/.cursor/mcp.json</code>.</>,
                  'Add Breno and save. It shows a green dot when connected.',
                ]}
              />
              <CodeBlock label="~/.cursor/mcp.json" code={snippets.cursor} />
              <p className="text-xs text-secondary">The same snippet works in Windsurf, VS Code and other tools that accept a URL with headers.</p>
            </div>
          )}
          {client === 'http' && (
            <div className="space-y-3">
              <p className="text-[13px] text-primary">
                The endpoint is plain JSON-RPC over HTTPS, so scripts and backends can call it directly with a token as their API key. List the available tools, then call them with <code className="font-mono text-[12px]">tools/call</code>.
              </p>
              <CodeBlock label="curl" code={snippets.http} />
            </div>
          )}
        </SectionCard>

        <SectionCard
          icon={<AppWindow size={15} />}
          title="Apps you've authorized"
          description="Apps you connected by signing in with Breno, such as Claude.ai or ChatGPT. Each one reaches only the workspace you picked."
        >
          {grants === null ? (
            <SkeletonRows rows={1} />
          ) : grants.length === 0 ? (
            <p className="text-xs text-secondary">No apps yet. Add Breno to Claude.ai or ChatGPT with the URL above.</p>
          ) : (
            <ul className="divide-y divide-hairline">
              {grants.map((g) => (
                <li key={g.id} className="flex flex-wrap items-center gap-3 py-3 first:pt-0 last:pb-0">
                  <IconBubble><AppWindow size={14} /></IconBubble>
                  <div className="min-w-0 flex-1">
                    <p className="flex flex-wrap items-center gap-1.5 text-[13px] font-semibold text-primary">
                      {g.client_name}
                      {g.scopes.map((s) => <Pill key={s}>{GRANT_SCOPE_LABELS[s] ?? s}</Pill>)}
                    </p>
                    <p className="text-xs text-secondary">
                      {g.workspace_name} · {g.redirect_host} · authorized {new Date(g.created_at).toLocaleDateString()} ·{' '}
                      {g.last_used_at ? `last used ${new Date(g.last_used_at).toLocaleDateString()}` : 'not used yet'}
                    </p>
                  </div>
                  <Button size="sm" variant="danger" icon={<Trash2 size={12} />} loading={busy === g.id} onClick={() => revokeGrant(g)}>
                    Revoke
                  </Button>
                </li>
              ))}
            </ul>
          )}
        </SectionCard>

        <SectionCard
          icon={<KeyRound size={15} />}
          title="Your access tokens"
          description="Tokens double as API keys. Each is scoped, revocable and shown only once."
          actions={<Button size="sm" variant="secondary" icon={<Plus size={13} />} onClick={() => setCreateOpen(true)}>New token</Button>}
        >
          {tokens === null ? (
            <SkeletonRows rows={1} />
          ) : tokens.length === 0 ? (
            <p className="text-xs text-secondary">No tokens yet. Create one to connect a tool.</p>
          ) : (
            <ul className="divide-y divide-hairline">{tokens.map((t) => tokenRow(t, false))}</ul>
          )}
        </SectionCard>

        {admin && (
          <SectionCard
            icon={<Users size={15} />}
            title="All workspace keys"
            description="Every active token anyone in this workspace has created. Revoke any of them here."
          >
            {allKeys === null ? (
              <SkeletonRows rows={1} />
            ) : allKeys.length === 0 ? (
              <p className="text-xs text-secondary">No one in this workspace has created a token yet.</p>
            ) : (
              <ul className="divide-y divide-hairline">{allKeys.map((t) => tokenRow(t, true))}</ul>
            )}
          </SectionCard>
        )}
      </div>

      <CreateTokenModal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        onCreated={(name, tok) => {
          setFresh({ name, token: tok });
          setCreateOpen(false);
          setMsg(null);
          loadMine();
          loadAll();
        }}
      />
    </PageContainer>
  );
}

/* -------------------------------------------------------- create modal */

function CreateTokenModal({
  open,
  onClose,
  onCreated,
}: {
  open: boolean;
  onClose: () => void;
  onCreated: (name: string, token: string) => void;
}) {
  const [name, setName] = useState('');
  const [scopes, setScopes] = useState<string[]>(['read', 'ask']);
  const [ttl, setTtl] = useState('90');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (open) {
      setName('');
      setScopes(['read', 'ask']);
      setTtl('90');
      setError('');
    }
  }, [open]);

  const create = async () => {
    setBusy(true);
    setError('');
    try {
      const d = await api<{ token: string; name: string }>('/api/mcp/tokens', {
        method: 'POST',
        body: JSON.stringify({ name: name.trim(), scopes, ttl_days: Number(ttl) }),
      });
      if (!d.token) throw new Error('The server did not return a token.');
      onCreated(d.name || name.trim(), d.token);
    } catch (e) {
      setError(errText(e, 'Could not create the token.'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <Modal
      open={open}
      onClose={onClose}
      icon={<KeyRound size={15} />}
      title="New access token"
      description="Give it the name of the tool that will use it."
      width="max-w-[500px]"
      footer={
        <>
          <Button variant="secondary" onClick={onClose}>Cancel</Button>
          <Button loading={busy} disabled={!name.trim() || scopes.length === 0} onClick={create}>Create token</Button>
        </>
      }
    >
      <div className="space-y-5">
        {error && <Notice kind="error">{error}</Notice>}
        <Field label="Name" htmlFor="token-name">
          <input id="token-name" className={inputClass} value={name} onChange={(e) => setName(e.target.value)} placeholder="Claude Desktop" maxLength={80} autoFocus />
        </Field>
        <Field label="What it can do">
          <div className="space-y-2.5">
            {SCOPES.map((s) => (
              <div key={s.id} className="flex items-center justify-between gap-4">
                <div>
                  <p className="text-[13px] font-semibold text-primary">{s.label}</p>
                  <p className="text-xs text-secondary">{s.desc}</p>
                </div>
                <Toggle
                  checked={scopes.includes(s.id)}
                  onChange={(on) => setScopes((prev) => (on ? [...prev, s.id] : prev.filter((x) => x !== s.id)))}
                  label={s.label}
                />
              </div>
            ))}
          </div>
        </Field>
        <Field label="Expires">
          <Select ariaLabel="Expiry" value={ttl} onChange={setTtl} options={TTL} />
        </Field>
      </div>
    </Modal>
  );
}

export default function ConnectAIPage() {
  return (
    <DashboardLayout title="Connect AI" bare>
      <ConnectAI />
    </DashboardLayout>
  );
}
