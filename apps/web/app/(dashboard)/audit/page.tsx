'use client';

import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
  Activity, AlertTriangle, CheckCircle2, ChevronDown, ChevronLeft, ChevronRight, Clock, Download, Lock, Search, Shield,
  ShieldAlert, ShieldCheck, User,
} from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, EmptyCard, Notice, PageContainer, PageHeader, PillTabs, SectionCard, Select, SkeletonRows, api, inputClass,
} from '@/components/page/primitives';
import { useAuth } from '@/contexts/auth-context';
import { isWorkspaceAdmin } from '@/lib/auth';
import { cn } from '@/lib/utils';

interface AuditLog {
  id: string;
  user_id?: string;
  actor_name: string;
  action: string;
  resource_type: string;
  resource_id?: string;
  endpoint?: string;
  http_method?: string;
  duration_ms: number;
  ip_address?: string;
  user_agent?: string;
  outcome: string;
  before_state?: Record<string, unknown>;
  after_state?: Record<string, unknown>;
  created_at: string;
}
interface AuditResponse {
  logs: AuditLog[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
}
interface Member {
  id: string;
  name: string;
  email: string;
}

type Window = '7' | '30' | '90' | 'all';
const WINDOW_LABEL: Record<Window, string> = { '7': '7 days', '30': '30 days', '90': '90 days', all: 'All time' };
const PER_PAGE = 25;

// Severity is derived from the recorded outcome: a request the server refused
// on policy is critical, a failed change needs a closer look, the rest is info.
type Severity = 'info' | 'warning' | 'critical';
const SEVERITY_OUTCOME: Record<Severity, string> = { info: 'success', warning: 'failure', critical: 'denied' };
function severityOf(outcome: string): Severity {
  if (outcome === 'denied') return 'critical';
  if (outcome === 'failure') return 'warning';
  return 'info';
}
const SEVERITY_META: Record<Severity, { label: string; icon: React.ReactNode }> = {
  info: { label: 'Info', icon: <CheckCircle2 size={13} aria-hidden /> },
  warning: { label: 'Warning', icon: <AlertTriangle size={13} aria-hidden /> },
  critical: { label: 'Critical', icon: <ShieldAlert size={13} aria-hidden /> },
};

// "Activity" narrows by a substring of the recorded action (the API filters
// action with ILIKE): named events such as "user:invite", and request events
// such as "POST /api/v1/knowledge/export".
const ACTIVITY = [
  { value: '', label: 'All activity' },
  { value: 'user:', label: 'Members and roles' },
  { value: 'invitation', label: 'Invitations' },
  { value: 'knowledge', label: 'Knowledge' },
  { value: 'meetings', label: 'Meetings' },
  { value: 'settings', label: 'Settings' },
  { value: 'provider', label: 'AI providers' },
  { value: 'security', label: 'Security' },
  { value: 'tokens', label: 'Access tokens' },
  { value: 'switch-org', label: 'Workspace switches' },
];

const NAMED_ACTIONS: Record<string, string> = {
  'user:invite': 'Invited a member',
  'user:update_role': 'Changed a member’s role',
  'user:remove_member': 'Removed a member',
  'user:transfer_ownership': 'Transferred workspace ownership',
  'settings:update': 'Updated workspace settings',
  'settings:ai_update': 'Updated AI settings',
  'provider:update': 'Updated an AI provider',
  'provider:delete': 'Removed an AI provider',
  'provider:bind': 'Changed an AI provider binding',
};
const VERB: Record<string, string> = { POST: 'Created', PUT: 'Updated', PATCH: 'Updated', DELETE: 'Deleted' };

function describe(l: AuditLog): { title: string; detail: string } {
  if (NAMED_ACTIONS[l.action]) return { title: NAMED_ACTIONS[l.action], detail: l.endpoint || l.action };
  const m = /^(GET|POST|PUT|PATCH|DELETE)\s+(\S+)/.exec(l.action);
  if (m) {
    const resource = (l.resource_type || 'resource').replace(/_/g, ' ');
    return { title: `${VERB[m[1]] ?? m[1]} · ${resource}`, detail: m[2].replace(/^\/api\/v1/, '') };
  }
  return { title: l.action.replace(/[:._]/g, ' '), detail: l.resource_type };
}

function isoDaysAgo(days: number) {
  const d = new Date();
  d.setDate(d.getDate() - days);
  return d.toISOString().slice(0, 10);
}

function relative(iso: string) {
  const s = Math.round((Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 60) return 'Just now';
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  if (s < 86400) return `${Math.floor(s / 3600)} h ago`;
  return new Date(iso).toLocaleDateString();
}

function StatCard({ label, value, hint, icon }: { label: string; value: number; hint: string; icon: React.ReactNode }) {
  return (
    <Card className="p-4">
      <div className="flex items-start justify-between gap-2">
        <p className="text-[13px] font-medium text-secondary">{label}</p>
        <span className="flex h-8 w-8 items-center justify-center rounded-full border border-hairline bg-surface-subtle text-primary">
          {icon}
        </span>
      </div>
      <p className="mt-1 text-[26px] font-semibold leading-none text-primary">{value.toLocaleString()}</p>
      <p className="mt-2 text-xs text-secondary">{hint}</p>
    </Card>
  );
}

function AuditInner() {
  const [windowSel, setWindowSel] = useState<Window>('30');
  const [searchInput, setSearchInput] = useState('');
  const [search, setSearch] = useState('');
  const [activity, setActivity] = useState('');
  const [actor, setActor] = useState('');
  const [severity, setSeverity] = useState<'' | Severity>('');
  const [page, setPage] = useState(1);
  const [data, setData] = useState<AuditResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [members, setMembers] = useState<Member[]>([]);
  const [open, setOpen] = useState<string | null>(null);

  useEffect(() => {
    api<Member[]>('/api/users')
      .then((d) => setMembers(Array.isArray(d) ? d : []))
      .catch(() => setMembers([]));
  }, []);

  // Debounce the free-text search (server-side, across actor, action and endpoint).
  useEffect(() => {
    const t = setTimeout(() => {
      setSearch(searchInput.trim());
      setPage(1);
    }, 350);
    return () => clearTimeout(t);
  }, [searchInput]);

  const query = useMemo(() => {
    const p = new URLSearchParams({ page: String(page), per_page: String(PER_PAGE) });
    if (windowSel !== 'all') p.set('date_from', isoDaysAgo(Number(windowSel)));
    if (search) p.set('search', search);
    if (activity) p.set('action', activity);
    if (actor) p.set('actor', actor);
    if (severity) p.set('outcome', SEVERITY_OUTCOME[severity]);
    return p;
  }, [page, windowSel, search, activity, actor, severity]);

  const load = useCallback(() => {
    setLoading(true);
    setError('');
    api<AuditResponse>(`/api/audit?${query}`)
      .then((d) => setData({ ...d, logs: d.logs ?? [] }))
      .catch((e: Error) => setError(e.message || 'Could not load audit events.'))
      .finally(() => setLoading(false));
  }, [query]);
  useEffect(load, [load]);

  const memberById = useMemo(() => new Map(members.map((m) => [m.id, m])), [members]);
  const actorLabel = useCallback(
    (l: Pick<AuditLog, 'actor_name' | 'user_id'>) => {
      const id = l.user_id || /^(?:User|Super Admin):\s*(.+)$/.exec(l.actor_name)?.[1];
      const m = id ? memberById.get(id) : undefined;
      if (m) return m.name || m.email;
      if (l.actor_name.startsWith('Super Admin:')) return 'Platform administrator';
      if (l.actor_name === 'anonymous') return 'Signed-out visitor';
      return l.actor_name;
    },
    [memberById],
  );

  const logs = data?.logs ?? [];
  const warnings = logs.filter((l) => severityOf(l.outcome) === 'warning').length;
  const critical = logs.filter((l) => severityOf(l.outcome) === 'critical').length;
  const actorsOnPage = new Set(logs.map((l) => l.actor_name)).size;
  const latest = page === 1 && logs[0] ? relative(logs[0].created_at) : null;

  const actorOptions = useMemo(() => {
    const seen = new Map<string, string>();
    for (const m of members) seen.set(`User: ${m.id}`, m.name || m.email);
    for (const l of logs) if (!seen.has(l.actor_name)) seen.set(l.actor_name, actorLabel(l));
    if (actor && !seen.has(actor)) seen.set(actor, actor);
    return [{ value: '', label: 'All actors' }, ...Array.from(seen, ([value, label]) => ({ value, label }))];
  }, [members, logs, actor, actorLabel]);

  const hasFilters = !!(search || activity || actor || severity);
  const resetPage = <T,>(set: (v: T) => void) => (v: T) => {
    set(v);
    setPage(1);
  };

  const exportCsv = () => {
    const p = new URLSearchParams(query);
    p.delete('page');
    p.set('per_page', '10000');
    window.open(`/api/audit/export?${p}`, '_blank');
  };

  return (
    <PageContainer width="wide">
      <PageHeader
        title="Audit"
        description="A clear, chronological record of the changes and security events in your workspace."
        actions={
          <Button variant="secondary" icon={<Download size={14} />} onClick={exportCsv}>
            Export CSV
          </Button>
        }
      />

      <Card className="mb-4 overflow-hidden bg-gradient-to-br from-surface to-surface-subtle p-6">
        <div className="flex flex-col gap-6 md:flex-row md:items-start md:justify-between">
          <div className="max-w-[460px]">
            <span className="inline-flex items-center gap-1.5 rounded-full border border-hairline bg-surface px-2.5 py-0.5 text-[11px] font-medium text-primary">
              <ShieldCheck size={12} aria-hidden /> Append-only protection
            </span>
            <h2 className="mt-3 text-[22px] font-semibold tracking-tight text-primary">Know what changed, and why.</h2>
            <p className="mt-2 text-[13px] leading-relaxed text-secondary">
              Audit events are retained as an immutable trail. Use filters to narrow the view, then open any event for its
              full context.
            </p>
          </div>
          <dl className="grid grid-cols-2 gap-x-10 gap-y-4 text-[13px]">
            <div>
              <dt className="text-secondary">Viewing</dt>
              <dd className="font-semibold text-primary">{WINDOW_LABEL[windowSel]}</dd>
            </div>
            <div>
              <dt className="text-secondary">Latest event</dt>
              <dd className="font-semibold text-primary">{loading ? '…' : latest ?? (logs.length ? '—' : 'No activity')}</dd>
            </div>
            <div>
              <dt className="text-secondary">Access</dt>
              <dd className="flex items-center gap-1 font-semibold text-primary">
                <Lock size={12} aria-hidden /> Owners &amp; admins
              </dd>
            </div>
            <div>
              <dt className="text-secondary">Page</dt>
              <dd className="font-semibold text-primary">
                {page}
                {data && data.total_pages > 1 ? ` of ${data.total_pages}` : ''}
              </dd>
            </div>
          </dl>
        </div>
      </Card>

      <div className="mb-4 grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard label="Events shown" value={logs.length} hint={data ? `On this page · ${data.total.toLocaleString()} in range` : 'On this page'} icon={<Activity size={14} />} />
        <StatCard label="Warnings" value={warnings} hint={warnings ? 'Failed changes, needs a closer look' : 'Needs a closer look'} icon={<AlertTriangle size={14} />} />
        <StatCard label="Critical" value={critical} hint={critical ? 'Refused by policy' : 'Nothing critical here'} icon={<ShieldAlert size={14} />} />
        <StatCard label="Actors" value={actorsOnPage} hint="Distinct sources on page" icon={<User size={14} />} />
      </div>

      <Card className="mb-4 p-5">
        <h2 className="text-[15px] font-semibold text-primary">Find an event</h2>
        <p className="mt-0.5 text-[13px] text-secondary">Start with a time window, then narrow by source or event type.</p>
        <div className="mt-4 flex flex-wrap items-center justify-between gap-3">
          <span className="text-[13px] font-medium text-secondary">Time window</span>
          <PillTabs
            value={windowSel}
            onChange={resetPage(setWindowSel)}
            items={(['7', '30', '90', 'all'] as Window[]).map((w) => ({ value: w, label: WINDOW_LABEL[w] }))}
          />
        </div>
        <div className="mt-3 grid grid-cols-1 gap-2.5 md:grid-cols-4">
          <div className="relative">
            <Search size={14} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-secondary" />
            <input
              value={searchInput}
              onChange={(e) => setSearchInput(e.target.value)}
              placeholder="Search events"
              aria-label="Search events"
              className={cn(inputClass, 'h-9 py-0 pl-8 text-[13px]')}
            />
          </div>
          <Select ariaLabel="Activity" value={activity} onChange={resetPage(setActivity)} options={ACTIVITY} />
          <Select ariaLabel="Actors" value={actor} onChange={resetPage(setActor)} options={actorOptions} />
          <Select
            ariaLabel="Severity"
            value={severity}
            onChange={resetPage((v: string) => setSeverity(v as '' | Severity))}
            options={[
              { value: '', label: 'All severity' },
              { value: 'info', label: 'Info' },
              { value: 'warning', label: 'Warning' },
              { value: 'critical', label: 'Critical' },
            ]}
          />
        </div>
        <div className="mt-3 flex items-center justify-between text-xs text-secondary">
          <span>Newest events appear first.</span>
          {hasFilters && (
            <button
              type="button"
              className="font-semibold text-primary hover:underline"
              onClick={() => {
                setSearchInput('');
                setSearch('');
                setActivity('');
                setActor('');
                setSeverity('');
                setPage(1);
              }}
            >
              Clear filters
            </button>
          )}
        </div>
      </Card>

      {error && (
        <Notice kind="error" className="mb-4">
          {error}
        </Notice>
      )}

      <SectionCard
        title={<span className="text-[15px]">Activity history</span>}
        description={`${logs.length.toLocaleString()} ${logs.length === 1 ? 'event' : 'events'} shown on this page`}
        actions={
          <span className="flex items-center gap-1.5 text-xs text-secondary">
            <Clock size={13} aria-hidden /> Local time
          </span>
        }
        bodyClassName="p-0"
      >
        {loading && !data ? (
          <SkeletonRows rows={3} className="p-5" />
        ) : logs.length === 0 ? (
          <div className="p-5">
            <EmptyCard
              className="border-dashed py-10"
              icon={<Shield size={16} />}
              title={hasFilters ? 'No events match these filters' : 'No activity in this window'}
              description={hasFilters ? 'Clear a filter or widen the time window.' : 'Changes and security events will appear here as they happen.'}
            />
          </div>
        ) : (
          <ul className={cn('divide-y divide-hairline', loading && 'opacity-60')}>
            {logs.map((l) => {
              const sev = SEVERITY_META[severityOf(l.outcome)];
              const { title, detail } = describe(l);
              const expanded = open === l.id;
              return (
                <li key={l.id}>
                  <button
                    type="button"
                    onClick={() => setOpen(expanded ? null : l.id)}
                    aria-expanded={expanded}
                    className="flex w-full items-center gap-3 px-5 py-3 text-left transition hover:bg-surface-subtle"
                  >
                    <span className="inline-flex w-[84px] shrink-0 items-center gap-1 text-xs font-medium text-primary">
                      {sev.icon}
                      {sev.label}
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-sm font-semibold text-primary">{title}</span>
                      <span className="block truncate text-xs text-secondary">
                        {actorLabel(l)} · <span className="font-mono">{detail}</span>
                      </span>
                    </span>
                    <time dateTime={l.created_at} className="shrink-0 text-xs text-secondary">
                      {new Date(l.created_at).toLocaleString()}
                    </time>
                    <ChevronDown size={14} className={cn('shrink-0 text-secondary transition', expanded && 'rotate-180')} />
                  </button>
                  {expanded && (
                    <div className="border-t border-hairline bg-surface-subtle px-5 py-3">
                      <dl className="grid grid-cols-1 gap-x-6 gap-y-1.5 text-xs sm:grid-cols-2">
                        {[
                          ['Action', l.action],
                          ['Outcome', l.outcome],
                          ['Resource', `${l.resource_type}${l.resource_id ? ` · ${l.resource_id}` : ''}`],
                          ['Request', `${l.http_method ?? ''} ${l.endpoint ?? ''}`.trim() || '—'],
                          ['Duration', `${l.duration_ms} ms`],
                          ['IP address', l.ip_address || '—'],
                          ['Actor', l.actor_name],
                          ['Client', l.user_agent || '—'],
                        ].map(([k, v]) => (
                          <div key={k} className="flex min-w-0 gap-2">
                            <dt className="w-20 shrink-0 text-secondary">{k}</dt>
                            <dd className="min-w-0 break-all font-mono text-primary">{v}</dd>
                          </div>
                        ))}
                      </dl>
                      {(l.before_state || l.after_state) && (
                        <div className="mt-3 grid grid-cols-1 gap-2 sm:grid-cols-2">
                          {(['before_state', 'after_state'] as const).map((k) =>
                            l[k] && Object.keys(l[k]!).length > 0 ? (
                              <div key={k}>
                                <p className="mb-1 text-[11px] font-semibold text-secondary">{k === 'before_state' ? 'Before' : 'After'}</p>
                                <pre className="max-h-48 overflow-auto rounded-[10px] border border-hairline bg-surface p-2 text-[11px] text-primary">
                                  {JSON.stringify(l[k], null, 2)}
                                </pre>
                              </div>
                            ) : null,
                          )}
                        </div>
                      )}
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        )}
        {data && data.total_pages > 1 && (
          <div className="flex items-center justify-between border-t border-hairline px-5 py-3">
            <Button size="sm" variant="secondary" icon={<ChevronLeft size={13} />} disabled={page <= 1} onClick={() => setPage((p) => p - 1)}>
              Previous
            </Button>
            <span className="text-xs text-secondary">
              Page {page} of {data.total_pages}
            </span>
            <Button size="sm" variant="secondary" disabled={page >= data.total_pages} onClick={() => setPage((p) => p + 1)}>
              Next <ChevronRight size={13} />
            </Button>
          </div>
        )}
      </SectionCard>
    </PageContainer>
  );
}

export default function AuditPage() {
  const { user, loading } = useAuth();
  return (
    <DashboardLayout title="Audit" bare>
      {loading ? (
        <PageContainer>
          <SkeletonRows rows={3} />
        </PageContainer>
      ) : !isWorkspaceAdmin(user) ? (
        <PageContainer>
          <EmptyCard
            icon={<Lock size={17} />}
            title="Only owners and admins can view the audit trail"
            description="Ask the workspace owner if you need to know who changed something."
          />
        </PageContainer>
      ) : (
        <AuditInner />
      )}
    </DashboardLayout>
  );
}
