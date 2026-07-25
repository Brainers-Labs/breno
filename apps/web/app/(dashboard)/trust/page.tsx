'use client';

import React, { Suspense, useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'next/navigation';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Card } from '@/components/ui/card';
import { KpiTile } from '@/components/dashboard/kpi-tile';
import { ProgressBar } from '@/components/ui/progress-bar';
import { SEVERITY_STYLES, normalizeSeverity } from '@/components/ui/severity';
import {
  AlertTriangle, CheckCircle2, GitCompareArrows, Lightbulb, ShieldCheck,
  Activity, Percent, Radar as RadarIcon,
} from 'lucide-react';
import {
  Radar, RadarChart, PolarGrid, PolarAngleAxis, PolarRadiusAxis, ResponsiveContainer,
} from 'recharts';

interface TrustMetrics {
  avg_latency_ms: number;
  avg_tokens: number;
  avg_hallucination_rate: number;
  total_queries: number;
  conflict_count: number;
  alert_count: number;
}

interface TrustAlert {
  id: string;
  alert_type: string;
  severity: string;
  message: string;
  entity_id?: string;
  entity_type?: string;
  resolved: boolean;
  created_at: string;
}

interface KnowledgeConflict {
  id: string;
  entity_id: string;
  entity_type: string;
  property_name: string;
  val_a: string;
  source_a_id: string;
  source_a_type: string;
  val_b: string;
  source_b_id: string;
  source_b_type: string;
  status: string;
  resolution_notes?: string;
  resolved_by?: string;
  created_at: string;
}

interface Rollup {
  metric: string;
  total: number;
}

// Platform-usage radar: six axes scored from real usage counts, normalized
// relative to each other (the shape shows relative distribution across
// capabilities, not an absolute "out of 100" score — there's no such ceiling
// in the data).
const RADAR_AXES: Array<{ key: string; label: string }> = [
  { key: 'document_ingest', label: 'Documents' },
  { key: 'rag_query', label: 'Search' },
  { key: 'agent_run', label: 'Agents' },
  { key: 'workflow_run', label: 'Workflows' },
  { key: 'connector_sync', label: 'Connectors' },
  { key: 'memory', label: 'Memory' },
];

function TrustPageInner() {
  const searchParams = useSearchParams();
  const explainId = searchParams.get('explain');

  const [metrics, setMetrics] = useState<TrustMetrics | null>(null);
  const [alerts, setAlerts] = useState<TrustAlert[]>([]);
  const [conflicts, setConflicts] = useState<KnowledgeConflict[]>([]);
  const [radarData, setRadarData] = useState<Array<{ axis: string; value: number }>>([]);
  const [explanation, setExplanation] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [resolving, setResolving] = useState<string | null>(null);
  const [resolveNotes, setResolveNotes] = useState('');

  const load = useCallback(() => {
    setLoading(true);
    setError(null);
    Promise.all([
      fetch('/api/trust/metrics').then(r => r.json()),
      fetch('/api/trust/alerts').then(r => r.json()),
      fetch('/api/trust/conflicts').then(r => r.json()),
      fetch('/api/usage?days=30').then(r => r.json()),
      fetch('/api/memory/metrics').then(r => r.json()).catch(() => null),
    ])
      .then(([m, a, c, usage, mem]) => {
        if (m.success === false || a.success === false || c.success === false) {
          setError('The trust service returned an error. Try again shortly.');
          return;
        }
        setMetrics(m.data ?? null);
        setAlerts(Array.isArray(a.data) ? a.data : []);
        setConflicts(Array.isArray(c.data) ? c.data : []);

        const rollups: Rollup[] = usage?.data?.usage ?? usage?.usage ?? [];
        const memActive: number = mem?.data?.active_records ?? mem?.active_records ?? 0;
        const raw = RADAR_AXES.map(({ key, label }) => ({
          axis: label,
          value: key === 'memory' ? memActive : (rollups.find(r => r.metric === key)?.total ?? 0),
        }));
        const max = Math.max(1, ...raw.map(r => r.value));
        setRadarData(raw.map(r => ({ axis: r.axis, value: Math.round((r.value / max) * 100) })));
      })
      .catch(() => setError('Failed to reach the trust service.'))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => { load(); }, [load]);

  useEffect(() => {
    if (!explainId) return;
    fetch(`/api/trust/explain/${explainId}`)
      .then(r => r.json())
      .then(d => setExplanation(d.data?.explanation ?? null))
      .catch(() => setExplanation(null));
  }, [explainId]);

  const submitResolve = (id: string) => {
    fetch(`/api/trust/conflicts/${id}/resolve`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ notes: resolveNotes, resolved_by: 'dashboard' }),
    })
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setError(d.error?.message || 'Resolution failed.');
          return;
        }
        setResolving(null);
        setResolveNotes('');
        load();
      })
      .catch(() => setError('Failed to resolve the conflict.'));
  };

  const pendingConflicts = conflicts.filter(c => c.status !== 'resolved');

  // Group unresolved alerts by severity for the Issues by Risk panel.
  const severityCounts: Record<string, number> = { critical: 0, high: 0, medium: 0, low: 0 };
  for (const a of alerts) {
    if (a.resolved) continue;
    severityCounts[normalizeSeverity(a.severity)] = (severityCounts[normalizeSeverity(a.severity)] ?? 0) + 1;
  }
  const totalOpenIssues = severityCounts.critical + severityCounts.high + severityCounts.medium + severityCounts.low;
  const severityMax = Math.max(1, ...Object.values(severityCounts));

  return (
    <DashboardLayout title="Trust & Explainability">
      <div className="space-y-8 max-w-6xl mx-auto font-sans text-slate-700 dark:text-av-mist">

        <div className="flex flex-col gap-2">
          <h2 className="font-display text-2xl font-bold text-slate-800 dark:text-white tracking-tight">Evidence & Trust Console</h2>
          <p className="text-sm text-slate-500 dark:text-av-faint max-w-xl">
            Grounding audits, knowledge conflicts, and hallucination alerts for this organization&apos;s AI answers.
          </p>
        </div>

        {error && (
          <div className="p-4 border border-red-500/30 bg-red-500/10 rounded-xl text-sm text-red-400">
            {error}
          </div>
        )}

        {/* Answer explanation (deep-linked from Search via ?explain=) */}
        {explainId && (
          <Card className="p-6 space-y-3 border-electric/30 dark:border-electric/30">
            <h3 className="font-display font-bold text-slate-800 dark:text-white text-sm flex items-center gap-2">
              <Lightbulb size={16} className="text-electric" />
              Why this answer? — reasoning trace {explainId.slice(0, 8)}
            </h3>
            {explanation ? (
              <pre className="text-xs text-slate-500 dark:text-av-mist whitespace-pre-wrap font-mono leading-relaxed">{explanation}</pre>
            ) : (
              <p className="text-xs text-slate-500 dark:text-av-faint">No reasoning trace is available for this answer.</p>
            )}
          </Card>
        )}

        {/* Metric tiles */}
        <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
          <KpiTile label="Queries Audited" value={metrics ? metrics.total_queries.toLocaleString() : '—'} detail="Last 30 days" icon={Activity} tone="primary" loading={loading} />
          <KpiTile label="Avg Hallucination Rate" value={metrics ? `${(metrics.avg_hallucination_rate * 100).toFixed(1)}%` : '—'} detail="Grounding audit" icon={Percent} tone="accent" loading={loading} />
          <KpiTile label="Open Conflicts" value={metrics ? String(metrics.conflict_count) : '—'} detail="Knowledge graph" icon={GitCompareArrows} tone="info" loading={loading} />
          <KpiTile label="Active Alerts" value={metrics ? String(metrics.alert_count) : '—'} detail="Unresolved" icon={AlertTriangle} tone="danger" loading={loading} />
        </div>

        {/* Platform usage radar + Issues by Risk */}
        <div className="grid lg:grid-cols-2 gap-6">
          <Card className="p-6">
            <h3 className="font-display font-bold text-slate-800 dark:text-white text-sm flex items-center gap-2 mb-1">
              <RadarIcon size={16} className="text-electric" />
              Platform Usage
            </h3>
            <p className="text-[11px] text-slate-400 dark:text-av-faint mb-4">
              Relative activity across capabilities, last 30 days — each axis scaled against the org&apos;s own highest metric.
            </p>
            {loading ? (
              <div className="h-64 rounded-xl bg-slate-200 dark:bg-white/[0.04] animate-pulse" />
            ) : (
              <ResponsiveContainer width="100%" height={260}>
                <RadarChart data={radarData} outerRadius="75%">
                  <PolarGrid stroke="rgba(255,255,255,0.08)" />
                  <PolarAngleAxis dataKey="axis" tick={{ fill: '#A6ADBB', fontSize: 11, fontWeight: 600 }} />
                  <PolarRadiusAxis domain={[0, 100]} tick={false} axisLine={false} />
                  <Radar dataKey="value" stroke="#6366F1" fill="#6366F1" fillOpacity={0.28} strokeWidth={2} />
                </RadarChart>
              </ResponsiveContainer>
            )}
          </Card>

          <Card className="p-6 space-y-4">
            <div className="flex items-center justify-between">
              <h3 className="font-display font-bold text-slate-800 dark:text-white text-sm flex items-center gap-2">
                <AlertTriangle size={16} className="text-av-amber dark:text-av-amber" />
                Issues by Risk
              </h3>
              <span className="text-xs font-mono text-slate-500 dark:text-av-faint">{totalOpenIssues} total risk</span>
            </div>
            {loading ? (
              <div className="h-40 rounded-xl bg-slate-200 dark:bg-white/[0.04] animate-pulse" />
            ) : totalOpenIssues === 0 ? (
              <p className="py-8 text-center text-sm text-slate-600 dark:text-av-faint flex items-center justify-center gap-2">
                <ShieldCheck size={16} className="text-av-emerald" /> No open trust issues.
              </p>
            ) : (
              <div className="space-y-4">
                {(['critical', 'high', 'medium', 'low'] as const).map(level => (
                  <ProgressBar
                    key={level}
                    label={SEVERITY_STYLES[level].label}
                    value={severityCounts[level]}
                    max={severityMax}
                    color={SEVERITY_STYLES[level].hex}
                  />
                ))}
              </div>
            )}
          </Card>
        </div>

        {/* Alerts */}
        <Card className="p-6 space-y-4">
          <h3 className="font-display font-bold text-slate-800 dark:text-white text-sm flex items-center gap-2">
            <AlertTriangle size={16} className="text-av-amber" />
            Trust Alerts
          </h3>
          {loading && <div className="h-16 rounded-xl bg-slate-200 dark:bg-white/[0.04] animate-pulse" />}
          {!loading && alerts.length === 0 && (
            <p className="py-6 text-center text-sm text-slate-600 dark:text-av-faint flex items-center justify-center gap-2">
              <ShieldCheck size={16} className="text-av-emerald" /> No trust alerts for this organization.
            </p>
          )}
          <div className="space-y-2">
            {alerts.map(a => {
              const sev = SEVERITY_STYLES[normalizeSeverity(a.severity)];
              return (
                <div key={a.id} className="flex items-start justify-between gap-4 p-3 bg-slate-50 dark:bg-white/[0.03] border border-slate-200 dark:border-white/[0.06] rounded-xl">
                  <div className="space-y-1">
                    <div className="flex items-center gap-2">
                      <span className={`text-[11px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full ${sev.chip}`}>
                        {a.severity}
                      </span>
                      <span className="px-2 py-0.5 rounded bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/[0.08] text-[11px] font-mono text-electric">
                        {a.alert_type}
                      </span>
                    </div>
                    <p className="text-xs text-slate-500 dark:text-av-mist">{a.message}</p>
                  </div>
                  <span className="text-[11px] text-slate-600 dark:text-av-faint font-mono whitespace-nowrap">
                    {new Date(a.created_at).toLocaleString()}
                  </span>
                </div>
              );
            })}
          </div>
        </Card>

        {/* Conflicts */}
        <Card className="p-6 space-y-4">
          <h3 className="font-display font-bold text-slate-800 dark:text-white text-sm flex items-center gap-2">
            <GitCompareArrows size={16} className="text-electric" />
            Knowledge Conflicts ({pendingConflicts.length} pending)
          </h3>
          {loading && <div className="h-24 rounded-xl bg-slate-200 dark:bg-white/[0.04] animate-pulse" />}
          {!loading && conflicts.length === 0 && (
            <p className="py-6 text-center text-sm text-slate-600 dark:text-av-faint flex items-center justify-center gap-2">
              <CheckCircle2 size={16} className="text-av-emerald" /> No knowledge conflicts detected.
            </p>
          )}
          <div className="space-y-3">
            {conflicts.map(c => (
              <div key={c.id} className="p-4 bg-slate-50 dark:bg-white/[0.03] border border-slate-200 dark:border-white/[0.06] rounded-xl space-y-3">
                <div className="flex items-center justify-between gap-3">
                  <span className="text-xs font-semibold text-slate-700 dark:text-av-mist font-mono">
                    {c.entity_type}/{c.entity_id} · {c.property_name}
                  </span>
                  <span className={`text-[11px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full ${c.status === 'resolved' ? SEVERITY_STYLES.success.chip : SEVERITY_STYLES.medium.chip}`}>
                    {c.status}
                  </span>
                </div>

                <div className="grid md:grid-cols-2 gap-3">
                  <div className="p-3 rounded-lg bg-white/90 dark:bg-av-canvas/60 border border-slate-200 dark:border-white/[0.06]">
                    <span className="text-[11px] uppercase font-bold tracking-wider text-slate-500 dark:text-av-faint block mb-1">
                      Value A · {c.source_a_type} ({c.source_a_id.slice(0, 12)})
                    </span>
                    <p className="text-xs text-slate-700 dark:text-av-mist">{c.val_a}</p>
                  </div>
                  <div className="p-3 rounded-lg bg-white/90 dark:bg-av-canvas/60 border border-slate-200 dark:border-white/[0.06]">
                    <span className="text-[11px] uppercase font-bold tracking-wider text-slate-500 dark:text-av-faint block mb-1">
                      Value B · {c.source_b_type} ({c.source_b_id.slice(0, 12)})
                    </span>
                    <p className="text-xs text-slate-700 dark:text-av-mist">{c.val_b}</p>
                  </div>
                </div>

                {c.status === 'resolved' ? (
                  <p className="text-[11px] text-slate-500 dark:text-av-faint">
                    Resolved by <span className="text-slate-500 dark:text-av-mist font-semibold">{c.resolved_by || 'unknown'}</span>
                    {c.resolution_notes ? <> — {c.resolution_notes}</> : null}
                  </p>
                ) : resolving === c.id ? (
                  <div className="flex items-center gap-2">
                    <input
                      autoFocus
                      value={resolveNotes}
                      onChange={e => setResolveNotes(e.target.value)}
                      placeholder="Resolution notes (which value is correct, and why)"
                      className="flex-1 px-3 py-2 rounded-lg bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/[0.08] text-xs text-slate-700 dark:text-av-mist placeholder:text-slate-400 dark:placeholder:text-av-faint focus:border-electric/50 focus:outline-none"
                    />
                    <button
                      onClick={() => submitResolve(c.id)}
                      disabled={resolveNotes.trim().length === 0}
                      className="px-3 py-2 rounded-lg bg-electric hover:bg-electric/90 disabled:opacity-40 text-xs font-bold text-white transition"
                    >
                      Confirm
                    </button>
                    <button
                      onClick={() => { setResolving(null); setResolveNotes(''); }}
                      className="px-3 py-2 rounded-lg border border-slate-300 dark:border-white/[0.08] text-xs font-semibold text-slate-500 dark:text-av-faint hover:text-slate-900 dark:hover:text-white transition"
                    >
                      Cancel
                    </button>
                  </div>
                ) : (
                  <button
                    onClick={() => setResolving(c.id)}
                    className="px-3 py-1.5 rounded-lg border border-electric/40 text-[11px] font-bold text-electric hover:bg-electric/10 transition"
                  >
                    Resolve conflict
                  </button>
                )}
              </div>
            ))}
          </div>
        </Card>

      </div>
    </DashboardLayout>
  );
}

export default function TrustPage() {
  // useSearchParams requires a Suspense boundary during prerender.
  return (
    <Suspense fallback={null}>
      <TrustPageInner />
    </Suspense>
  );
}
