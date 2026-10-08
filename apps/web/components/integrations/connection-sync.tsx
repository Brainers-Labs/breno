'use client';

import React, { useState } from 'react';
import { AlertCircle, Loader2, RefreshCw, Settings2 } from 'lucide-react';
import { SyncStatus, ago } from '@/components/integrations/sync-activity';

// Syncing a connection into workspace knowledge (ADR-015 §3): the app's
// native connector reads through Nango's proxy on Breno's scheduler.

export interface SyncSetting {
  key: string;
  label: string;
  help: string;
  required: boolean;
  list?: boolean;
}

export interface SyncInfo {
  syncable: boolean;
  policy: 'ManualOnly' | 'EveryHour' | 'EveryDay' | string;
  config: Record<string, unknown>;
  settings: SyncSetting[];
  last?: { state: string; items_processed: number; items_failed: number; error?: string; started_at?: string; finished_at?: string };
}

const policyLabels: Record<string, string> = {
  ManualOnly: 'Only when I sync',
  EveryHour: 'Every hour',
  EveryDay: 'Every day',
};

function asText(v: unknown): string {
  if (Array.isArray(v)) return v.join(', ');
  return typeof v === 'string' ? v : '';
}

export function ConnectionSync({
  connectionId,
  sync,
  canManage,
  onMessage,
}: {
  connectionId: string;
  sync?: SyncInfo;
  canManage: boolean;
  onMessage: (text: string, ok: boolean) => void;
}) {
  const [open, setOpen] = useState(false);
  const [policy, setPolicy] = useState(sync?.policy || 'ManualOnly');
  const [values, setValues] = useState<Record<string, string>>(() =>
    Object.fromEntries((sync?.settings || []).map((s) => [s.key, asText(sync?.config?.[s.key])]))
  );
  const [busy, setBusy] = useState<'save' | 'sync' | null>(null);

  if (!sync) return null;
  if (!sync.syncable) return <p className="text-[11px] text-secondary">Connects, but doesn&apos;t bring knowledge into Breno yet.</p>;

  const missing = sync.settings.filter((s) => s.required && !asText(sync.config?.[s.key]));
  const last = sync.last;

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy('save');
    try {
      const res = await fetch(`/api/integrations/connections/${connectionId}/sync`, {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ policy, config: values }),
      });
      const json = await res.json();
      onMessage(res.ok ? `Sync settings saved: ${policyLabels[policy] || policy}.` : json.error?.message || 'Could not save.', res.ok);
      if (res.ok) setOpen(false);
    } finally {
      setBusy(null);
    }
  };

  const syncNow = async () => {
    setBusy('sync');
    try {
      const res = await fetch(`/api/integrations/connections/${connectionId}/sync-now`, { method: 'POST' });
      const json = await res.json();
      onMessage(res.ok ? 'Sync started. New content appears in search as it is processed.' : json.error?.message || 'The sync did not start.', res.ok);
    } finally {
      setBusy(null);
    }
  };

  const input = 'px-2 py-1.5 text-xs rounded-lg border border-hairline bg-surface';

  return (
    <div className="space-y-2">
      <div className="flex items-center gap-3 flex-wrap text-[11px] text-secondary">
        <span>Syncs into knowledge: {policyLabels[sync.policy] || sync.policy}</span>
        {last ? (
          <span className="flex items-center gap-1.5">
            <SyncStatus state={last.state} failed={last.items_failed} />
            <span>
              {ago(last.finished_at || last.started_at)}
              {` · ${last.items_processed} item${last.items_processed === 1 ? '' : 's'} synced`}
              {last.items_failed > 0 && ` · ${last.items_failed} failed`}
            </span>
          </span>
        ) : (
          <span>Not synced yet</span>
        )}
        {missing.length > 0 && <span className="text-secondary font-semibold">Needs: {missing.map((m) => m.label).join(', ')}</span>}
        {canManage && (
          <span className="flex items-center gap-2">
            <button onClick={() => setOpen(!open)} className="flex items-center gap-1 font-semibold text-secondary" aria-expanded={open}>
              <Settings2 size={12} /> Sync settings
            </button>
            <button
              onClick={syncNow}
              disabled={busy !== null || missing.length > 0}
              className="flex items-center gap-1 font-semibold text-brand-emerald dark:text-brand-mint disabled:opacity-50"
            >
              {busy === 'sync' ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />} Sync now
            </button>
          </span>
        )}
      </div>
      {last?.error && (
        <p className="flex items-start gap-1 text-[11px] text-primary">
          <AlertCircle size={11} className="mt-0.5 shrink-0" aria-hidden />
          <span>Reason: {last.error}</span>
        </p>
      )}
      {open && canManage && (
        <form onSubmit={save} className="p-3 rounded-xl bg-surface-subtle border border-hairline space-y-2">
          <div className="flex items-center gap-2">
            <label htmlFor={`policy-${connectionId}`} className="text-xs text-secondary">
              Sync
            </label>
            <select id={`policy-${connectionId}`} value={policy} onChange={(e) => setPolicy(e.target.value)} className={input}>
              {Object.entries(policyLabels).map(([v, l]) => (
                <option key={v} value={v}>
                  {l}
                </option>
              ))}
            </select>
          </div>
          {sync.settings.map((s) => (
            <div key={s.key} className="space-y-1">
              <label htmlFor={`${connectionId}-${s.key}`} className="block text-xs text-secondary">
                {s.label}
                {s.required && ' *'}
              </label>
              <input
                id={`${connectionId}-${s.key}`}
                value={values[s.key] || ''}
                onChange={(e) => setValues({ ...values, [s.key]: e.target.value })}
                required={s.required}
                className={`${input} w-full`}
              />
              <p className="text-[11px] text-secondary">{s.help}</p>
            </div>
          ))}
          <button type="submit" disabled={busy !== null} className="px-3 py-1.5 bg-brand-emerald hover:bg-brand-emerald-hover text-action-primary-text rounded-lg text-xs font-semibold disabled:opacity-50">
            {busy === 'save' ? 'Saving…' : 'Save'}
          </button>
        </form>
      )}
    </div>
  );
}
