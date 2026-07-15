'use client';

import React, { useEffect, useState, useCallback } from 'react';
import ReactFlow, {
  MiniMap,
  Controls,
  Background,
  useNodesState,
  useEdgesState,
  Edge,
  Node,
} from 'reactflow';
import 'reactflow/dist/style.css';
import { useGraph, NodeData, EdgeData } from '@/contexts/graph-context';
import { applyLayout } from '@/services/layout_service';
import { getEntityStyle } from '@/styles/entity_theme';
import { useTheme } from '@/components/providers/theme-provider';

export const GraphCanvas: React.FC = () => {
  const {
    selectedNode,
    setSelectedNode,
    setSelectedEdge,
    activeLayout,
    setActiveLayout,
    searchQuery,
    filterType,
    minConfidence,
  } = useGraph();

  // ReactFlow's MiniMap/Background render to SVG and can't read CSS variables,
  // so resolve concrete colours from the active theme (same approach as the
  // chart wrappers) instead of hardcoding a dark palette that persists in light mode.
  const { theme } = useTheme();
  const dark = theme === 'dark';
  const miniMapStyle = dark
    ? { background: '#090d16', border: '1px solid #1e293b', borderRadius: '12px' }
    : { background: '#f8fafc', border: '1px solid #e2e8f0', borderRadius: '12px' };

  const [rawNodes, setRawNodes] = useState<NodeData[]>([]);
  const [rawEdges, setRawEdges] = useState<EdgeData[]>([]);
  const [nodes, setNodes, onNodesChange] = useNodesState([]);
  const [edges, setEdges, onEdgesChange] = useEdgesState([]);
  const [loading, setLoading] = useState(true);
  const [expanding, setExpanding] = useState(false);

  // Fetch initial graph (capped — large graphs grow via Expand, not one pull)
  useEffect(() => {
    fetch('/api/graph?limit=200')
      .then(res => res.json())
      .then(json => {
        if (json.success) {
          setRawNodes(json.data.nodes || []);
          setRawEdges(json.data.edges || []);
        }
        setLoading(false);
      })
      .catch(() => setLoading(false));
  }, []);

  // Expand the selected node's neighborhood via /graph/subgraph and merge it
  // into the canvas — the pagination path for graphs beyond the initial cap.
  const expandNeighborhood = useCallback(() => {
    if (!selectedNode) return;
    setExpanding(true);
    fetch(`/api/graph/subgraph?id=${encodeURIComponent(selectedNode.id)}&depth=2`)
      .then(res => res.json())
      .then(json => {
        if (!json.success || !json.data) return;
        const newNodes: NodeData[] = json.data.nodes || [];
        const newEdges: EdgeData[] = json.data.edges || [];
        setRawNodes(prev => {
          const seen = new Set(prev.map(n => n.id));
          return [...prev, ...newNodes.filter(n => !seen.has(n.id))];
        });
        setRawEdges(prev => {
          const seen = new Set(prev.map(e => e.id));
          return [...prev, ...newEdges.filter(e => !seen.has(e.id))];
        });
      })
      .catch(() => {})
      .finally(() => setExpanding(false));
  }, [selectedNode]);

  // Map and Apply layout & filtering
  useEffect(() => {
    if (rawNodes.length === 0) return;

    // Filter nodes by type & query search
    const filteredNodes = rawNodes.filter(n => {
      const matchesType = !filterType || n.type.toUpperCase() === filterType.toUpperCase();
      const matchesSearch = !searchQuery ||
        n.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
        n.description.toLowerCase().includes(searchQuery.toLowerCase());
      const matchesConfidence = n.confidence >= minConfidence;
      return matchesType && matchesSearch && matchesConfidence;
    });

    const activeNodeIds = new Set(filteredNodes.map(n => n.id));

    // Filter edges that connect active nodes
    const filteredEdges = rawEdges.filter(e => {
      return activeNodeIds.has(e.source_node_id) && activeNodeIds.has(e.target_node_id) && e.confidence >= minConfidence;
    });

    // Map to React Flow Nodes
    const rfNodes: Node[] = filteredNodes.map(node => {
      const style = getEntityStyle(node.type);
      const isSelected = selectedNode?.id === node.id;
      return {
        id: node.id,
        type: 'default',
        data: { label: node.name, type: node.type },
        style: {
          background: style.bg,
          color: style.color,
          border: `2px solid ${isSelected ? '#e0f2fe' : style.border}`,
          borderRadius: '12px',
          padding: '10px 14px',
          fontWeight: 600,
          fontSize: '13px',
          boxShadow: isSelected ? '0 0 15px rgba(99, 102, 241, 0.4)' : 'none',
          opacity: selectedNode && !isSelected && !rawEdges.some(e =>
            (e.source_node_id === selectedNode.id && e.target_node_id === node.id) ||
            (e.target_node_id === selectedNode.id && e.source_node_id === node.id)
          ) ? 0.3 : 1.0,
        },
        position: { x: 0, y: 0 },
      };
    });

    // Map to React Flow Edges
    const rfEdges: Edge[] = filteredEdges.map(edge => {
      const connectsSelected = selectedNode && (edge.source_node_id === selectedNode.id || edge.target_node_id === selectedNode.id);
      return {
        id: edge.id,
        source: edge.source_node_id,
        target: edge.target_node_id,
        label: edge.type,
        animated: edge.confidence > 0.8 || !!connectsSelected,
        style: {
          stroke: connectsSelected ? '#6366f1' : '#334155',
          strokeWidth: connectsSelected ? 3.0 : 1.5,
          opacity: selectedNode && !connectsSelected ? 0.2 : 1.0,
        },
        labelStyle: { fill: connectsSelected ? '#818cf8' : '#64748b', fontSize: 10, fontWeight: 600 },
      };
    });

    // Apply layout positions
    const positionedNodes = applyLayout(rfNodes, activeLayout);

    setNodes(positionedNodes);
    setEdges(rfEdges);
  }, [rawNodes, rawEdges, activeLayout, searchQuery, filterType, minConfidence, selectedNode, setNodes, setEdges]);

  const onNodeClick = useCallback((_: React.MouseEvent, node: Node) => {
    const original = rawNodes.find(n => n.id === node.id);
    if (original) {
      setSelectedNode(original);
      setSelectedEdge(null);
    }
  }, [rawNodes, setSelectedNode, setSelectedEdge]);

  const onEdgeClick = useCallback((_: React.MouseEvent, edge: Edge) => {
    const original = rawEdges.find(e => e.id === edge.id);
    if (original) {
      setSelectedEdge(original);
      setSelectedNode(null);
    }
  }, [rawEdges, setSelectedEdge, setSelectedNode]);

  if (loading) {
    return (
      <div className="w-full h-full flex items-center justify-center bg-slate-50 dark:bg-slate-950/20 text-slate-500 dark:text-slate-400">
        <div className="flex flex-col items-center gap-2">
          <div className="animate-spin rounded-full h-8 w-8 border-t-2 border-indigo-500 border-r-2" />
          <span>Building knowledge canvas...</span>
        </div>
      </div>
    );
  }

  return (
    <div className="w-full h-full relative" style={{ height: '520px' }}>
      {/* Control overlay */}
      <div className="absolute left-4 top-4 z-10 flex gap-2">
        {(['force', 'circular', 'grid', 'hierarchical'] as const).map(layout => (
          <button
            key={layout}
            onClick={() => setActiveLayout(layout)}
            className={`px-3 py-1.5 rounded-lg text-xs font-semibold uppercase tracking-wider transition ${activeLayout === layout ? 'bg-indigo-600 text-white shadow-md' : 'bg-white/90 dark:bg-slate-900/80 hover:bg-slate-100 dark:hover:bg-slate-800 text-slate-600 dark:text-slate-400 border border-slate-200 dark:border-slate-800'}`}
          >
            {layout}
          </button>
        ))}
        {selectedNode && (
          <button
            onClick={expandNeighborhood}
            disabled={expanding}
            className="px-3 py-1.5 rounded-lg text-xs font-semibold uppercase tracking-wider transition bg-emerald-50 dark:bg-emerald-900/60 hover:bg-emerald-100 dark:hover:bg-emerald-800/60 text-emerald-700 dark:text-emerald-300 border border-emerald-300 dark:border-emerald-700/50 disabled:opacity-50"
          >
            {expanding ? 'Expanding…' : 'Expand ×2'}
          </button>
        )}
      </div>

      <ReactFlow
        nodes={nodes}
        edges={edges}
        onNodesChange={onNodesChange}
        onEdgesChange={onEdgesChange}
        onNodeClick={onNodeClick}
        onEdgeClick={onEdgeClick}
        fitView
      >
        <MiniMap
          style={miniMapStyle}
          maskColor={dark ? 'rgba(0, 0, 0, 0.6)' : 'rgba(148, 163, 184, 0.25)'}
          nodeColor={() => (dark ? '#1e293b' : '#cbd5e1')}
        />
        <Controls showInteractive={false} />
        <Background color={dark ? '#334155' : '#cbd5e1'} gap={16} size={1} />
      </ReactFlow>
    </div>
  );
};
export default GraphCanvas;
