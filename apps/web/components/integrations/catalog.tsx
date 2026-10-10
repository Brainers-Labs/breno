'use client';

import React, { useState } from 'react';
import { ChevronRight } from 'lucide-react';
import { Button, Field, Modal, Notice, inputClass } from '@/components/page/primitives';
import { cn } from '@/lib/utils';
import { IngestsBadge } from '@/components/integrations/sync-activity';

export interface Provider {
  key: string;
  name: string;
  category: string;
  categories: string[];
  description: string;
  auth_mode: string;
  logo_url: string;
  popular: boolean;
  status: 'connected' | 'available' | 'setup_required';
  integration_key?: string;
  connection_id?: string;
  /** What connecting it does — derived on the server from the implemented syncers. */
  connects?: boolean;
  ingests?: boolean;
  ingest_kinds?: string[];
  deletion_sync?: boolean;
}

const KIND_LABEL: Record<string, string> = {
  documents: 'documents', messages: 'messages', issues: 'issues and tasks', comments: 'comments', attachments: 'attachments',
};

/** Plain-language list of what a source brings in ("documents and issues"). */
export function ingestKindsText(kinds: string[] = []): string {
  const names = kinds.map((k) => KIND_LABEL[k] || k);
  if (names.length <= 1) return names[0] || 'content';
  return `${names.slice(0, -1).join(', ')} and ${names[names.length - 1]}`;
}

export function Logo({ p, size = 40, className }: { p: Pick<Provider, 'logo_url' | 'name'>; size?: number; className?: string }) {
  const [failed, setFailed] = useState(false);
  return (
    <span
      className={cn('flex shrink-0 items-center justify-center overflow-hidden rounded-[10px] border border-hairline bg-brand-white', className)}
      style={{ width: size, height: size }}
    >
      {failed || !p.logo_url ? (
        <span className="text-sm font-semibold text-brand-graphite">{p.name.slice(0, 1)}</span>
      ) : (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={p.logo_url} alt="" loading="lazy" onError={() => setFailed(true)} style={{ width: size * 0.55, height: size * 0.55 }} className="object-contain" />
      )}
    </span>
  );
}

/** Two rows of app logos drifting across an aurora gradient. */
export function LogoBanner({ providers }: { providers: Provider[] }) {
  const pool = providers.slice(0, 28);
  if (pool.length === 0) return null;
  const rows = [pool.filter((_, i) => i % 2 === 0), pool.filter((_, i) => i % 2 === 1)];
  return (
    <div className="relative mb-6 overflow-hidden rounded-[18px] border border-hairline bg-surface-subtle py-6" aria-hidden>
      <div className="pointer-events-none absolute -left-10 -top-24 h-72 w-[520px] rounded-full bg-gradient-aurora-purple blur-2xl" />
      <div className="pointer-events-none absolute -bottom-28 right-0 h-72 w-[520px] rounded-full bg-gradient-aurora-amber blur-2xl opacity-70" />
      <div className="relative space-y-4 [mask-image:linear-gradient(to_right,transparent,black_8%,black_92%,transparent)]">
        {rows.map((row, r) => (
          <div key={r} className="flex w-max gap-4 animate-marquee" style={{ animationDuration: `${40 + r * 8}s`, animationDirection: r ? 'reverse' : 'normal' }}>
            {[...row, ...row].map((p, i) => (
              <span key={`${p.key}-${i}`} className="rounded-[14px] bg-surface p-1.5 shadow-card">
                <Logo p={p} size={46} className="border-0" />
              </span>
            ))}
          </div>
        ))}
      </div>
    </div>
  );
}

export function ProviderRow({ p, onOpen }: { p: Provider; onOpen: () => void }) {
  return (
    <button type="button" onClick={onOpen} className="group flex w-full items-center gap-3 rounded-[12px] px-2.5 py-3 text-left transition hover:bg-surface-subtle">
      <Logo p={p} />
      <span className="min-w-0 flex-1">
        <span className="flex items-center gap-2 text-sm font-semibold text-primary">
          {p.name}
          {p.status === 'connected' && <span className="rounded-full border border-hairline px-1.5 text-[10px] font-medium text-secondary">✓ Connected</span>}
          {p.ingests && <IngestsBadge />}
        </span>
        <span className="block truncate text-[13px] text-secondary">{p.description}</span>
        <span className="block text-[11px] text-muted">{p.category}</span>
      </span>
      <ChevronRight size={15} className="shrink-0 text-secondary opacity-40 transition group-hover:opacity-100" />
    </button>
  );
}

/** "Request integration": a real request recorded for Breno's team. */
export function RequestIntegrationModal({ open, onClose, initial }: { open: boolean; onClose: () => void; initial?: { name: string; key: string } }) {
  const [name, setName] = useState(initial?.name ?? '');
  const [url, setUrl] = useState('');
  const [useCase, setUseCase] = useState('');
  const [saving, setSaving] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState('');

  React.useEffect(() => {
    if (open) {
      setName(initial?.name ?? '');
      setUrl('');
      setUseCase('');
      setDone(false);
      setError('');
    }
  }, [open, initial]);

  const submit = async () => {
    setSaving(true);
    setError('');
    const res = await fetch('/api/requests/integrations', {
      method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ app_name: name, app_url: url, use_case: useCase, provider_key: initial?.key ?? '' }),
    });
    const d = await res.json().catch(() => ({}));
    setSaving(false);
    if (!res.ok) return setError(d.error?.message || 'Couldn’t send the request');
    setDone(true);
  };

  return (
    <Modal open={open} onClose={onClose} title="Request an integration" description="Tell us the tool and what your agents should do with it. We can connect to any tool that exists."
      footer={done ? <Button onClick={onClose}>Done</Button> : <><Button variant="ghost" onClick={onClose}>Cancel</Button><Button onClick={submit} loading={saving} disabled={!name.trim()}>Send request</Button></>}>
      {done ? (
        <Notice kind="success">Request sent. You’ll find it under Integrations with its status, and we’ll let you know when it’s ready.</Notice>
      ) : (
        <div className="space-y-4">
          {error && <Notice kind="error">{error}</Notice>}
          <Field label="App name"><input value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. Metricool" className={inputClass} /></Field>
          <Field label="Website (optional)"><input value={url} onChange={(e) => setUrl(e.target.value)} placeholder="https://" className={inputClass} /></Field>
          <Field label="What should agents do with it?"><textarea value={useCase} onChange={(e) => setUseCase(e.target.value)} rows={4} className={inputClass} /></Field>
        </div>
      )}
    </Modal>
  );
}
