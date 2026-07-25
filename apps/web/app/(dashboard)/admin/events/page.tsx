'use client';

import React, { useCallback, useEffect, useRef, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Radio, RouteOff, Search, Zap } from 'lucide-react';

interface LiveEvent {
  type: string;
  at: string;
  raw: string;
}

interface DLQRow {
  id: string;
  event_id: string;
  event_type: string;
  error_message: string;
  failed_at: string;
}

interface Trigger {
  id: string;
  name: string;
  event_type_pattern: string;
  is_active: boolean;
  created_at: string;
}

interface TraceRow {
  id: string;
  event_type: string;
  aggregate_id: string;
  created_at: string;
}

export default function AdminEventsPage() {
  const [live, setLive] = useState<LiveEvent[]>([]);
  const [connected, setConnected] = useState(false);
  const [dlq, setDlq] = useState<DLQRow[]>([]);
  const [triggers, setTriggers] = useState<Trigger[]>([]);
  const [error, setError] = useState<string | null>(null);

  const [trigName, setTrigName] = useState('');
  const [trigPattern, setTrigPattern] = useState('');

  const [traceId, setTraceId] = useState('');
  const [trace, setTrace] = useState<TraceRow[] | null>(null);

  const esRef = useRef<EventSource | null>(null);

  // Live feed: the first real-time consumer in the product — EventSource
  // against the streaming BFF proxy. The backend emits named SSE events and
  // EventSource has no wildcard listener, so we subscribe to the event types
  // the ENS publishes (plus unnamed messages as a catch-all).
  useEffect(() => {
    const es = new EventSource('/api/events/stream');
    esRef.current = es;
    const push = (type: string, data: string) =>
      setLive(prev => [{ type, at: new Date().toLocaleTimeString(), raw: data }, ...prev].slice(0, 50));

    es.addEventListener('connected', () => setConnected(true));
    es.onerror = () => setConnected(false);
    es.onmessage = (e: MessageEvent) => push('message', e.data);
    [
      'System.Booted', 'System.Error',
      'Document.Uploaded', 'Document.Ingested', 'Document.Deleted',
      'Graph.NodeCreated', 'Graph.NodeUpdated', 'Graph.RelationshipCreated', 'Graph.RelationshipUpdated',
      'Workflow.Created', 'Workflow.Started', 'Workflow.Completed', 'Workflow.Failed',
      'Memory.RecordCreated', 'Memory.Decayed', 'Memory.Reinforced', 'Memory.Forgotten',
      'Connector.Added', 'Connector.SyncStarted', 'Connector.SyncCompleted',
      'Policy.Created', 'Policy.Updated', 'Decision.Logged', 'Decision.Approved',
      'Reasoning.Started', 'Reasoning.Finished', 'Learning.Applied', 'User.Active',
    ].forEach(t => es.addEventListener(t, (e: MessageEvent) => push(t, e.data)));

    return () => { es.close(); esRef.current = null; };
  }, []);

  const loadTables = useCallback(() => {
    fetch('/api/events/dlq')
      .then(r => r.json())
      .then(d => setDlq(Array.isArray(d.data) ? d.data : []))
      .catch(() => {});
    fetch('/api/events/triggers')
      .then(r => r.json())
      .then(d => setTriggers(Array.isArray(d.data) ? d.data : []))
      .catch(() => {});
  }, []);

  useEffect(() => { loadTables(); }, [loadTables]);

  const createTrigger = () => {
    if (!trigName.trim() || !trigPattern.trim()) return;
    fetch('/api/events/triggers', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: trigName, pattern: trigPattern }),
    })
      .then(r => r.json())
      .then(d => {
        if (d.success === false) { setError(d.error?.message || 'Trigger creation failed.'); return; }
        setTrigName('');
        setTrigPattern('');
        loadTables();
      })
      .catch(() => setError('Failed to create the trigger.'));
  };

  const lookupTrace = () => {
    if (!traceId.trim()) return;
    setTrace(null);
    fetch(`/api/events/trace/${encodeURIComponent(traceId.trim())}`)
      .then(r => r.json())
      .then(d => setTrace(Array.isArray(d.data) ? d.data : []))
      .catch(() => setError('Trace lookup failed.'));
  };

  return (
    <DashboardLayout title="Event Nervous System">
      <div className="space-y-8 max-w-6xl mx-auto font-sans text-slate-700 dark:text-av-mist">

        <div className="flex flex-col gap-2">
          <h2 className="text-2xl font-bold text-slate-800 dark:text-white tracking-tight">Events & Triggers</h2>
          <p className="text-sm text-slate-500 max-w-xl">
            Live event stream, dead-letter queue, and routing rules for this organization.
          </p>
        </div>

        {error && (
          <div className="p-4 border border-rose-500/30 bg-rose-500/10 rounded-xl text-sm text-rose-300">{error}</div>
        )}

        {/* Live stream */}
        <div className="p-6 bg-white/90 dark:bg-av-surface/90 border border-slate-200 dark:border-white/[0.08] rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-white text-sm flex items-center gap-2">
            <Radio size={16} className={connected ? 'text-emerald-400' : 'text-slate-500'} />
            Live stream
            <span className={`text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${connected ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-400' : 'border-slate-300 dark:border-white/[0.08] bg-slate-100 dark:bg-white/[0.04] text-slate-500 dark:text-av-faint'}`}>
              {connected ? 'connected' : 'connecting…'}
            </span>
          </h3>
          {live.length === 0 ? (
            <p className="py-4 text-center text-sm text-slate-600 dark:text-av-faint">Waiting for events…</p>
          ) : (
            <div className="space-y-1.5 max-h-64 overflow-y-auto pr-1">
              {live.map((e, i) => (
                <div key={i} className="flex items-start gap-3 p-2 bg-slate-50 dark:bg-av-canvas/40 border border-slate-200 dark:border-white/[0.06] rounded-lg text-[11px]">
                  <span className="font-mono text-slate-600 dark:text-av-faint whitespace-nowrap">{e.at}</span>
                  <span className="px-1.5 py-0.5 rounded bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/[0.08] font-mono text-indigo-400 whitespace-nowrap">{e.type}</span>
                  <span className="font-mono text-slate-500 truncate">{e.raw}</span>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* Trace lookup */}
        <div className="p-6 bg-white/90 dark:bg-av-surface/90 border border-slate-200 dark:border-white/[0.08] rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-white text-sm flex items-center gap-2">
            <Search size={16} className="text-indigo-400" /> Causal trace
          </h3>
          <div className="flex items-center gap-2">
            <input
              value={traceId}
              onChange={e => setTraceId(e.target.value)}
              placeholder="Correlation id (UUID)"
              className="flex-1 px-3 py-2.5 rounded-lg bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/[0.08] text-xs text-slate-700 dark:text-av-mist placeholder:text-slate-400 dark:placeholder:text-slate-600 focus:border-indigo-500/50 focus:outline-none font-mono"
            />
            <button
              onClick={lookupTrace}
              disabled={!traceId.trim()}
              className="px-4 py-2.5 rounded-lg bg-indigo-600 hover:bg-indigo-500 disabled:opacity-40 text-xs font-bold text-white transition"
            >
              Trace
            </button>
          </div>
          {trace !== null && (
            trace.length === 0 ? (
              <p className="text-xs text-slate-600 dark:text-av-faint">No events found for that correlation id in this organization.</p>
            ) : (
              <ol className="space-y-1.5">
                {trace.map(t => (
                  <li key={t.id} className="flex items-center gap-3 p-2 bg-slate-50 dark:bg-av-canvas/40 border border-slate-200 dark:border-white/[0.06] rounded-lg text-[11px]">
                    <span className="font-mono text-slate-600 dark:text-av-faint">{new Date(t.created_at).toLocaleTimeString()}</span>
                    <span className="px-1.5 py-0.5 rounded bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/[0.08] font-mono text-indigo-400">{t.event_type}</span>
                    <span className="font-mono text-slate-500 truncate">{t.aggregate_id}</span>
                  </li>
                ))}
              </ol>
            )
          )}
        </div>

        {/* DLQ */}
        <div className="p-6 bg-white/90 dark:bg-av-surface/90 border border-slate-200 dark:border-white/[0.08] rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-white text-sm flex items-center gap-2">
            <RouteOff size={16} className="text-rose-400" /> Dead-letter queue ({dlq.length})
          </h3>
          {dlq.length === 0 ? (
            <p className="py-4 text-center text-sm text-slate-600 dark:text-av-faint">No failed deliveries. The nervous system is healthy.</p>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-slate-200 dark:border-white/[0.08] text-[10px] uppercase font-bold tracking-wider text-slate-500">
                    <th className="pb-3">Failed at</th>
                    <th className="pb-3">Event type</th>
                    <th className="pb-3">Error</th>
                  </tr>
                </thead>
                <tbody>
                  {dlq.map(row => (
                    <tr key={row.id} className="border-b border-slate-200 dark:border-white/[0.06]">
                      <td className="py-3 pr-4 font-mono text-[10px] text-slate-500">{new Date(row.failed_at).toLocaleString()}</td>
                      <td className="py-3">
                        <span className="px-2 py-0.5 rounded bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/[0.08] text-[10px] font-mono text-indigo-400">{row.event_type}</span>
                      </td>
                      <td className="py-3 text-rose-400 text-[11px]">{row.error_message}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

        {/* Triggers */}
        <div className="p-6 bg-white/90 dark:bg-av-surface/90 border border-slate-200 dark:border-white/[0.08] rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-white text-sm flex items-center gap-2">
            <Zap size={16} className="text-amber-400" /> Routing triggers
          </h3>
          <div className="flex items-center gap-2">
            <input
              value={trigName}
              onChange={e => setTrigName(e.target.value)}
              placeholder="Trigger name"
              className="flex-1 px-3 py-2.5 rounded-lg bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/[0.08] text-xs text-slate-700 dark:text-av-mist placeholder:text-slate-400 dark:placeholder:text-slate-600 focus:border-indigo-500/50 focus:outline-none"
            />
            <input
              value={trigPattern}
              onChange={e => setTrigPattern(e.target.value)}
              placeholder="Event pattern, e.g. document.*"
              className="flex-1 px-3 py-2.5 rounded-lg bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/[0.08] text-xs text-slate-700 dark:text-av-mist placeholder:text-slate-400 dark:placeholder:text-slate-600 focus:border-indigo-500/50 focus:outline-none font-mono"
            />
            <button
              onClick={createTrigger}
              disabled={!trigName.trim() || !trigPattern.trim()}
              className="px-4 py-2.5 rounded-lg bg-indigo-600 hover:bg-indigo-500 disabled:opacity-40 text-xs font-bold text-white transition"
            >
              Add trigger
            </button>
          </div>
          {triggers.length === 0 ? (
            <p className="py-2 text-center text-sm text-slate-600 dark:text-av-faint">No routing rules configured.</p>
          ) : (
            <div className="space-y-1.5">
              {triggers.map(t => (
                <div key={t.id} className="flex items-center justify-between gap-3 p-2.5 bg-slate-50 dark:bg-av-canvas/40 border border-slate-200 dark:border-white/[0.06] rounded-lg text-[11px]">
                  <span className="font-semibold text-slate-700 dark:text-av-mist">{t.name}</span>
                  <span className="font-mono text-indigo-400">{t.event_type_pattern}</span>
                  <span className={`text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${t.is_active ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-400' : 'border-slate-300 dark:border-white/[0.08] bg-slate-100 dark:bg-white/[0.04] text-slate-500 dark:text-av-faint'}`}>
                    {t.is_active ? 'active' : 'off'}
                  </span>
                </div>
              ))}
            </div>
          )}
        </div>

      </div>
    </DashboardLayout>
  );
}
