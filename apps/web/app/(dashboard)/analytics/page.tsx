'use client';

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import { Lock } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Card, EmptyCard, Notice, PageContainer, PageHeader, Pill, PillTabs, SectionCard, SkeletonRows, api,
} from '@/components/page/primitives';
import { useAuth } from '@/contexts/auth-context';
import { isWorkspaceAdmin } from '@/lib/auth';
import { cn } from '@/lib/utils';

// GET /api/billing/usage — credit spend for a date range (wallet ledger).
interface UsagePoint {
  day: string;
  credits: number;
  calls: number;
}
interface UsageGroup {
  key: string;
  label: string;
  detail?: string;
  credits: number;
  calls: number;
}
interface BillingUsage {
  from: string;
  to: string;
  total_credits: number;
  total_calls: number;
  daily: UsagePoint[];
  by_member: UsageGroup[];
  by_category: UsageGroup[];
}
// GET /api/usage and /api/usage/users — metered activity counts.
interface Rollup {
  metric: string;
  total: number;
}
interface UserRollup extends Rollup {
  user_id: string;
}

type Range = '7' | '30' | '90';
const RANGE_LABEL: Record<Range, string> = { '7': '7 days', '30': '30 days', '90': '90 days' };

// Agent and workflow runs are metered too, but those surfaces are hidden in the
// MVP, so only knowledge-relevant activity is shown.
const METRICS = [
  { key: 'rag_query', label: 'Questions answered' },
  { key: 'document_ingest', label: 'Documents processed' },
  { key: 'connector_sync', label: 'Source syncs' },
  { key: 'llm_tokens', label: 'Model tokens' },
];

const ROLE_LABEL: Record<string, string> = {
  owner: 'Owner',
  super_admin: 'Super admin',
  admin: 'Admin',
  member: 'Member',
  viewer: 'Viewer',
};

function ymd(d: Date) {
  return d.toISOString().slice(0, 10);
}
function initials(name: string) {
  const parts = (name || '?').split(/[\s@._-]+/).filter(Boolean);
  return ((parts[0]?.[0] ?? '?') + (parts[1]?.[0] ?? '')).toUpperCase();
}
const cr = (n: number) => `${n.toLocaleString()} cr`;

function UsageChart({ points }: { points: UsagePoint[] }) {
  const [hover, setHover] = useState<number | null>(null);
  const max = Math.max(0, ...points.map((p) => p.credits));
  if (max === 0) {
    return (
      <div className="flex h-[180px] items-center justify-center rounded-[12px] border border-dashed border-hairline text-[13px] text-secondary">
        No credit usage in this range
      </div>
    );
  }
  const h = hover !== null ? points[hover] : null;
  const label = (day: string) => new Date(`${day}T00:00:00`).toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
  return (
    <div>
      <div className="mb-2 h-5 text-xs text-secondary" aria-live="polite">
        {h ? (
          <>
            <span className="font-semibold text-primary">{label(h.day)}</span> · {cr(h.credits)} · {h.calls.toLocaleString()}{' '}
            {h.calls === 1 ? 'call' : 'calls'}
          </>
        ) : (
          `Peak day ${cr(max)}`
        )}
      </div>
      <div
        className="relative flex h-[180px] items-end gap-[2px] border-b border-hairline"
        role="img"
        aria-label={`Daily credits, peak ${max.toLocaleString()} credits`}
        onMouseLeave={() => setHover(null)}
      >
        <div className="pointer-events-none absolute inset-x-0 top-0 border-t border-dashed border-hairline" aria-hidden />
        {points.map((p, i) => (
          <div
            key={p.day}
            className="flex h-full flex-1 items-end"
            onMouseEnter={() => setHover(i)}
            onFocus={() => setHover(i)}
            tabIndex={0}
            aria-label={`${label(p.day)}: ${p.credits} credits, ${p.calls} calls`}
          >
            <div
              className={cn('w-full rounded-t-[4px] transition', hover === i ? 'bg-action-primary-hover' : 'bg-action-primary')}
              style={{ height: p.credits > 0 ? `${Math.max(2, (p.credits / max) * 100)}%` : 0 }}
            />
          </div>
        ))}
      </div>
      <div className="mt-1.5 flex justify-between text-[11px] text-secondary">
        <span>{points[0] && label(points[0].day)}</span>
        <span>{points.length > 0 && label(points[points.length - 1].day)}</span>
      </div>
    </div>
  );
}

function AnalyticsInner() {
  const [range, setRange] = useState<Range>('30');
  const [usage, setUsage] = useState<BillingUsage | null>(null);
  const [rollups, setRollups] = useState<Rollup[] | null>(null);
  const [userRollups, setUserRollups] = useState<UserRollup[]>([]);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(true);

  const load = useCallback((days: number) => {
    setLoading(true);
    setError('');
    const to = new Date();
    const from = new Date();
    from.setDate(from.getDate() - (days - 1));
    Promise.allSettled([
      api<BillingUsage>(`/api/billing/usage?from=${ymd(from)}&to=${ymd(to)}`),
      api<{ usage: Rollup[] }>(`/api/usage?days=${days}`),
      api<{ usage: UserRollup[] }>(`/api/usage/users?days=${days}`),
    ]).then(([b, u, uu]) => {
      if (b.status === 'fulfilled') setUsage(b.value);
      else setError((b.reason as Error).message || 'Could not load credit usage.');
      setRollups(u.status === 'fulfilled' ? u.value.usage ?? [] : []);
      setUserRollups(uu.status === 'fulfilled' ? uu.value.usage ?? [] : []);
      setLoading(false);
    });
  }, []);
  useEffect(() => load(Number(range)), [range, load]);

  const questionsByUser = useMemo(() => {
    const m = new Map<string, number>();
    for (const r of userRollups) if (r.metric === 'rag_query') m.set(r.user_id, r.total);
    return m;
  }, [userRollups]);

  const days = usage?.daily.length || Number(range);
  const memberMax = Math.max(1, ...(usage?.by_member ?? []).map((m) => m.credits));

  return (
    <PageContainer width="narrow">
      <PageHeader
        title="Analytics"
        description="Credit spend and knowledge activity across your workspace for the selected range."
        actions={
          <PillTabs
            framed
            value={range}
            onChange={setRange}
            items={(['7', '30', '90'] as Range[]).map((r) => ({ value: r, label: RANGE_LABEL[r] }))}
          />
        }
      />

      {error && (
        <Notice kind="error" className="mb-4">
          {error}
        </Notice>
      )}

      {loading && !usage ? (
        <SkeletonRows rows={3} />
      ) : (
        <div className={cn('space-y-5', loading && 'opacity-60')}>
          <SectionCard title="Usage over time" description={`Credits spent per day, last ${RANGE_LABEL[range]}`}>
            <div className="mb-5 grid grid-cols-3 gap-3">
              {[
                { label: 'Credits spent', value: cr(usage?.total_credits ?? 0) },
                { label: 'Billable calls', value: (usage?.total_calls ?? 0).toLocaleString() },
                { label: 'Daily average', value: cr(Math.round((usage?.total_credits ?? 0) / Math.max(1, days))) },
              ].map((s) => (
                <div key={s.label}>
                  <p className="text-xs text-secondary">{s.label}</p>
                  <p className="mt-0.5 text-xl font-semibold text-primary">{s.value}</p>
                </div>
              ))}
            </div>
            <UsageChart points={usage?.daily ?? []} />
          </SectionCard>

          <SectionCard title="Knowledge activity" description="Metered activity in this range">
            {rollups === null ? (
              <SkeletonRows rows={1} />
            ) : (
              <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                {METRICS.map((m) => (
                  <div key={m.key} className="rounded-[12px] border border-hairline bg-surface-subtle p-3">
                    <p className="text-xs text-secondary">{m.label}</p>
                    <p className="mt-1 text-lg font-semibold text-primary">
                      {(rollups.find((r) => r.metric === m.key)?.total ?? 0).toLocaleString()}
                    </p>
                  </div>
                ))}
              </div>
            )}
          </SectionCard>

          <SectionCard title="Team usage" description="Credits per member in this range" bodyClassName="p-0">
            {(usage?.by_member ?? []).length === 0 ? (
              <p className="px-5 py-6 text-[13px] text-secondary">No members to show.</p>
            ) : (
              <ul className="divide-y divide-hairline">
                {usage!.by_member.map((m) => {
                  const q = questionsByUser.get(m.key);
                  return (
                    <li key={m.key} className="px-5 py-3">
                      <div className="flex items-center gap-3">
                        <span
                          aria-hidden
                          className="flex h-8 w-8 shrink-0 items-center justify-center rounded-full border border-hairline bg-surface-subtle text-[11px] font-semibold text-secondary"
                        >
                          {initials(m.label)}
                        </span>
                        <div className="min-w-0 flex-1">
                          <p className="truncate text-sm font-semibold text-primary">{m.label || 'Unknown member'}</p>
                          <div className="mt-0.5 flex flex-wrap items-center gap-2 text-xs text-secondary">
                            {m.detail && <Pill className="py-0 text-[10px]">{ROLE_LABEL[m.detail] ?? m.detail}</Pill>}
                            <span>
                              {m.calls.toLocaleString()} {m.calls === 1 ? 'call' : 'calls'}
                              {q !== undefined && ` · ${q.toLocaleString()} ${q === 1 ? 'question' : 'questions'}`}
                            </span>
                          </div>
                        </div>
                        <span className="shrink-0 text-sm font-semibold text-primary">{cr(m.credits)}</span>
                      </div>
                      <div className="mt-2 h-1.5 overflow-hidden rounded-full bg-surface-subtle" aria-hidden>
                        <div className="h-full rounded-full bg-action-primary" style={{ width: `${(m.credits / memberMax) * 100}%` }} />
                      </div>
                    </li>
                  );
                })}
              </ul>
            )}
          </SectionCard>

          <div>
            <h2 className="text-[15px] font-semibold text-primary">Details</h2>
            <p className="mt-0.5 text-[13px] text-secondary">Calls and spend breakdown for the same date range.</p>
          </div>
          <Card>
            <div className="flex items-center justify-between border-b border-hairline px-5 py-4">
              <p className="text-sm font-semibold text-primary">By category</p>
              <span className="text-xs text-secondary">
                {(usage?.by_category ?? []).length} {(usage?.by_category ?? []).length === 1 ? 'type' : 'types'}
              </span>
            </div>
            {(usage?.by_category ?? []).length === 0 ? (
              <div className="px-5 py-10 text-center">
                <p className="text-[13px] font-medium text-primary">No usage in this window</p>
                <p className="mt-0.5 text-xs text-secondary">Try a wider date range</p>
              </div>
            ) : (
              <ul className="divide-y divide-hairline">
                {usage!.by_category.map((c) => (
                  <li key={c.key} className="flex items-center gap-3 px-5 py-3">
                    <span className="min-w-0 flex-1 truncate text-sm font-semibold text-primary">{c.label}</span>
                    <span className="text-xs text-secondary">
                      {c.calls.toLocaleString()} {c.calls === 1 ? 'call' : 'calls'}
                    </span>
                    <span className="w-24 text-right text-sm font-semibold text-primary">{cr(c.credits)}</span>
                  </li>
                ))}
              </ul>
            )}
          </Card>
        </div>
      )}
    </PageContainer>
  );
}

export default function AnalyticsPage() {
  const { user, loading } = useAuth();
  return (
    <DashboardLayout title="Analytics" bare>
      {loading ? (
        <PageContainer width="narrow">
          <SkeletonRows rows={3} />
        </PageContainer>
      ) : !isWorkspaceAdmin(user) ? (
        <PageContainer width="narrow">
          <EmptyCard
            icon={<Lock size={17} />}
            title="Only owners and admins can view analytics"
            description="Your credit balance and activity are on the Billing page."
          />
        </PageContainer>
      ) : (
        <AnalyticsInner />
      )}
    </DashboardLayout>
  );
}
