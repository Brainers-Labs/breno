'use client';

import React, { useEffect, useState, useCallback } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Card } from '@/components/ui/card';
import { SEVERITY_STYLES, normalizeSeverity } from '@/components/ui/severity';
import { ShieldAlert, Search, Download, ChevronLeft, ChevronRight, Filter, X } from 'lucide-react';

interface AuditLog {
  id: string;
  actor_name: string;
  action: string;
  resource_type: string;
  resource_id: string;
  endpoint: string;
  http_method: string;
  duration_ms: number;
  ip_address: string;
  outcome: string;
  created_at: string;
}

interface AuditResponse {
  logs: AuditLog[];
  total: number;
  page: number;
  per_page: number;
  total_pages: number;
}

const PER_PAGE = 25;

export default function AdminAuditPage() {
  const [data, setData] = useState<AuditResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  // Filters
  const [search, setSearch] = useState('');
  const [searchInput, setSearchInput] = useState('');
  const [actor, setActor] = useState('');
  const [action, setAction] = useState('');
  const [outcome, setOutcome] = useState('');
  const [dateFrom, setDateFrom] = useState('');
  const [dateTo, setDateTo] = useState('');
  const [page, setPage] = useState(1);
  const [showFilters, setShowFilters] = useState(false);

  const fetchLogs = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const params = new URLSearchParams({ page: String(page), per_page: String(PER_PAGE) });
      if (search) params.set('search', search);
      if (actor) params.set('actor', actor);
      if (action) params.set('action', action);
      if (outcome) params.set('outcome', outcome);
      if (dateFrom) params.set('date_from', dateFrom);
      if (dateTo) params.set('date_to', dateTo);

      const res = await fetch(`/api/audit?${params}`);
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const json = await res.json();
      setData(json);
    } catch {
      setError('Failed to load audit logs. Please try again.');
    } finally {
      setLoading(false);
    }
  }, [page, search, actor, action, outcome, dateFrom, dateTo]);

  useEffect(() => { fetchLogs(); }, [fetchLogs]);

  const handleSearch = (e: React.FormEvent) => {
    e.preventDefault();
    setPage(1);
    setSearch(searchInput);
  };

  const clearFilters = () => {
    setSearch('');
    setSearchInput('');
    setActor('');
    setAction('');
    setOutcome('');
    setDateFrom('');
    setDateTo('');
    setPage(1);
  };

  const hasActiveFilters = search || actor || action || outcome || dateFrom || dateTo;

  const handleExportCsv = () => {
    const params = new URLSearchParams();
    if (search) params.set('search', search);
    if (actor) params.set('actor', actor);
    if (action) params.set('action', action);
    if (outcome) params.set('outcome', outcome);
    if (dateFrom) params.set('date_from', dateFrom);
    if (dateTo) params.set('date_to', dateTo);
    params.set('per_page', '10000');
    window.open(`/api/audit/export?${params}`, '_blank');
  };

  const handleExportJson = () => {
    const logs = data?.logs ?? [];
    const blob = new Blob([JSON.stringify(logs, null, 2)], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `audit-export-${new Date().toISOString().slice(0, 10)}.json`;
    a.click();
    URL.revokeObjectURL(url);
  };

  const totalPages = data?.total_pages ?? 1;
  const total = data?.total ?? 0;
  const start = total === 0 ? 0 : (page - 1) * PER_PAGE + 1;
  const end = Math.min(page * PER_PAGE, total);

  return (
    <DashboardLayout title="Immutable Audit Trails">
      <div className="space-y-6 max-w-7xl mx-auto select-none font-sans text-slate-700 dark:text-av-mist">

        {/* Header */}
        <div className="flex flex-col gap-2">
          <h2 className="font-display text-2xl font-bold text-slate-800 dark:text-white tracking-tight">Audit Logging Registry</h2>
          <p className="text-sm text-slate-500 dark:text-av-faint max-w-xl">
            Immutable forensic logs capturing actors, endpoints, latencies, and transaction outcomes.
          </p>
        </div>

        {/* Search & Actions Bar */}
        <div className="flex items-center gap-3 flex-wrap">
          <form onSubmit={handleSearch} className="flex-1 min-w-[240px] max-w-md relative">
            <Search size={14} className="absolute left-3 top-1/2 -translate-y-1/2 text-slate-400 dark:text-av-faint" />
            <input
              type="text"
              value={searchInput}
              onChange={e => setSearchInput(e.target.value)}
              placeholder="Search actors, actions, endpoints..."
              className="w-full pl-9 pr-4 py-2 rounded-lg border border-slate-200 dark:border-white/[0.08] bg-white dark:bg-av-surface/60 text-xs text-slate-700 dark:text-av-mist placeholder:text-slate-400 dark:placeholder:text-av-faint focus:outline-none focus:ring-2 focus:ring-brand-emerald/50"
            />
          </form>

          <button
            onClick={() => setShowFilters(!showFilters)}
            className={`flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium border transition ${
              showFilters
                ? 'bg-brand-soft-mint/30 dark:bg-brand-forest border-brand-emerald/30 text-brand-emerald dark:text-brand-mint'
                : 'border-slate-200 dark:border-white/[0.08] text-slate-500 dark:text-av-faint hover:text-slate-700 dark:hover:text-av-mist'
            }`}
          >
            <Filter size={14} />
            Filters
          </button>

          <div className="relative group">
            <button className="flex items-center gap-1.5 px-3 py-2 rounded-lg text-xs font-medium border border-slate-200 dark:border-white/[0.08] text-slate-500 dark:text-av-faint hover:text-slate-700 dark:hover:text-av-mist transition">
              <Download size={14} />
              Export
            </button>
            <div className="absolute right-0 top-full mt-1 w-36 bg-white dark:bg-av-surface-2 dark:backdrop-blur-xl border border-slate-200 dark:border-white/[0.08] rounded-lg shadow-lg dark:shadow-[0_4px_16px_rgba(0,0,0,0.35)] opacity-0 pointer-events-none group-hover:opacity-100 group-hover:pointer-events-auto transition z-10">
              <button onClick={handleExportCsv} className="w-full px-3 py-2 text-xs text-left text-slate-700 dark:text-av-mist hover:bg-slate-50 dark:hover:bg-white/[0.06] rounded-t-lg">
                Export as CSV
              </button>
              <button onClick={handleExportJson} className="w-full px-3 py-2 text-xs text-left text-slate-700 dark:text-av-mist hover:bg-slate-50 dark:hover:bg-white/[0.06] rounded-b-lg border-t border-slate-100 dark:border-white/[0.08]">
                Export as JSON
              </button>
            </div>
          </div>
        </div>

        {/* Filter Panel */}
        {showFilters && (
          <Card className="p-4 space-y-4">
            <div className="flex items-center justify-between">
              <h4 className="text-[11px] font-bold uppercase tracking-wider text-slate-500 dark:text-av-faint">Advanced Filters</h4>
              {hasActiveFilters && (
                <button onClick={clearFilters} className="flex items-center gap-1 text-[11px] text-brand-emerald dark:text-brand-mint hover:text-indigo-600 dark:hover:text-white">
                  <X size={12} />
                  Clear all
                </button>
              )}
            </div>
            <div className="grid grid-cols-2 md:grid-cols-3 lg:grid-cols-5 gap-3">
              <div className="space-y-1">
                <label className="text-[11px] font-bold uppercase text-slate-400 dark:text-av-faint">Actor</label>
                <input
                  type="text"
                  value={actor}
                  onChange={e => { setActor(e.target.value); setPage(1); }}
                  placeholder="e.g. User: abc-123"
                  className="w-full px-3 py-1.5 rounded-lg border border-slate-200 dark:border-white/[0.08] bg-white dark:bg-av-surface/60 text-xs text-slate-700 dark:text-av-mist focus:outline-none focus:ring-2 focus:ring-brand-emerald/50"
                />
              </div>
              <div className="space-y-1">
                <label className="text-[11px] font-bold uppercase text-slate-400 dark:text-av-faint">Action</label>
                <input
                  type="text"
                  value={action}
                  onChange={e => { setAction(e.target.value); setPage(1); }}
                  placeholder="e.g. POST /api/..."
                  className="w-full px-3 py-1.5 rounded-lg border border-slate-200 dark:border-white/[0.08] bg-white dark:bg-av-surface/60 text-xs text-slate-700 dark:text-av-mist focus:outline-none focus:ring-2 focus:ring-brand-emerald/50"
                />
              </div>
              <div className="space-y-1">
                <label className="text-[11px] font-bold uppercase text-slate-400 dark:text-av-faint">Outcome</label>
                <select
                  value={outcome}
                  onChange={e => { setOutcome(e.target.value); setPage(1); }}
                  className="w-full px-3 py-1.5 rounded-lg border border-slate-200 dark:border-white/[0.08] bg-white dark:bg-av-surface/60 text-xs text-slate-700 dark:text-av-mist focus:outline-none focus:ring-2 focus:ring-brand-emerald/50"
                >
                  <option value="">All</option>
                  <option value="success">Success</option>
                  <option value="failure">Failure</option>
                </select>
              </div>
              <div className="space-y-1">
                <label className="text-[11px] font-bold uppercase text-slate-400 dark:text-av-faint">From</label>
                <input
                  type="date"
                  value={dateFrom}
                  onChange={e => { setDateFrom(e.target.value); setPage(1); }}
                  className="w-full px-3 py-1.5 rounded-lg border border-slate-200 dark:border-white/[0.08] bg-white dark:bg-av-surface/60 text-xs text-slate-700 dark:text-av-mist focus:outline-none focus:ring-2 focus:ring-brand-emerald/50"
                />
              </div>
              <div className="space-y-1">
                <label className="text-[11px] font-bold uppercase text-slate-400 dark:text-av-faint">To</label>
                <input
                  type="date"
                  value={dateTo}
                  onChange={e => { setDateTo(e.target.value); setPage(1); }}
                  className="w-full px-3 py-1.5 rounded-lg border border-slate-200 dark:border-white/[0.08] bg-white dark:bg-av-surface/60 text-xs text-slate-700 dark:text-av-mist focus:outline-none focus:ring-2 focus:ring-brand-emerald/50"
                />
              </div>
            </div>
          </Card>
        )}

        {/* Results Summary */}
        {data && (
          <div className="flex items-center justify-between text-xs text-slate-500 dark:text-av-faint">
            <span>
              {total === 0
                ? 'No entries found'
                : `Showing ${start.toLocaleString()}–${end.toLocaleString()} of ${total.toLocaleString()} entries`}
            </span>
            {hasActiveFilters && (
              <span className="flex items-center gap-1 text-brand-emerald dark:text-brand-mint">
                <Filter size={10} />
                Filtered
              </span>
            )}
          </div>
        )}

        {/* Error State */}
        {error && (
          <div className="p-4 border border-red-500/30 bg-red-500/10 rounded-xl text-sm text-red-400">{error}</div>
        )}

        {/* Audit Table */}
        <Card className="p-6 space-y-4">
          <h3 className="font-display font-bold text-slate-800 dark:text-white text-sm flex items-center gap-2">
            <ShieldAlert size={16} className="text-brand-emerald dark:text-brand-mint" />
            Audit Action Trails
          </h3>

          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-slate-200 dark:border-white/[0.08] text-[11px] uppercase font-bold tracking-wider text-slate-500 dark:text-av-faint">
                  <th className="pb-3">Timestamp</th>
                  <th className="pb-3">Actor</th>
                  <th className="pb-3">Action</th>
                  <th className="pb-3">Resource Target</th>
                  <th className="pb-3">Endpoint / Method</th>
                  <th className="pb-3 text-center">Latency</th>
                  <th className="pb-3 text-right">Outcome</th>
                </tr>
              </thead>
              <tbody>
                {loading && (
                  <tr>
                    <td colSpan={7} className="py-12 text-center text-slate-400 dark:text-av-faint">
                      <div className="flex items-center justify-center gap-2">
                        <div className="w-4 h-4 border-2 border-brand-emerald border-t-transparent rounded-full animate-spin" />
                        Loading audit logs...
                      </div>
                    </td>
                  </tr>
                )}
                {!loading && data && data.logs.length === 0 && (
                  <tr>
                    <td colSpan={7} className="py-12 text-center text-slate-600 dark:text-av-faint">
                      {hasActiveFilters ? 'No logs match your filters.' : 'No audit logs captured yet in this tenant.'}
                    </td>
                  </tr>
                )}
                {!loading && data && data.logs.map(l => {
                  const outcomeStyle = SEVERITY_STYLES[l.outcome === 'success' ? 'success' : normalizeSeverity(l.outcome)];
                  return (
                    <tr key={l.id} className="border-b border-slate-200 dark:border-white/[0.06] hover:bg-slate-100 dark:hover:bg-white/[0.03] transition">
                      <td className="py-3.5 pr-4 text-slate-500 dark:text-av-faint font-mono text-[11px]">
                        {new Date(l.created_at).toLocaleString()}
                      </td>
                      <td className="py-3.5 text-slate-800 dark:text-white font-semibold max-w-[160px] truncate" title={l.actor_name}>
                        {l.actor_name}
                      </td>
                      <td className="py-3.5">
                        <span className="px-2 py-0.5 rounded bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/[0.08] text-[11px] font-mono text-brand-emerald dark:text-brand-mint">
                          {l.action}
                        </span>
                      </td>
                      <td className="py-3.5 font-mono text-[11px] text-slate-500 dark:text-av-faint max-w-[120px] truncate" title={l.resource_id}>
                        {l.resource_type} ({l.resource_id ? l.resource_id.slice(0, 8) : '—'})
                      </td>
                      <td className="py-3.5">
                        <span className="text-slate-500 dark:text-av-mist font-bold font-mono mr-1.5">{l.http_method}</span>
                        <span className="text-slate-500 dark:text-av-faint font-mono text-[11px]">{l.endpoint}</span>
                      </td>
                      <td className="py-3.5 text-center font-mono dark:text-av-mist">{l.duration_ms}ms</td>
                      <td className="py-3.5 text-right">
                        <span className={`text-[11px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full ${outcomeStyle.chip}`}>
                          {l.outcome}
                        </span>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>

          {/* Pagination */}
          {data && data.total_pages > 1 && (
            <div className="flex items-center justify-between pt-2">
              <button
                onClick={() => setPage(p => Math.max(1, p - 1))}
                disabled={page <= 1}
                className="flex items-center gap-1 px-3 py-1.5 rounded-lg text-xs font-medium border border-slate-200 dark:border-white/[0.08] text-slate-500 dark:text-av-faint hover:text-slate-700 dark:hover:text-white disabled:opacity-30 disabled:cursor-not-allowed transition"
              >
                <ChevronLeft size={14} />
                Previous
              </button>

              <div className="flex items-center gap-1">
                {Array.from({ length: Math.min(totalPages, 7) }, (_, i) => {
                  let pageNum: number;
                  if (totalPages <= 7) {
                    pageNum = i + 1;
                  } else if (page <= 4) {
                    pageNum = i + 1;
                  } else if (page >= totalPages - 3) {
                    pageNum = totalPages - 6 + i;
                  } else {
                    pageNum = page - 3 + i;
                  }
                  return (
                    <button
                      key={pageNum}
                      onClick={() => setPage(pageNum)}
                      className={`w-8 h-8 rounded-lg text-xs font-medium transition ${
                        page === pageNum
                          ? 'bg-brand-emerald text-white'
                          : 'text-slate-500 dark:text-av-faint hover:bg-slate-100 dark:hover:bg-white/[0.06]'
                      }`}
                    >
                      {pageNum}
                    </button>
                  );
                })}
              </div>

              <button
                onClick={() => setPage(p => Math.min(totalPages, p + 1))}
                disabled={page >= totalPages}
                className="flex items-center gap-1 px-3 py-1.5 rounded-lg text-xs font-medium border border-slate-200 dark:border-white/[0.08] text-slate-500 dark:text-av-faint hover:text-slate-700 dark:hover:text-white disabled:opacity-30 disabled:cursor-not-allowed transition"
              >
                Next
                <ChevronRight size={14} />
              </button>
            </div>
          )}
        </Card>
      </div>
    </DashboardLayout>
  );
}
