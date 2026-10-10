'use client';

import React, { Suspense, useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'next/navigation';
import { ArrowLeftRight, Building2, ExternalLink, Loader2, ShieldCheck } from 'lucide-react';
import { Button, Card, Field, Notice, Select, Toggle } from '@/components/page/primitives';

/* The OAuth consent screen. A remote MCP client (Claude.ai / Claude Desktop
   custom connector, ChatGPT connector) has sent the browser through Breno's
   /oauth/authorize; the API parked the request and redirected here with an
   opaque handle. Middleware has already made sure there's a session (login
   comes back here with the full query). Approve / Deny go through the BFF
   with the session cookie plus the nonce the server issued for this request. */

interface ConsentScope {
  id: string;
  label: string;
  description: string;
}

interface ConsentWorkspace {
  id: string;
  name: string;
  role: string;
  is_active: boolean;
}

interface ConsentRequest {
  client_name: string;
  client_uri?: string;
  redirect_uri: string;
  redirect_host: string;
  resource: string;
  scopes: ConsentScope[];
  workspaces: ConsentWorkspace[];
  nonce: string;
  expires_at: string;
}

type LoadState =
  | { kind: 'loading' }
  | { kind: 'ready'; data: ConsentRequest }
  | { kind: 'gone' }
  | { kind: 'error'; message: string };

function loginRedirect() {
  const here = `${window.location.pathname}${window.location.search}`;
  window.location.replace(`/login?redirect=${encodeURIComponent(here)}`);
}

async function fetchConsent(handle: string): Promise<Response> {
  const url = `/api/oauth/consent?request=${encodeURIComponent(handle)}`;
  let res = await fetch(url, { cache: 'no-store' });
  if (res.status === 401) {
    // The 15-minute access token may simply have lapsed; renew once.
    const refreshed = await fetch('/api/auth/refresh', { method: 'POST' }).catch(() => null);
    if (refreshed?.ok) res = await fetch(url, { cache: 'no-store' });
  }
  return res;
}

function ConsentScreen() {
  const params = useSearchParams();
  const handle = params.get('request') || '';
  const [state, setState] = useState<LoadState>({ kind: 'loading' });
  const [orgId, setOrgId] = useState('');
  const [scopes, setScopes] = useState<string[]>([]);
  const [busy, setBusy] = useState<'approve' | 'deny' | null>(null);
  const [error, setError] = useState('');

  const load = useCallback(async () => {
    if (!handle) {
      setState({ kind: 'gone' });
      return;
    }
    try {
      const res = await fetchConsent(handle);
      if (res.status === 401) {
        loginRedirect();
        return;
      }
      const body = await res.json().catch(() => ({}));
      if (res.status === 404) {
        setState({ kind: 'gone' });
        return;
      }
      if (!res.ok || body?.success === false) {
        setState({ kind: 'error', message: body?.error?.message || 'Could not load this request.' });
        return;
      }
      const data = body.data as ConsentRequest;
      setState({ kind: 'ready', data });
      setScopes((prev) => (prev.length ? prev.filter((s) => data.scopes.some((x) => x.id === s)) : data.scopes.map((s) => s.id)));
      setOrgId((prev) => prev || data.workspaces.find((w) => w.is_active)?.id || data.workspaces[0]?.id || '');
    } catch {
      setState({ kind: 'error', message: 'Could not reach Breno. Check your connection and reload.' });
    }
  }, [handle]);

  useEffect(() => {
    load();
  }, [load]);

  const decide = async (approve: boolean) => {
    if (state.kind !== 'ready') return;
    setBusy(approve ? 'approve' : 'deny');
    setError('');
    try {
      const res = await fetch('/api/oauth/consent', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ request: handle, approve, nonce: state.data.nonce, org_id: orgId, scopes }),
      });
      if (res.status === 401) {
        loginRedirect();
        return;
      }
      const body = await res.json().catch(() => ({}));
      if (res.status === 404) {
        setState({ kind: 'gone' });
        return;
      }
      if (res.status === 403 && body?.error?.code === 'OAUTH_CONSENT_CHECK_FAILED') {
        // The page was opened twice; pick up the current nonce and try again.
        await load();
        setError('This page was out of date. Review the request and choose again.');
        setBusy(null);
        return;
      }
      const to: string | undefined = body?.data?.redirect_to;
      if (!res.ok || !to) {
        setError(body?.error?.message || 'Could not record your decision.');
        setBusy(null);
        return;
      }
      window.location.assign(to);
    } catch {
      setError('Could not reach Breno. Try again.');
      setBusy(null);
    }
  };

  return (
    <div className="flex min-h-screen w-full items-center justify-center bg-canvas px-4 py-10">
      <div className="w-full max-w-[460px]">
        <div className="mb-6 flex items-center justify-center gap-2.5">
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img src="/favicon.png" alt="" className="h-8 w-8 rounded-[10px]" />
          <span className="text-[15px] font-semibold text-primary">Breno</span>
        </div>

        {state.kind === 'loading' && (
          <Card className="flex items-center justify-center gap-2 p-10 text-sm text-secondary">
            <Loader2 size={16} className="animate-spin" /> Loading the request…
          </Card>
        )}

        {state.kind === 'gone' && (
          <Card className="space-y-2 p-6">
            <h1 className="text-[17px] font-semibold text-primary">This request has expired</h1>
            <p className="text-[13px] leading-relaxed text-secondary">
              It was already used, timed out, or the link is incomplete. Go back to the app you were connecting and start again.
            </p>
          </Card>
        )}

        {state.kind === 'error' && (
          <Card className="space-y-3 p-6">
            <Notice kind="error">{state.message}</Notice>
            <Button variant="secondary" onClick={() => { setState({ kind: 'loading' }); load(); }}>Try again</Button>
          </Card>
        )}

        {state.kind === 'ready' && (
          <Card className="overflow-hidden">
            <div className="border-b border-hairline px-6 py-5">
              <div className="mb-3 flex h-9 w-9 items-center justify-center rounded-full bg-surface-subtle text-primary">
                <ArrowLeftRight size={16} />
              </div>
              <h1 className="text-[19px] font-semibold leading-snug text-primary">
                {state.data.client_name} wants to use your Breno knowledge
              </h1>
              <p className="mt-1.5 text-[13px] leading-relaxed text-secondary">
                After you choose, you&apos;ll go back to{' '}
                <span className="font-semibold text-primary">{state.data.redirect_host}</span>.
                {state.data.client_uri && (
                  <>
                    {' '}
                    <a href={state.data.client_uri} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-0.5 font-semibold text-primary underline">
                      About this app <ExternalLink size={11} />
                    </a>
                  </>
                )}
              </p>
            </div>

            <div className="space-y-5 px-6 py-5">
              {error && <Notice kind="error">{error}</Notice>}

              <Field label="Workspace">
                {state.data.workspaces.length === 0 ? (
                  <Notice kind="error">You don&apos;t belong to a workspace this app could use.</Notice>
                ) : state.data.workspaces.length === 1 ? (
                  <div className="flex items-center gap-2 rounded-[10px] border border-hairline bg-surface-subtle px-3 py-2 text-[13px] text-primary">
                    <Building2 size={14} className="text-secondary" />
                    {state.data.workspaces[0].name}
                  </div>
                ) : (
                  <Select
                    ariaLabel="Workspace"
                    value={orgId}
                    onChange={setOrgId}
                    options={state.data.workspaces.map((w) => ({ value: w.id, label: w.name }))}
                  />
                )}
              </Field>

              <Field label="It will be able to" hint="Turn off anything you don't want to allow.">
                <div className="space-y-3">
                  {state.data.scopes.map((s) => (
                    <div key={s.id} className="flex items-center justify-between gap-4">
                      <div>
                        <p className="text-[13px] font-semibold text-primary">{s.label}</p>
                        {s.description && <p className="text-xs text-secondary">{s.description}</p>}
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

              <div className="flex items-start gap-2 rounded-[10px] bg-surface-subtle px-3 py-2.5 text-xs leading-relaxed text-secondary">
                <ShieldCheck size={14} className="mt-px shrink-0 text-primary" />
                <span>
                  It only sees what you can see in this workspace. Breno doesn&apos;t verify third-party apps, so only
                  continue if you started connecting this one yourself. Disconnect it anytime from Connect AI.
                </span>
              </div>
            </div>

            <div className="flex items-center justify-end gap-2 border-t border-hairline px-6 py-4">
              <Button variant="secondary" loading={busy === 'deny'} disabled={busy !== null} onClick={() => decide(false)}>
                Deny
              </Button>
              <Button
                loading={busy === 'approve'}
                disabled={busy !== null || !orgId || scopes.length === 0}
                onClick={() => decide(true)}
              >
                Approve
              </Button>
            </div>
          </Card>
        )}
      </div>
    </div>
  );
}

export default function OAuthConsentPage() {
  return (
    <Suspense fallback={<div className="min-h-screen bg-canvas" />}>
      <ConsentScreen />
    </Suspense>
  );
}
