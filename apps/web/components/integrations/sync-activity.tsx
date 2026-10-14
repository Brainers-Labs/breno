'use client';

import React, { useEffect, useRef, useState } from 'react';
import {
  AlertCircle, AlertTriangle, CheckCircle2, CircleDashed, Clock, History, KeyRound, Loader2, PauseCircle, Unplug, X,
  type LucideIcon,
} from 'lucide-react';
import { Notice, SkeletonRows } from '@/components/page/primitives';
import { cn } from '@/lib/utils';

// Sync status and history for a source — a Nango connection or a native
// connector. Status is conveyed by icon + label, never by color alone.

export interface ActivityJob {
  id: string;
  state: string;
  items_processed: number;
  items_failed: number;
  retry_count: number;
  error?: string;
  started_at?: string;
  finished_at?: string;
  created_at: string;
  /** schedule | manual | webhook */
  trigger?: string;
  /** When a queued job runs (debounce, retry backoff, provider rate limit). */
  next_attempt_at?: string | null;
  /** The failed object kinds' errors (PartiallyFailed / Failed runs). */
  errors_by_kind?: Record<string, string> | null;
}
export interface ActivityLog {
  job_id?: string | null;
  level: string;
  message: string;
  created_at: string;
}
export interface ActivityHealth {
  last_success_sync?: string;
  last_failed_sync?: string;
  average_duration_ms: number;
}
export interface Activity {
  state?: string;
  jobs: ActivityJob[];
  logs: ActivityLog[];
  health?: ActivityHealth | null;
}

export type ActivitySource = { kind: 'nango' | 'native'; id: string; name: string };

export function ago(iso?: string | null): string {
  if (!iso) return '';
  const mins = Math.round((Date.now() - new Date(iso).getTime()) / 60000);
  if (mins < 1) return 'just now';
  if (mins < 60) return `${mins}m ago`;
  if (mins < 48 * 60) return `${Math.round(mins / 60)}h ago`;
  return `${Math.round(mins / 1440)}d ago`;
}

const STATUS: Record<string, { icon: LucideIcon; label: string; spin?: boolean; tone?: 'success' | 'warning' | 'danger' }> = {
  Connected: { icon: CheckCircle2, label: 'Connected', tone: 'success' },
  Healthy: { icon: CheckCircle2, label: 'Healthy', tone: 'success' },
  Completed: { icon: CheckCircle2, label: 'Completed', tone: 'success' },
  PartiallyFailed: { icon: AlertTriangle, label: 'Partially failed', tone: 'warning' },
  Syncing: { icon: Loader2, label: 'Syncing', spin: true },
  Running: { icon: Loader2, label: 'Running', spin: true },
  Retrying: { icon: Loader2, label: 'Retrying', spin: true },
  Queued: { icon: CircleDashed, label: 'Queued' },
  Pending: { icon: CircleDashed, label: 'Pending' },
  Connecting: { icon: CircleDashed, label: 'Connecting' },
  Expired: { icon: KeyRound, label: 'Sign-in expired', tone: 'warning' },
  Error: { icon: AlertCircle, label: 'Error', tone: 'danger' },
  Failed: { icon: AlertCircle, label: 'Failed', tone: 'danger' },
  RateLimited: { icon: Clock, label: 'Rate limited', tone: 'warning' },
  Disconnected: { icon: Unplug, label: 'Disconnected' },
  Disabled: { icon: PauseCircle, label: 'Disabled' },
  Cancelled: { icon: PauseCircle, label: 'Cancelled' },
};

/**
 * A state as icon + label. A run where some parts failed reads "Partially
 * failed" — including runs recorded before the PartiallyFailed state existed
 * (Completed with failed items).
 */
export function SyncStatus({ state, failed = 0, className }: { state: string; failed?: number; className?: string }) {
  const effective = state === 'Completed' && failed > 0 ? 'PartiallyFailed' : state;
  const s = STATUS[effective] || { icon: CircleDashed, label: state };
  const Icon = s.icon;
  const spin = !!STATUS[effective]?.spin;
  const tone = STATUS[effective]?.tone;
  return (
    <span className={cn('inline-flex items-center gap-1 text-[11px] font-medium text-primary', className)}>
      <Icon size={12} aria-hidden className={cn('shrink-0', spin && 'animate-spin', tone === 'success' && 'text-success', tone === 'warning' && 'text-warning', tone === 'danger' && 'text-danger')} />
      {s.label}
    </span>
  );
}

/** States in which the source must be signed in to again. */
export function needsReconnect(state: string): boolean {
  return state === 'Expired' || state === 'Error';
}

async function loadActivity(src: ActivitySource): Promise<Activity> {
  if (src.kind === 'nango') {
    const res = await fetch(`/api/integrations/connections/${src.id}/activity`);
    const d = await res.json();
    if (!res.ok) throw new Error(d.error?.message || 'Could not load sync activity.');
    return { state: d.data?.state, jobs: d.data?.jobs ?? [], logs: d.data?.logs ?? [], health: d.data?.health };
  }
  const get = (k: string) => fetch(`/api/connectors/${src.id}/${k}`).then((r) => r.json().then((d) => ({ ok: r.ok, d }))).catch(() => ({ ok: false, d: {} }));
  const [jobs, logs, health] = await Promise.all([get('jobs'), get('logs'), get('health')]);
  if (!jobs.ok) throw new Error(jobs.d?.error?.message || jobs.d?.error || 'Could not load sync activity.');
  type NativeJob = Omit<ActivityJob, 'error'> & { error_message?: string };
  // Native jobs carry the same queue fields (trigger, next_attempt_at, errors_by_kind).
  type NativeLog = { job_id?: string | null; log_level: string; message: string; created_at: string };
  return {
    jobs: ((jobs.d.data ?? []) as NativeJob[]).map((j) => ({ ...j, error: j.error_message })),
    logs: ((logs.ok ? logs.d.data ?? [] : []) as NativeLog[]).map((l) => ({ job_id: l.job_id, level: l.log_level, message: l.message, created_at: l.created_at })),
    // A never-synced connector has no health record (404): that's not an error.
    health: health.ok ? health.d.data : null,
  };
}

function when(iso?: string) {
  return iso ? new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' }) : '';
}

/** Right-side drawer with a source's recent sync runs and log lines. */
export function ActivityDrawer({ source, onClose }: { source: ActivitySource | null; onClose: () => void }) {
  const [data, setData] = useState<Activity | null>(null);
  const [error, setError] = useState('');
  const panel = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!source) return;
    let live = true;
    setData(null);
    setError('');
    loadActivity(source)
      .then((a) => live && setData(a))
      .catch((e: Error) => live && setError(e.message));
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose();
    window.addEventListener('keydown', onKey);
    return () => {
      live = false;
      window.removeEventListener('keydown', onKey);
    };
  }, [source, onClose]);

  useEffect(() => {
    if (source) panel.current?.focus();
  }, [source]);

  if (!source) return null;
  const last = data?.jobs[0];

  return (
    <div className="fixed inset-0 z-modal flex justify-end bg-brand-deep/30 backdrop-blur-[2px] animate-fade-in" onMouseDown={(e) => {
      if (panel.current && !panel.current.contains(e.target as Node)) onClose();
    }}>
      <div ref={panel} tabIndex={-1} role="dialog" aria-modal="true" aria-label={`${source.name} sync activity`}
        className="flex h-full w-full max-w-[460px] flex-col border-l border-hairline bg-surface shadow-elevated outline-none">
        <div className="flex items-start gap-3 border-b border-hairline px-5 py-4">
          <History size={16} className="mt-1 text-secondary" aria-hidden />
          <div className="min-w-0 flex-1">
            <h2 className="text-[16px] font-semibold text-primary">Sync activity</h2>
            <p className="truncate text-[12px] text-secondary">{source.name}</p>
          </div>
          <button type="button" onClick={onClose} aria-label="Close"
            className="flex h-7 w-7 items-center justify-center rounded-full text-secondary hover:bg-surface-subtle hover:text-primary">
            <X size={16} />
          </button>
        </div>
        <div className="flex-1 space-y-5 overflow-y-auto px-5 py-4">
          {error && <Notice kind="error">{error}</Notice>}
          {!data && !error && <SkeletonRows rows={4} />}
          {data && (
            <>
              <section className="grid grid-cols-2 gap-2 text-[11.5px]">
                <Stat label="Current state">{data.state ? <SyncStatus state={data.state} /> : last ? <SyncStatus state={last.state} failed={last.items_failed} /> : 'Not synced yet'}</Stat>
                <Stat label="Last sync">{last ? ago(last.finished_at || last.started_at || last.created_at) : '—'}</Stat>
                <Stat label="Last success">{data.health?.last_success_sync ? ago(data.health.last_success_sync) : '—'}</Stat>
                <Stat label="Last failure">{data.health?.last_failed_sync ? ago(data.health.last_failed_sync) : '—'}</Stat>
              </section>

              <section>
                <h3 className="mb-2 text-[12px] font-semibold text-primary">Recent runs</h3>
                {data.jobs.length === 0 ? (
                  <p className="text-[11.5px] text-secondary">No sync has run yet.</p>
                ) : (
                  <ul className="divide-y divide-hairline rounded-[12px] border border-hairline">
                    {data.jobs.map((j) => (
                      <li key={j.id} className="space-y-1 px-3 py-2.5">
                        <div className="flex items-center justify-between gap-2">
                          <SyncStatus state={j.state} failed={j.items_failed} />
                          <span className="text-[11px] text-secondary">{when(j.finished_at || j.started_at || j.created_at)}</span>
                        </div>
                        <p className="text-[11px] text-secondary">
                          {j.items_processed} item{j.items_processed === 1 ? '' : 's'} synced
                          {j.items_failed > 0 && ` · ${j.items_failed} failed`}
                          {j.retry_count > 0 && ` · ${j.retry_count} retr${j.retry_count === 1 ? 'y' : 'ies'}`}
                        </p>
                        {j.state === 'Queued' && j.next_attempt_at && new Date(j.next_attempt_at).getTime() > Date.now() + 5000 && (
                          <p className="flex items-center gap-1 text-[11px] text-secondary"><Clock size={11} className="shrink-0" aria-hidden />Next try {when(j.next_attempt_at)}</p>
                        )}
                        {j.errors_by_kind && Object.keys(j.errors_by_kind).length > 0 ? (
                          <ul className="space-y-0.5">
                            {Object.entries(j.errors_by_kind).map(([kind, reason]) => (
                              <li key={kind} className="flex items-start gap-1 text-[11px] text-primary">
                                <AlertCircle size={11} className="mt-0.5 shrink-0" aria-hidden />
                                <span><span className="font-semibold capitalize">{kind}:</span> {reason}</span>
                              </li>
                            ))}
                          </ul>
                        ) : (
                          j.error && <p className="flex items-start gap-1 text-[11px] text-primary"><AlertCircle size={11} className="mt-0.5 shrink-0" aria-hidden /><span>Reason: {j.error}</span></p>
                        )}
                      </li>
                    ))}
                  </ul>
                )}
              </section>

              <section>
                <h3 className="mb-2 text-[12px] font-semibold text-primary">Log</h3>
                {data.logs.length === 0 ? (
                  <p className="text-[11.5px] text-secondary">Nothing logged yet.</p>
                ) : (
                  <ul className="space-y-1.5">
                    {data.logs.map((l, i) => (
                      <li key={i} className="flex items-start gap-2 text-[11px]">
                        {l.level === 'error' ? <AlertCircle size={11} className="mt-0.5 shrink-0 text-primary" aria-hidden /> : l.level === 'warn' ? <AlertTriangle size={11} className="mt-0.5 shrink-0 text-primary" aria-hidden /> : <CheckCircle2 size={11} className="mt-0.5 shrink-0 text-secondary" aria-hidden />}
                        <span className="min-w-0 flex-1">
                          <span className="font-semibold text-primary">{l.level === 'error' ? 'Error' : l.level === 'warn' ? 'Warning' : 'Info'}: </span>
                          <span className="break-words text-secondary">{l.message}</span>
                        </span>
                        <span className="shrink-0 text-muted">{ago(l.created_at)}</span>
                      </li>
                    ))}
                  </ul>
                )}
              </section>
            </>
          )}
        </div>
      </div>
    </div>
  );
}

function Stat({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="rounded-[10px] bg-surface-subtle px-3 py-2">
      <p className="text-[11px] text-secondary">{label}</p>
      <div className="mt-0.5 text-[11.5px] font-medium text-primary">{children}</div>
    </div>
  );
}

/** "Brings knowledge in" marker for catalog rows. */
export function IngestsBadge({ className }: { className?: string }) {
  return (
    <span className={cn('inline-flex items-center gap-1 rounded-full border border-hairline bg-intelligence-soft px-1.5 text-[10px] font-medium text-primary', className)}>
      <span aria-hidden className="text-intelligence-accent">✦</span> Ingests knowledge
    </span>
  );
}
