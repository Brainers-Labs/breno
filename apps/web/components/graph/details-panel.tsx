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
    <div className="fixed right-4 top-24 bottom-4 w-96 bg-surface/95 border border-hairline rounded-2xl backdrop-blur-md shadow-2xl flex flex-col z-50 overflow-hidden">
      {/* Header */}
      <div className="flex items-center justify-between p-4 border-b border-hairline">
        <h3 className="font-bold text-primary">
          {selectedNode ? 'Entity Inspector' : 'Relationship Inspector'}
        </h3>
        <button onClick={handleClose} className="p-1 rounded-lg hover:bg-surface-subtle text-secondary hover:text-primary transition">
          <X size={18} />
        </button>
      </div>

      {/* Node Content */}
      {selectedNode && (
        <div className="flex-1 flex flex-col overflow-hidden">
          {/* Tabs */}
          <div className="flex border-b border-hairline">
            <button
              onClick={() => setActiveTab('info')}
              className={`flex-1 py-3 text-sm font-medium border-b-2 transition ${activeTab === 'info' ? 'border-action-primary text-action-primary' : 'border-transparent text-secondary hover:text-primary'}`}
            >
              Details
            </button>
            <button
              onClick={() => setActiveTab('evidence')}
              className={`flex-1 py-3 text-sm font-medium border-b-2 transition ${activeTab === 'evidence' ? 'border-action-primary text-action-primary' : 'border-transparent text-secondary hover:text-primary'}`}
            >
              Evidence ({selectedNode.evidence_count})
            </button>
          </div>

          {/* Tab Panes */}
          <div className="flex-1 overflow-y-auto p-4 space-y-4">
            {activeTab === 'info' ? (
              <>
                <div>
                  <span className="text-xs font-semibold text-action-primary uppercase tracking-wider bg-action-primary/10 px-2 py-1 rounded">
                    {selectedNode.type}
                  </span>
                  <h2 className="text-xl font-bold text-primary mt-2">{selectedNode.name}</h2>
                </div>

                {selectedNode.description && (
                  <div>
                    <span className="text-xs text-secondary font-medium block">Description</span>
                    <p className="text-sm text-secondary mt-1 leading-relaxed">{selectedNode.description}</p>
                  </div>
                )}

                <div className="grid grid-cols-2 gap-4">
                  <div className="bg-surface-subtle p-3 rounded-lg border border-hairline">
                    <span className="text-xs text-secondary font-medium block">Confidence</span>
                    <span className="text-lg font-bold text-primary">{(selectedNode.confidence * 100).toFixed(0)}%</span>
                  </div>
                  <div className="bg-surface-subtle p-3 rounded-lg border border-hairline">
                    <span className="text-xs text-secondary font-medium block">Documents</span>
                    <span className="text-lg font-bold text-primary">{selectedNode.doc_count}</span>
                  </div>
                </div>

                {/* Blast radius: what breaks if this entity changes (G7 twin) */}
                <div className="border-t border-hairline pt-4 space-y-3">
                  <div className="flex items-center justify-between">
                    <span className="text-xs text-secondary font-medium">Change impact</span>
                    <button
                      onClick={loadBlastRadius}
                      disabled={blastLoading}
                      className="px-2.5 py-1 rounded-lg border border-intelligence-accent/40 text-[10px] font-bold text-intelligence-accent hover:bg-intelligence-accent/10 disabled:opacity-40 transition"
                    >
                      {blastLoading ? 'Computing…' : 'Compute blast radius'}
                    </button>
                  </div>
                  {blast && (
                    <div className="space-y-2">
                      <div className="grid grid-cols-2 gap-3">
                        <div className="bg-surface-subtle p-3 rounded-lg border border-hairline">
                          <span className="text-xs text-secondary font-medium block">Direct impact</span>
                          <span className="text-lg font-bold text-intelligence-accent">{blast.direct_impact_count}</span>
                        </div>
                        <div className="bg-surface-subtle p-3 rounded-lg border border-hairline">
                          <span className="text-xs text-secondary font-medium block">Indirect</span>
                          <span className="text-lg font-bold text-intelligence-accent">{blast.indirect_impact}</span>
                        </div>
                      </div>
                      {([
                        ['Processes', blast.affected_processes],
                        ['Policies', blast.affected_policies],
                        ['People', blast.affected_employees],
                        ['Decisions', blast.affected_decisions],
                        ['Customers', blast.affected_customers],
                      ] as [string, string[]][]).filter(([, v]) => v && v.length > 0).map(([label, values]) => (
                        <div key={label} className="text-[11px] text-secondary">
                          <span className="font-semibold text-secondary">{label}:</span> {values.slice(0, 5).join(', ')}{values.length > 5 ? ` +${values.length - 5} more` : ''}
                        </div>
                      ))}
                    </div>
                  )}
                </div>

                <div className="border-t border-hairline pt-4 text-xs text-secondary space-y-2">
                  <div>Model Version: <span className="text-secondary font-mono">glm-4-flash</span></div>
                  <div>Prompt Version: <span className="text-secondary font-mono">{selectedNode.processing_version || 'v1.0'}</span></div>
                  <div>Projection: <span className="text-secondary">{selectedNode.status}</span></div>
                </div>
              </>
            ) : (
              <div className="space-y-4">
                {loading && <p className="text-xs text-secondary">Loading evidence files...</p>}
                {!loading && evidence.length === 0 && <p className="text-xs text-secondary">No supporting evidence linked.</p>}
                {evidence.map(ev => (
                  <div key={ev.id} className="bg-surface-subtle p-3 border border-hairline rounded-xl space-y-2">
                    <div className="flex items-center justify-between text-xs">
                      <span className="flex items-center gap-1 text-secondary font-medium">
                        <FileText size={12} />
                        Doc: {ev.document_id.slice(0, 8)}…
                      </span>
                      <span className="text-primary font-semibold">{(ev.confidence * 100).toFixed(0)}%</span>
                    </div>

                    <blockquote className="text-xs italic text-secondary border-l-2 border-hairline-strong pl-2 py-1 leading-relaxed">
                      "{ev.source_text}"
                    </blockquote>

                    <div className="text-[10px] text-secondary space-y-1 pt-1 border-t border-hairline">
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
            <span className="text-xs font-semibold text-brand-lavender uppercase tracking-wider bg-brand-lavender/10 px-2 py-1 rounded">
              Relationship
            </span>
            <h2 className="text-xl font-bold text-primary mt-2">{selectedEdge.type}</h2>
          </div>

          <div className="grid grid-cols-2 gap-4">
            <div className="bg-surface-subtle p-3 rounded-lg border border-hairline">
              <span className="text-xs text-secondary font-medium block">Avg Confidence</span>
              <span className="text-lg font-bold text-primary">{(selectedEdge.confidence * 100).toFixed(0)}%</span>
            </div>
            <div className="bg-surface-subtle p-3 rounded-lg border border-hairline">
              <span className="text-xs text-secondary font-medium block">Docs Supporting</span>
              <span className="text-lg font-bold text-primary">{selectedEdge.doc_count}</span>
            </div>
          </div>

          <div>
            <span className="text-xs text-secondary font-medium block">Evidence Links</span>
            <div className="mt-2 space-y-1">
              {selectedEdge.supporting_evidence.map((evId, idx) => (
                <div key={evId} className="flex items-center gap-2 text-xs text-secondary">
                  <ChevronRight size={12} className="text-secondary" />
                  <span>Evidence #{idx + 1}: {evId.slice(0, 8)}…</span>
                </div>
              ))}
            </div>
          </div>

          <div className="border-t border-hairline pt-4 text-xs text-secondary space-y-2">
            <div>Status: <span className="text-secondary">{selectedEdge.status}</span></div>
          </div>
        </div>
      )}
    </div>
  );
}
export default DetailsPanel;
