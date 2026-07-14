'use client';

import React, { useEffect, useState } from 'react';

interface StatsData {
  total_entities: number;
  total_relationships: number;
  average_node_degree: number;
  graph_density: number;
  largest_entity_type: string;
  largest_relationship_type: string;
  average_evidence_per_node: number;
  documents_processed: number;
}

export function StatsPanel() {
  const [stats, setStats] = useState<StatsData | null>(null);

  useEffect(() => {
    fetch('/api/graph/statistics')
      .then(res => res.json())
      .then(json => {
        if (json.success) setStats(json.data);
      })
      .catch(() => {});
  }, []);

  if (!stats) return null;

  return (
    <div className="grid grid-cols-2 md:grid-cols-4 gap-4 p-4 bg-white/90 dark:bg-slate-900/80 border border-slate-200 dark:border-slate-800 rounded-xl backdrop-blur-md">
      <div className="flex flex-col">
        <span className="text-xs text-slate-500 font-medium uppercase tracking-wider">Total Nodes</span>
        <span className="text-2xl font-bold text-slate-800 dark:text-slate-200">{stats.total_entities}</span>
      </div>
      <div className="flex flex-col">
        <span className="text-xs text-slate-500 font-medium uppercase tracking-wider">Total Edges</span>
        <span className="text-2xl font-bold text-slate-800 dark:text-slate-200">{stats.total_relationships}</span>
      </div>
      <div className="flex flex-col">
        <span className="text-xs text-slate-500 font-medium uppercase tracking-wider">Graph Density</span>
        <span className="text-2xl font-bold text-slate-800 dark:text-slate-200">{(stats.graph_density * 100).toFixed(2)}%</span>
      </div>
      <div className="flex flex-col">
        <span className="text-xs text-slate-500 font-medium uppercase tracking-wider">Processed Docs</span>
        <span className="text-2xl font-bold text-slate-800 dark:text-slate-200">{stats.documents_processed}</span>
      </div>
    </div>
  );
}
export default StatsPanel;
