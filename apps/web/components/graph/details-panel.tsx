'use client';

import React, { useEffect, useState } from 'react';
import { useGraph } from '@/contexts/graph-context';
import { X, FileText, ChevronRight } from 'lucide-react';

interface Evidence {
  id: string;
  source_type: string;
  document_id: string;
  chunk_id: string;
  source_text: string;
  confidence: number;
  extraction_run: string;
  prompt_version: string;
  model_version: string;
  created_at: string;
}

interface BlastRadius {
  node_id: string;
  direct_impact_count: number;
  indirect_impact: number;
  affected_employees: string[];
  affected_processes: string[];
  affected_policies: string[];
  affected_decisions: string[];
  affected_customers: string[];
}

export function DetailsPanel() {
  const { selectedNode, setSelectedNode, selectedEdge, setSelectedEdge } = useGraph();
  const [evidence, setEvidence] = useState<Evidence[]>([]);
  const [activeTab, setActiveTab] = useState<'info' | 'evidence'>('info');
  const [loading, setLoading] = useState(false);
  const [blast, setBlast] = useState<BlastRadius | null>(null);
  const [blastLoading, setBlastLoading] = useState(false);

  const loadBlastRadius = () => {
    if (!selectedNode) return;
    setBlastLoading(true);
    fetch(`/api/graph/blast-radius/${selectedNode.id}`)
      .then(res => res.json())
      .then(json => setBlast(json.data ?? null))
      .catch(() => setBlast(null))
      .finally(() => setBlastLoading(false));
  };

  useEffect(() => {
    setBlast(null); // impact is per-node; recompute on demand
    if (!selectedNode) {
      setEvidence([]);
      return;
    }
    setLoading(true);
    fetch(`/api/graph/node/${selectedNode.id}/evidence`)
      .then(res => res.json())
      .then(json => {
        if (json.success) {
          setEvidence(json.data || []);
        }
        setLoading(false);
      })
      .catch(() => setLoading(false));
  }, [selectedNode]);

  const handleClose = () => {
    setSelectedNode(null);
    setSelectedEdge(null);
    setActiveTab('info');
  };

  if (!selectedNode && !selectedEdge) return null;

  return (
    <div className="fixed right-4 top-24 bottom-4 w-96 bg-white/95 dark:bg-slate-900/90 border border-slate-200 dark:border-slate-800 rounded-2xl backdrop-blur-md shadow-2xl flex flex-col z-50 overflow-hidden">
      {/* Header */}
      <div className="flex items-center justify-between p-4 border-b border-slate-200 dark:border-slate-800">
        <h3 className="font-bold text-slate-800 dark:text-slate-200">
          {selectedNode ? 'Entity Inspector' : 'Relationship Inspector'}
        </h3>
        <button onClick={handleClose} className="p-1 rounded-lg hover:bg-slate-100 dark:hover:bg-slate-800 text-slate-500 dark:text-slate-400 hover:text-slate-700 dark:hover:text-slate-200 transition">
          <X size={18} />
        </button>
      </div>

      {/* Node Content */}
      {selectedNode && (
        <div className="flex-1 flex flex-col overflow-hidden">
          {/* Tabs */}
          <div className="flex border-b border-slate-200 dark:border-slate-800">
            <button
              onClick={() => setActiveTab('info')}
              className={`flex-1 py-3 text-sm font-medium border-b-2 transition ${activeTab === 'info' ? 'border-indigo-500 text-indigo-600 dark:text-indigo-400' : 'border-transparent text-slate-500 dark:text-slate-400 hover:text-slate-700 dark:hover:text-slate-300'}`}
            >
              Details
            </button>
            <button
              onClick={() => setActiveTab('evidence')}
              className={`flex-1 py-3 text-sm font-medium border-b-2 transition ${activeTab === 'evidence' ? 'border-indigo-500 text-indigo-600 dark:text-indigo-400' : 'border-transparent text-slate-500 dark:text-slate-400 hover:text-slate-700 dark:hover:text-slate-300'}`}
            >
              Evidence ({selectedNode.evidence_count})
            </button>
          </div>

          {/* Tab Panes */}
          <div className="flex-1 overflow-y-auto p-4 space-y-4">
            {activeTab === 'info' ? (
              <>
                <div>
                  <span className="text-xs font-semibold text-indigo-600 dark:text-indigo-400 uppercase tracking-wider bg-indigo-500/10 px-2 py-1 rounded">
                    {selectedNode.type}
                  </span>
                  <h2 className="text-xl font-bold text-slate-800 dark:text-slate-200 mt-2">{selectedNode.name}</h2>
                </div>

                {selectedNode.description && (
                  <div>
                    <span className="text-xs text-slate-500 font-medium block">Description</span>
                    <p className="text-sm text-slate-600 dark:text-slate-300 mt-1 leading-relaxed">{selectedNode.description}</p>
                  </div>
                )}

                <div className="grid grid-cols-2 gap-4">
                  <div className="bg-slate-50 dark:bg-slate-950/40 p-3 rounded-lg border border-slate-200 dark:border-slate-800/40">
                    <span className="text-xs text-slate-500 font-medium block">Confidence</span>
                    <span className="text-lg font-bold text-slate-800 dark:text-slate-200">{(selectedNode.confidence * 100).toFixed(0)}%</span>
                  </div>
                  <div className="bg-slate-50 dark:bg-slate-950/40 p-3 rounded-lg border border-slate-200 dark:border-slate-800/40">
                    <span className="text-xs text-slate-500 font-medium block">Documents</span>
                    <span className="text-lg font-bold text-slate-800 dark:text-slate-200">{selectedNode.doc_count}</span>
                  </div>
                </div>

                {/* Blast radius: what breaks if this entity changes (G7 twin) */}
                <div className="border-t border-slate-200 dark:border-slate-800 pt-4 space-y-3">
                  <div className="flex items-center justify-between">
                    <span className="text-xs text-slate-500 font-medium">Change impact</span>
                    <button
                      onClick={loadBlastRadius}
                      disabled={blastLoading}
                      className="px-2.5 py-1 rounded-lg border border-amber-500/40 text-[10px] font-bold text-amber-600 dark:text-amber-400 hover:bg-amber-500/10 disabled:opacity-40 transition"
                    >
                      {blastLoading ? 'Computing…' : 'Compute blast radius'}
                    </button>
                  </div>
                  {blast && (
                    <div className="space-y-2">
                      <div className="grid grid-cols-2 gap-3">
                        <div className="bg-slate-50 dark:bg-slate-950/40 p-3 rounded-lg border border-slate-200 dark:border-slate-800/40">
                          <span className="text-xs text-slate-500 font-medium block">Direct impact</span>
                          <span className="text-lg font-bold text-amber-600 dark:text-amber-400">{blast.direct_impact_count}</span>
                        </div>
                        <div className="bg-slate-50 dark:bg-slate-950/40 p-3 rounded-lg border border-slate-200 dark:border-slate-800/40">
                          <span className="text-xs text-slate-500 font-medium block">Indirect</span>
                          <span className="text-lg font-bold text-amber-600 dark:text-amber-400">{blast.indirect_impact}</span>
                        </div>
                      </div>
                      {([
                        ['Processes', blast.affected_processes],
                        ['Policies', blast.affected_policies],
                        ['People', blast.affected_employees],
                        ['Decisions', blast.affected_decisions],
                        ['Customers', blast.affected_customers],
                      ] as [string, string[]][]).filter(([, v]) => v && v.length > 0).map(([label, values]) => (
                        <div key={label} className="text-[11px] text-slate-500">
                          <span className="font-semibold text-slate-600 dark:text-slate-400">{label}:</span> {values.slice(0, 5).join(', ')}{values.length > 5 ? ` +${values.length - 5} more` : ''}
                        </div>
                      ))}
                    </div>
                  )}
                </div>

                <div className="border-t border-slate-200 dark:border-slate-800 pt-4 text-xs text-slate-500 space-y-2">
                  <div>Model Version: <span className="text-slate-600 dark:text-slate-400 font-mono">glm-4-flash</span></div>
                  <div>Prompt Version: <span className="text-slate-600 dark:text-slate-400 font-mono">{selectedNode.processing_version || 'v1.0'}</span></div>
                  <div>Projection: <span className="text-slate-600 dark:text-slate-400">{selectedNode.status}</span></div>
                </div>
              </>
            ) : (
              <div className="space-y-4">
                {loading && <p className="text-xs text-slate-500 dark:text-slate-400">Loading evidence files...</p>}
                {!loading && evidence.length === 0 && <p className="text-xs text-slate-500">No supporting evidence linked.</p>}
                {evidence.map(ev => (
                  <div key={ev.id} className="bg-slate-50 dark:bg-slate-950/30 p-3 border border-slate-200 dark:border-slate-800/60 rounded-xl space-y-2">
                    <div className="flex items-center justify-between text-xs">
                      <span className="flex items-center gap-1 text-slate-600 dark:text-slate-400 font-medium">
                        <FileText size={12} />
                        Doc: {ev.document_id.slice(0, 8)}…
                      </span>
                      <span className="text-emerald-600 dark:text-emerald-400 font-semibold">{(ev.confidence * 100).toFixed(0)}%</span>
                    </div>

                    <blockquote className="text-xs italic text-slate-500 dark:text-slate-400 border-l-2 border-slate-300 dark:border-slate-700 pl-2 py-1 leading-relaxed">
                      "{ev.source_text}"
                    </blockquote>

                    <div className="text-[10px] text-slate-500 dark:text-slate-600 space-y-1 pt-1 border-t border-slate-200 dark:border-slate-800/60">
                      <div>Run ID: {ev.extraction_run.slice(0, 8)}…</div>
                      <div>Prompt: {ev.prompt_version} · Model: {ev.model_version}</div>
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </div>
      )}

      {/* Edge Content */}
      {selectedEdge && (
        <div className="flex-1 p-4 space-y-4 overflow-y-auto">
          <div>
            <span className="text-xs font-semibold text-purple-600 dark:text-purple-400 uppercase tracking-wider bg-purple-500/10 px-2 py-1 rounded">
              Relationship
            </span>
            <h2 className="text-xl font-bold text-slate-800 dark:text-slate-200 mt-2">{selectedEdge.type}</h2>
          </div>

          <div className="grid grid-cols-2 gap-4">
            <div className="bg-slate-50 dark:bg-slate-950/40 p-3 rounded-lg border border-slate-200 dark:border-slate-800/40">
              <span className="text-xs text-slate-500 font-medium block">Avg Confidence</span>
              <span className="text-lg font-bold text-slate-800 dark:text-slate-200">{(selectedEdge.confidence * 100).toFixed(0)}%</span>
            </div>
            <div className="bg-slate-50 dark:bg-slate-950/40 p-3 rounded-lg border border-slate-200 dark:border-slate-800/40">
              <span className="text-xs text-slate-500 font-medium block">Docs Supporting</span>
              <span className="text-lg font-bold text-slate-800 dark:text-slate-200">{selectedEdge.doc_count}</span>
            </div>
          </div>

          <div>
            <span className="text-xs text-slate-500 font-medium block">Evidence Links</span>
            <div className="mt-2 space-y-1">
              {selectedEdge.supporting_evidence.map((evId, idx) => (
                <div key={evId} className="flex items-center gap-2 text-xs text-slate-500 dark:text-slate-400">
                  <ChevronRight size={12} className="text-slate-400 dark:text-slate-600" />
                  <span>Evidence #{idx + 1}: {evId.slice(0, 8)}…</span>
                </div>
              ))}
            </div>
          </div>

          <div className="border-t border-slate-200 dark:border-slate-800 pt-4 text-xs text-slate-500 space-y-2">
            <div>Status: <span className="text-slate-600 dark:text-slate-400">{selectedEdge.status}</span></div>
          </div>
        </div>
      )}
    </div>
  );
}
export default DetailsPanel;
