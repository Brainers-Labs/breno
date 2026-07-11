'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Brain, Loader2, RefreshCw, Search } from 'lucide-react';

interface MemoryRecord {
  id: string;
  layer: string;
  key: string;
  value: unknown;
  status: string;
  confidence: number;
  usage_count: number;
  created_at?: string;
}

interface LearningPattern {
  id: string;
  pattern_name: string;
  description: string;
  pattern_type: string;
  created_at: string;
}

interface MemoryMetrics {
  total_records: number;
  active_records: number;
  avg_confidence: number;
  avg_decay: number;
  by_layer: Record<string, number>;
}

const LAYERS = ['semantic', 'episodic', 'procedural', 'working'];

export default function MemoryPage() {
  const [metrics, setMetrics] = useState<MemoryMetrics | null>(null);
  const [patterns, setPatterns] = useState<LearningPattern[]>([]);
  const [error, setError] = useState<string | null>(null);

  const [layer, setLayer] = useState('semantic');
  const [query, setQuery] = useState('');
  const [recalling, setRecalling] = useState(false);
  const [results, setResults] = useState<MemoryRecord[] | null>(null);

  const [consolidating, setConsolidating] = useState(false);
  const [consolidateNote, setConsolidateNote] = useState<string | null>(null);

  const load = useCallback(() => {
    fetch('/api/memory/metrics')
      .then(r => r.json())
      .then(d => setMetrics(d.data ?? null))
      .catch(() => {});
    fetch('/api/memory/patterns')
      .then(r => r.json())
      .then(d => setPatterns(Array.isArray(d.data) ? d.data : []))
      .catch(() => {});
  }, []);

  useEffect(() => { load(); }, [load]);

  const recall = () => {
    if (!query.trim()) return;
    setRecalling(true);
    setResults(null);
    fetch('/api/memory/recall', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ layer, query }),
    })
      .then(r => r.json())
      .then(d => {
        if (d.success === false) { setError(d.error?.message || 'Recall failed.'); return; }
        setResults(Array.isArray(d.data) ? d.data : []);
      })
      .catch(() => setError('Failed to reach the memory engine.'))
      .finally(() => setRecalling(false));
  };

  const consolidate = () => {
    setConsolidating(true);
    setConsolidateNote(null);
    fetch('/api/memory/consolidate', { method: 'POST' })
      .then(r => r.json())
      .then(d => {
        if (d.success === false) { setError(d.error?.message || 'Consolidation failed.'); return; }
        setConsolidateNote('Consolidation completed.');
        load();
      })
      .catch(() => setError('Consolidation failed.'))
      .finally(() => setConsolidating(false));
  };

  return (
    <DashboardLayout title="Memory Engine">
      <div className="space-y-8 max-w-5xl mx-auto font-sans text-slate-700 dark:text-slate-300">

        <div className="flex items-end justify-between gap-4 flex-wrap">
          <div className="flex flex-col gap-2">
            <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight">Organizational Memory</h2>
            <p className="text-sm text-slate-500 max-w-xl">
              What the platform has learned for this organization: recallable records, discovered patterns, and memory health.
            </p>
          </div>
          <button
            onClick={consolidate}
            disabled={consolidating}
            className="px-4 py-2.5 rounded-lg border border-indigo-500/40 text-xs font-bold text-indigo-400 hover:bg-indigo-500/10 disabled:opacity-40 transition flex items-center gap-2"
          >
            {consolidating ? <Loader2 size={12} className="animate-spin" /> : <RefreshCw size={12} />}
            Consolidate
          </button>
        </div>

        {error && (
          <div className="p-4 border border-rose-500/30 bg-rose-500/10 rounded-xl text-sm text-rose-300">{error}</div>
        )}
        {consolidateNote && (
          <div className="p-4 border border-emerald-500/30 bg-emerald-500/10 rounded-xl text-sm text-emerald-300">{consolidateNote}</div>
        )}

        {/* Health tiles */}
        <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
          {[
            { label: 'Total records', value: metrics ? String(metrics.total_records) : '—' },
            { label: 'Active', value: metrics ? String(metrics.active_records) : '—' },
            { label: 'Avg confidence', value: metrics ? `${(metrics.avg_confidence * 100).toFixed(0)}%` : '—' },
            { label: 'Avg decay', value: metrics ? metrics.avg_decay.toFixed(2) : '—' },
          ].map(tile => (
            <div key={tile.label} className="p-5 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl backdrop-blur-sm">
              <span className="text-[10px] uppercase font-bold tracking-wider text-slate-500 block">{tile.label}</span>
              <div className="text-3xl font-extrabold text-slate-800 dark:text-slate-200 mt-2">{tile.value}</div>
            </div>
          ))}
        </div>

        {/* Recall */}
        <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
            <Search size={16} className="text-indigo-400" /> Recall
          </h3>
          <div className="flex items-center gap-2">
            <select
              value={layer}
              onChange={e => setLayer(e.target.value)}
              className="px-3 py-2.5 rounded-lg bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-700 dark:text-slate-300 focus:border-indigo-500/50 focus:outline-none"
            >
              {LAYERS.map(l => <option key={l} value={l}>{l}</option>)}
            </select>
            <input
              value={query}
              onChange={e => setQuery(e.target.value)}
              onKeyDown={e => e.key === 'Enter' && recall()}
              placeholder="What does the organization remember about…"
              className="flex-1 px-3 py-2.5 rounded-lg bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-700 dark:text-slate-300 placeholder:text-slate-400 dark:placeholder:text-slate-600 focus:border-indigo-500/50 focus:outline-none"
            />
            <button
              onClick={recall}
              disabled={!query.trim() || recalling}
              className="px-4 py-2.5 rounded-lg bg-indigo-600 hover:bg-indigo-500 disabled:opacity-40 text-xs font-bold text-white transition"
            >
              Recall
            </button>
          </div>

          {results !== null && (
            results.length === 0 ? (
              <p className="text-xs text-slate-600 dark:text-slate-400">No memories matched in the {layer} layer.</p>
            ) : (
              <div className="space-y-2">
                {results.map(m => (
                  <div key={m.id} className="p-3 bg-slate-50 dark:bg-slate-950/40 border border-slate-200 dark:border-slate-800/60 rounded-xl space-y-1.5">
                    <div className="flex items-center justify-between gap-3">
                      <span className="text-xs font-bold text-slate-800 dark:text-slate-200 font-mono">{m.key}</span>
                      <div className="flex items-center gap-2 text-[10px]">
                        <span className="px-1.5 py-0.5 rounded bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 font-mono text-indigo-400">{m.layer}</span>
                        <span className="text-slate-500 font-mono">conf {(m.confidence * 100).toFixed(0)}%</span>
                        <span className="text-slate-600 dark:text-slate-400 font-mono">used {m.usage_count}×</span>
                      </div>
                    </div>
                    <pre className="text-[11px] text-slate-500 dark:text-slate-400 whitespace-pre-wrap font-mono max-h-24 overflow-y-auto">
                      {typeof m.value === 'string' ? m.value : JSON.stringify(m.value, null, 2)}
                    </pre>
                  </div>
                ))}
              </div>
            )
          )}
        </div>

        {/* Patterns */}
        <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
            <Brain size={16} className="text-indigo-400" /> Discovered patterns
          </h3>
          {patterns.length === 0 ? (
            <p className="py-6 text-center text-sm text-slate-600 dark:text-slate-400">No behavioral patterns discovered yet.</p>
          ) : (
            <div className="space-y-2">
              {patterns.map(p => (
                <div key={p.id} className="p-3 bg-slate-50 dark:bg-slate-950/40 border border-slate-200 dark:border-slate-800/60 rounded-xl">
                  <div className="flex items-center justify-between gap-3">
                    <span className="text-xs font-bold text-slate-800 dark:text-slate-200">{p.pattern_name}</span>
                    <span className="px-1.5 py-0.5 rounded bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-[10px] font-mono text-amber-400">{p.pattern_type}</span>
                  </div>
                  <p className="text-[11px] text-slate-500 mt-1">{p.description}</p>
                </div>
              ))}
            </div>
          )}
        </div>

      </div>
    </DashboardLayout>
  );
}
