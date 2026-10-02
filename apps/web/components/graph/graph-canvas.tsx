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
  // Concrete hex/rgba values below are the on-palette DESIGN.md tokens
  // (brand-deep/brand-forest/brand-mist/hairline) resolved by hand, since
  // this SVG layer can't consume the CSS custom properties directly.
  const { theme } = useTheme();
  const dark = theme === 'dark';
  const miniMapStyle = dark
    ? { background: '#09090B', border: '1px solid rgba(255,255,255,0.18)', borderRadius: '12px' }
    : { background: '#F4F4F5', border: '1px solid #D4D4D8', borderRadius: '12px' };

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
          border: `2px solid ${isSelected ? (dark ? '#F97316' : '#EA580C') : style.border}`,
          borderRadius: '12px',
          padding: '10px 14px',
          fontWeight: 600,
          fontSize: '13px',
          boxShadow: isSelected ? (dark ? '0 0 15px rgba(249, 115, 22, 0.4)' : '0 0 15px rgba(234, 88, 12, 0.4)') : 'none',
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
          stroke: connectsSelected ? (dark ? '#F97316' : '#EA580C') : '#71717A',
          strokeWidth: connectsSelected ? 3.0 : 1.5,
          opacity: selectedNode && !connectsSelected ? 0.2 : 1.0,
        },
        labelStyle: { fill: connectsSelected ? (dark ? '#F97316' : '#EA580C') : '#71717A', fontSize: 10, fontWeight: 600 },
      };
    });

    // Apply layout positions
    const positionedNodes = applyLayout(rfNodes, activeLayout);

    setNodes(positionedNodes);
    setEdges(rfEdges);
  }, [rawNodes, rawEdges, activeLayout, searchQuery, filterType, minConfidence, selectedNode, setNodes, setEdges, dark]);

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
      <div className="w-full h-full flex items-center justify-center bg-surface-subtle text-secondary">
        <div className="flex flex-col items-center gap-2">
          <div className="animate-spin rounded-full h-8 w-8 border-t-2 border-action-primary border-r-2" />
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
            className={`px-3 py-1.5 rounded-lg text-xs font-semibold uppercase tracking-wider transition ${activeLayout === layout ? 'bg-action-primary text-action-primary-text shadow-md' : 'bg-surface/90 hover:bg-surface-subtle text-secondary border border-hairline'}`}
          >
            {layout}
          </button>
        ))}
        {selectedNode && (
          <button
            onClick={expandNeighborhood}
            disabled={expanding}
            className="px-3 py-1.5 rounded-lg text-xs font-semibold uppercase tracking-wider transition bg-action-primary/10 hover:bg-action-primary/20 text-action-primary border border-action-primary/40 disabled:opacity-50"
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
          maskColor={dark ? 'rgba(9, 9, 11, 0.6)' : 'rgba(113, 113, 122, 0.25)'}
          nodeColor={() => (dark ? '#18181B' : '#E4E4E7')}
        />
        <Controls showInteractive={false} />
        <Background color={dark ? 'rgba(255,255,255,0.18)' : '#D4D4D8'} gap={16} size={1} />
      </ReactFlow>
    </div>
  );
};
export default GraphCanvas;
