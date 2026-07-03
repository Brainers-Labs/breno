'use client';

import React, { createContext, useContext, useState, ReactNode } from 'react';
import { LayoutType } from '@/services/layout_service';

export interface NodeData {
  id: string;
  name: string;
  type: string;
  description: string;
  confidence: number;
  doc_count: number;
  evidence_count: number;
  status: string;
  processing_version: string;
  created_at: string;
  updated_at: string;
}

export interface EdgeData {
  id: string;
  type: string;
  confidence: number;
  source_node_id: string;
  target_node_id: string;
  supporting_evidence: string[];
  doc_ids: string[];
  doc_count: number;
  status: string;
  created_at: string;
  updated_at: string;
}

interface GraphContextType {
  selectedNode: NodeData | null;
  setSelectedNode: (node: NodeData | null) => void;
  selectedEdge: EdgeData | null;
  setSelectedEdge: (edge: EdgeData | null) => void;
  activeLayout: LayoutType;
  setActiveLayout: (layout: LayoutType) => void;
  highlightedNodes: Set<string>;
  setHighlightedNodes: (nodes: Set<string>) => void;
  searchQuery: string;
  setSearchQuery: (q: string) => void;
  filterType: string;
  setFilterType: (t: string) => void;
  minConfidence: number;
  setMinConfidence: (c: number) => void;
  isDetailOpen: boolean;
  setIsDetailOpen: (open: boolean) => void;
  isStatsOpen: boolean;
  setIsStatsOpen: (open: boolean) => void;
}

const GraphContext = createContext<GraphContextType | undefined>(undefined);

export function GraphProvider({ children }: { children: ReactNode }) {
  const [selectedNode, setSelectedNode] = useState<NodeData | null>(null);
  const [selectedEdge, setSelectedEdge] = useState<EdgeData | null>(null);
  const [activeLayout, setActiveLayout] = useState<LayoutType>('force');
  const [highlightedNodes, setHighlightedNodes] = useState<Set<string>>(new Set());
  const [searchQuery, setSearchQuery] = useState('');
  const [filterType, setFilterType] = useState('');
  const [minConfidence, setMinConfidence] = useState(0.0);
  const [isDetailOpen, setIsDetailOpen] = useState(false);
  const [isStatsOpen, setIsStatsOpen] = useState(false);

  return (
    <GraphContext.Provider
      value={{
        selectedNode,
        setSelectedNode,
        selectedEdge,
        setSelectedEdge,
        activeLayout,
        setActiveLayout,
        highlightedNodes,
        setHighlightedNodes,
        searchQuery,
        setSearchQuery,
        filterType,
        setFilterType,
        minConfidence,
        setMinConfidence,
        isDetailOpen,
        setIsDetailOpen,
        isStatsOpen,
        setIsStatsOpen,
      }}
    >
      {children}
    </GraphContext.Provider>
  );
}

export function useGraph() {
  const context = useContext(GraphContext);
  if (!context) {
    throw new Error('useGraph must be used within a GraphProvider');
  }
  return context;
}
