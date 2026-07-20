'use client';

import { useCallback, useEffect, useState } from 'react';
import ReactFlow, { Controls, Background, useNodesState, useEdgesState, Node, Edge } from 'reactflow';
import 'reactflow/dist/style.css';
import { Loader2, Maximize2, Minimize2, Settings } from 'lucide-react';
import { getEntityStyle } from '@/styles/entity_theme';
import { useTheme } from '@/components/providers/theme-provider';

interface GraphEntity {
  id: string;
  type: string;
  name: string;
}
interface GraphRel {
  id: string;
  source_node_id: string;
  target_node_id: string;
  type: string;
}

const CARD_NODE_ID = '__card__';

// A root fixed at the center with its neighbors on a ring around it — the
// reference's radial "card + satellites" look, not a generic force layout.
function radialPositions(count: number, radius: number, startAngle = 0): { x: number; y: number }[] {
  return Array.from({ length: count }, (_, i) => {
    const angle = startAngle + (i / Math.max(count, 1)) * 2 * Math.PI;
    return { x: radius * Math.cos(angle), y: radius * Math.sin(angle) };
  });
}

export function CardGraph({ docId, docTitle }: { docId: string; docTitle: string }) {
  const { theme } = useTheme();
  const dark = theme === 'dark';
  const [depth, setDepth] = useState(1);
  const [loading, setLoading] = useState(true);
  const [fullscreen, setFullscreen] = useState(false);
  const [nodes, setNodes, onNodesChange] = useNodesState([]);
  const [edges, setEdges, onEdgesChange] = useEdgesState([]);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const directRes = await fetch(`/api/graph/document/${docId}/entities`).then(r => r.json());
      const direct: GraphEntity[] = directRes.success === false ? [] : directRes.data ?? [];

      let extended: GraphEntity[] = [];
      let rels: GraphRel[] = [];
      if (depth > 1 && direct.length > 0) {
        const results = await Promise.all(
          direct.map(n =>
            fetch(`/api/graph/subgraph?id=${encodeURIComponent(n.id)}&depth=${depth - 1}`)
              .then(r => r.json())
              .catch(() => null)
          )
        );
        const seen = new Set(direct.map(n => n.id));
        for (const res of results) {
          for (const n of res?.data?.nodes ?? []) {
            if (!seen.has(n.id)) { seen.add(n.id); extended.push(n); }
          }
          for (const e of res?.data?.edges ?? []) rels.push(e);
        }
      }

      const rfNodes: Node[] = [
        {
          id: CARD_NODE_ID,
          data: { label: docTitle },
          position: { x: 0, y: 0 },
          style: {
            background: dark ? '#f2f1f5' : '#0a0a0c',
            color: dark ? '#0a0a0c' : '#f2f1f5',
            border: 'none',
            borderRadius: '12px',
            padding: '10px 14px',
            fontWeight: 700,
            fontSize: '12px',
            maxWidth: 160,
          },
        },
      ];
      const rfEdges: Edge[] = [];

      const directPositions = radialPositions(direct.length, 190);
      direct.forEach((n, i) => {
        const style = getEntityStyle(n.type);
        rfNodes.push({
          id: n.id,
          data: { label: n.name },
          position: directPositions[i],
          style: {
            background: style.bg, color: style.color, border: `1.5px solid ${style.border}`,
            borderRadius: '10px', padding: '6px 10px', fontSize: '11px', fontWeight: 600,
          },
        });
        rfEdges.push({ id: `${CARD_NODE_ID}-${n.id}`, source: CARD_NODE_ID, target: n.id, style: { stroke: dark ? '#3d3d3d' : '#dedee3' } });
      });

      const extendedPositions = radialPositions(extended.length, 340, Math.PI / 6);
      extended.forEach((n, i) => {
        const style = getEntityStyle(n.type);
        rfNodes.push({
          id: n.id,
          data: { label: n.name },
          position: extendedPositions[i],
          style: {
            background: style.bg, color: style.color, border: `1.5px solid ${style.border}`,
            borderRadius: '10px', padding: '5px 9px', fontSize: '10px', fontWeight: 500, opacity: 0.85,
          },
        });
      });
      const nodeIds = new Set(rfNodes.map(n => n.id));
      for (const rel of rels) {
        if (nodeIds.has(rel.source_node_id) && nodeIds.has(rel.target_node_id)) {
          rfEdges.push({
            id: rel.id,
            source: rel.source_node_id,
            target: rel.target_node_id,
            style: { stroke: dark ? '#2a2a30' : '#efeff3' },
          });
        }
      }

      setNodes(rfNodes);
      setEdges(rfEdges);
    } finally {
      setLoading(false);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [docId, docTitle, depth, dark]);

  useEffect(() => { load(); }, [load]);

  return (
    <div className={`rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 relative ${fullscreen ? 'fixed inset-4 z-modal' : ''}`}>
      <div className="absolute right-3 top-3 z-10 flex items-center gap-1.5">
        <button aria-label="Settings" className="h-7 w-7 flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition">
          <Settings size={13} />
        </button>
        <button
          onClick={() => setFullscreen(v => !v)}
          aria-label={fullscreen ? 'Exit fullscreen' : 'Fullscreen'}
          className="h-7 w-7 flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
        >
          {fullscreen ? <Minimize2 size={13} /> : <Maximize2 size={13} />}
        </button>
      </div>

      {loading ? (
        <div className="h-[420px] flex items-center justify-center text-ink-500">
          <Loader2 size={22} className="animate-spin" />
        </div>
      ) : (
        <div style={{ height: fullscreen ? 'calc(100vh - 120px)' : 420 }}>
          <ReactFlow
            nodes={nodes}
            edges={edges}
            onNodesChange={onNodesChange}
            onEdgesChange={onEdgesChange}
            fitView
            nodesDraggable={false}
          >
            <Controls showInteractive={false} />
            <Background color={dark ? '#2a2a30' : '#dedee3'} gap={20} size={1} />
          </ReactFlow>
        </div>
      )}

      <div className="flex items-center gap-3 px-4 py-3 border-t border-ink-075 dark:border-ink-700">
        <span className="text-xs font-semibold text-ink-500">Connection Depth</span>
        <input
          type="range"
          min={1}
          max={3}
          step={1}
          value={depth}
          onChange={(e) => setDepth(Number(e.target.value))}
          className="w-32 accent-ink-1000 dark:accent-paper-0"
        />
        <span className="text-xs font-bold text-ink-1000 dark:text-paper-0">{depth}</span>
      </div>
    </div>
  );
}
export default CardGraph;
