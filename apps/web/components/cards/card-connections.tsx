'use client';

import { useCallback, useEffect, useState } from 'react';
import { Loader2, Network, Sparkles, X } from 'lucide-react';
import { getEntityStyle } from '@/styles/entity_theme';

interface GraphNode {
  id: string;
  type: string;
  name: string;
  doc_count: number;
}

function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean);
  if (parts.length === 0) return '?';
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[1][0]).toUpperCase();
}

function titleCase(s: string): string {
  return s.charAt(0) + s.slice(1).toLowerCase();
}

export function CardConnections({ docId }: { docId: string }) {
  const [nodes, setNodes] = useState<GraphNode[]>([]);
  const [state, setState] = useState<'loading' | 'error' | 'ready'>('loading');
  const [generating, setGenerating] = useState(false);
  const [toast, setToast] = useState<string | null>(null);

  const load = useCallback(() => {
    setState('loading');
    fetch(`/api/graph/document/${docId}/entities`)
      .then(r => r.json())
      .then(d => {
        if (d.success === false) { setState('error'); return; }
        setNodes(Array.isArray(d.data) ? d.data : []);
        setState('ready');
      })
      .catch(() => setState('error'));
  }, [docId]);

  useEffect(() => { load(); }, [load]);

  // "Generate More Connections" expands one hop out from each entity this
  // card already touches, folding in anything new it finds.
  const generateMore = async () => {
    if (nodes.length === 0) return;
    setGenerating(true);
    setToast(null);
    try {
      const results = await Promise.all(
        nodes.map(n =>
          fetch(`/api/graph/subgraph?id=${encodeURIComponent(n.id)}&depth=1`)
            .then(r => r.json())
            .catch(() => null)
        )
      );
      const seen = new Set(nodes.map(n => n.id));
      const fresh: GraphNode[] = [];
      for (const res of results) {
        for (const n of res?.data?.nodes ?? []) {
          if (!seen.has(n.id)) {
            seen.add(n.id);
            fresh.push(n);
          }
        }
      }
      if (fresh.length === 0) {
        setToast('No new connections found for this content.');
      } else {
        setNodes(prev => [...prev, ...fresh]);
      }
    } finally {
      setGenerating(false);
    }
  };

  if (state === 'loading') {
    return (
      <div className="py-16 flex flex-col items-center gap-3 text-ink-500">
        <Loader2 size={24} className="animate-spin" />
        <p className="text-sm">Loading connections…</p>
      </div>
    );
  }

  const groups = nodes.reduce<Record<string, GraphNode[]>>((acc, n) => {
    (acc[n.type] ||= []).push(n);
    return acc;
  }, {});

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 p-4">
        <div className="flex items-center gap-2">
          <Network size={15} className="text-ink-500" />
          <p className="text-sm font-semibold text-ink-1000 dark:text-paper-0">Connect your content</p>
        </div>
        <p className="text-xs text-ink-500 mt-1">
          Entities extracted from this card. Generate more to pull in what they connect to elsewhere.
        </p>
        <button
          onClick={generateMore}
          disabled={generating || nodes.length === 0}
          className="mt-3 flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-ink-150 dark:border-ink-700 text-xs font-semibold text-ink-700 dark:text-ink-150 hover:border-ink-500 disabled:opacity-40 transition"
        >
          {generating ? <Loader2 size={13} className="animate-spin" /> : <Sparkles size={13} />}
          Generate More Connections
        </button>
      </div>

      {nodes.length === 0 ? (
        <div className="py-16 flex flex-col items-center gap-2 text-center text-ink-500">
          <p className="text-sm font-semibold text-ink-1000 dark:text-paper-0">No connections yet</p>
          <p className="text-xs max-w-xs">Once this card finishes processing, entities it mentions will show up here.</p>
        </div>
      ) : (
        <div className="space-y-4">
          <p className="text-xs font-semibold text-ink-500">
            <Network size={12} className="inline mr-1.5 -mt-0.5" />
            {nodes.length} Outbound Connection{nodes.length === 1 ? '' : 's'}
          </p>
          {Object.entries(groups).map(([type, items]) => (
            <div key={type}>
              <p className="text-[10px] font-bold uppercase tracking-wider text-ink-500 mb-2">{titleCase(type)}</p>
              <div className="flex flex-wrap gap-2">
                {items.map(n => {
                  const style = getEntityStyle(n.type);
                  return (
                    <span
                      key={n.id}
                      className="inline-flex items-center gap-1.5 pl-1 pr-2.5 py-1 rounded-full border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 text-xs font-medium text-ink-700 dark:text-ink-150"
                    >
                      <span
                        className="h-5 w-5 rounded-full flex items-center justify-center text-[9px] font-bold"
                        style={{ background: style.bg, color: style.color }}
                      >
                        {initials(n.name)}
                      </span>
                      {n.name}
                      {n.doc_count > 0 && <span className="text-ink-500">{n.doc_count}</span>}
                    </span>
                  );
                })}
              </div>
            </div>
          ))}
        </div>
      )}

      {toast && (
        <div className="fixed bottom-6 left-1/2 -translate-x-1/2 flex items-center gap-3 px-4 py-2.5 rounded-xl bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-xs font-semibold shadow-xl z-modal">
          {toast}
          <button onClick={() => setToast(null)} aria-label="Dismiss"><X size={13} /></button>
        </div>
      )}
    </div>
  );
}
export default CardConnections;
