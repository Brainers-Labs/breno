'use client';

import React, { Suspense, useCallback, useEffect, useState } from 'react';
import { useSearchParams } from 'next/navigation';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { AlertTriangle, CheckCircle2, GitCompareArrows, Lightbulb, ShieldCheck } from 'lucide-react';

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

const severityStyles: Record<string, string> = {
  critical: 'border-rose-500/40 bg-rose-500/10 text-rose-400',
  high: 'border-rose-500/30 bg-rose-500/10 text-rose-400',
  medium: 'border-amber-500/30 bg-amber-500/10 text-amber-400',
  low: 'border-slate-300 dark:border-slate-500/30 bg-slate-100 dark:bg-slate-500/10 text-slate-500 dark:text-slate-400',
};

function TrustPageInner() {
  const searchParams = useSearchParams();
  const explainId = searchParams.get('explain');

  const [metrics, setMetrics] = useState<TrustMetrics | null>(null);
  const [alerts, setAlerts] = useState<TrustAlert[]>([]);
  const [conflicts, setConflicts] = useState<KnowledgeConflict[]>([]);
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
    ])
      .then(([m, a, c]) => {
        if (m.success === false || a.success === false || c.success === false) {
          setError('The trust service returned an error. Try again shortly.');
          return;
        }
        setMetrics(m.data ?? null);
        setAlerts(Array.isArray(a.data) ? a.data : []);
        setConflicts(Array.isArray(c.data) ? c.data : []);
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

  return (
    <DashboardLayout title="Trust & Explainability">
      <div className="space-y-8 max-w-6xl mx-auto font-sans text-slate-700 dark:text-slate-300">

        <div className="flex flex-col gap-2">
          <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight">Evidence & Trust Console</h2>
          <p className="text-sm text-slate-500 max-w-xl">
            Grounding audits, knowledge conflicts, and hallucination alerts for this organization&apos;s AI answers.
          </p>
        </div>

        {error && (
          <div className="p-4 border border-rose-500/30 bg-rose-500/10 rounded-xl text-sm text-rose-300">
            {error}
          </div>
        )}

        {/* Answer explanation (deep-linked from Search via ?explain=) */}
        {explainId && (
          <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-indigo-500/30 rounded-2xl space-y-3 backdrop-blur-md">
            <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
              <Lightbulb size={16} className="text-indigo-400" />
              Why this answer? — reasoning trace {explainId.slice(0, 8)}
            </h3>
            {explanation ? (
              <pre className="text-xs text-slate-500 dark:text-slate-400 whitespace-pre-wrap font-mono leading-relaxed">{explanation}</pre>
            ) : (
              <p className="text-xs text-slate-500">No reasoning trace is available for this answer.</p>
            )}
          </div>
        )}

        {/* Metric tiles */}
        <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
          {[
            { label: 'Queries Audited', value: metrics ? String(metrics.total_queries) : '—' },
            { label: 'Avg Hallucination Rate', value: metrics ? `${(metrics.avg_hallucination_rate * 100).toFixed(1)}%` : '—' },
            { label: 'Open Conflicts', value: metrics ? String(metrics.conflict_count) : '—' },
            { label: 'Active Alerts', value: metrics ? String(metrics.alert_count) : '—' },
          ].map(tile => (
            <div key={tile.label} className="p-5 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl backdrop-blur-sm">
              <span className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">{tile.label}</span>
              <div className="text-3xl font-extrabold text-slate-800 dark:text-slate-200 mt-2">
                {loading ? <span className="inline-block h-8 w-16 rounded bg-slate-100 dark:bg-slate-800 animate-pulse" /> : tile.value}
              </div>
            </div>
          ))}
        </div>

        {/* Alerts */}
        <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
            <AlertTriangle size={16} className="text-amber-400" />
            Trust Alerts
          </h3>
          {loading && <div className="h-16 rounded-xl bg-slate-200 dark:bg-slate-800/60 animate-pulse" />}
          {!loading && alerts.length === 0 && (
            <p className="py-6 text-center text-sm text-slate-600 dark:text-slate-400 flex items-center justify-center gap-2">
              <ShieldCheck size={16} className="text-emerald-500" /> No trust alerts for this organization.
            </p>
          )}
          <div className="space-y-2">
            {alerts.map(a => (
              <div key={a.id} className="flex items-start justify-between gap-4 p-3 bg-slate-50 dark:bg-slate-950/40 border border-slate-200 dark:border-slate-800/60 rounded-xl">
                <div className="space-y-1">
                  <div className="flex items-center gap-2">
                    <span className={`text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${severityStyles[a.severity] || severityStyles.low}`}>
                      {a.severity}
                    </span>
                    <span className="px-2 py-0.5 rounded bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-[10px] font-mono text-indigo-400">
                      {a.alert_type}
                    </span>
                  </div>
                  <p className="text-xs text-slate-500 dark:text-slate-400">{a.message}</p>
                </div>
                <span className="text-[10px] text-slate-600 dark:text-slate-400 font-mono whitespace-nowrap">
                  {new Date(a.created_at).toLocaleString()}
                </span>
              </div>
            ))}
          </div>
        </div>

        {/* Conflicts */}
        <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
            <GitCompareArrows size={16} className="text-indigo-400" />
            Knowledge Conflicts ({pendingConflicts.length} pending)
          </h3>
          {loading && <div className="h-24 rounded-xl bg-slate-200 dark:bg-slate-800/60 animate-pulse" />}
          {!loading && conflicts.length === 0 && (
            <p className="py-6 text-center text-sm text-slate-600 dark:text-slate-400 flex items-center justify-center gap-2">
              <CheckCircle2 size={16} className="text-emerald-500" /> No knowledge conflicts detected.
            </p>
          )}
          <div className="space-y-3">
            {conflicts.map(c => (
              <div key={c.id} className="p-4 bg-slate-50 dark:bg-slate-950/40 border border-slate-200 dark:border-slate-800/60 rounded-xl space-y-3">
                <div className="flex items-center justify-between gap-3">
                  <span className="text-xs font-semibold text-slate-700 dark:text-slate-300 font-mono">
                    {c.entity_type}/{c.entity_id} · {c.property_name}
                  </span>
                  <span className={`text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${c.status === 'resolved' ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-400' : 'border-amber-500/30 bg-amber-500/10 text-amber-400'}`}>
                    {c.status}
                  </span>
                </div>

                <div className="grid md:grid-cols-2 gap-3">
                  <div className="p-3 rounded-lg bg-white/90 dark:bg-slate-900/60 border border-slate-200 dark:border-slate-800">
                    <span className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block mb-1">
                      Value A · {c.source_a_type} ({c.source_a_id.slice(0, 12)})
                    </span>
                    <p className="text-xs text-slate-700 dark:text-slate-300">{c.val_a}</p>
                  </div>
                  <div className="p-3 rounded-lg bg-white/90 dark:bg-slate-900/60 border border-slate-200 dark:border-slate-800">
                    <span className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block mb-1">
                      Value B · {c.source_b_type} ({c.source_b_id.slice(0, 12)})
                    </span>
                    <p className="text-xs text-slate-700 dark:text-slate-300">{c.val_b}</p>
                  </div>
                </div>

                {c.status === 'resolved' ? (
                  <p className="text-[11px] text-slate-500">
                    Resolved by <span className="text-slate-500 dark:text-slate-400 font-semibold">{c.resolved_by || 'unknown'}</span>
                    {c.resolution_notes ? <> — {c.resolution_notes}</> : null}
                  </p>
                ) : resolving === c.id ? (
                  <div className="flex items-center gap-2">
                    <input
                      autoFocus
                      value={resolveNotes}
                      onChange={e => setResolveNotes(e.target.value)}
                      placeholder="Resolution notes (which value is correct, and why)"
                      className="flex-1 px-3 py-2 rounded-lg bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-700 dark:text-slate-300 placeholder:text-slate-400 dark:placeholder:text-slate-600 focus:border-indigo-500/50 focus:outline-none"
                    />
                    <button
                      onClick={() => submitResolve(c.id)}
                      disabled={resolveNotes.trim().length === 0}
                      className="px-3 py-2 rounded-lg bg-indigo-600 hover:bg-indigo-500 disabled:opacity-40 text-xs font-bold text-white transition"
                    >
                      Confirm
                    </button>
                    <button
                      onClick={() => { setResolving(null); setResolveNotes(''); }}
                      className="px-3 py-2 rounded-lg border border-slate-300 dark:border-slate-700 text-xs font-semibold text-slate-500 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200 transition"
                    >
                      Cancel
                    </button>
                  </div>
                ) : (
                  <button
                    onClick={() => setResolving(c.id)}
                    className="px-3 py-1.5 rounded-lg border border-indigo-500/40 text-[11px] font-bold text-indigo-400 hover:bg-indigo-500/10 transition"
                  >
                    Resolve conflict
                  </button>
                )}
              </div>
            ))}
          </div>
        </div>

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
