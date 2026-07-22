'use client';

import React from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { GraphProvider, useGraph } from '@/contexts/graph-context';
import dynamic from 'next/dynamic';

const GraphCanvas = dynamic(() => import('@/components/graph/graph-canvas'), {
  ssr: false,
  loading: () => (
    <div className="w-full h-full flex items-center justify-center bg-slate-50 dark:bg-slate-950/20 text-slate-500 dark:text-slate-400" style={{ height: '520px' }}>
      <div className="flex flex-col items-center gap-2">
        <div className="animate-spin rounded-full h-8 w-8 border-t-2 border-indigo-500 border-r-2" />
        <span>Loading knowledge canvas...</span>
      </div>
    </div>
  ),
});
import DetailsPanel from '@/components/graph/details-panel';
import { TimeTravelBar } from '@/components/graph/time-travel-bar';
import { ReviewQueue } from '@/components/graph/review-queue';
import StatsPanel from '@/components/graph/stats-panel';
import { Search, Filter, ShieldAlert } from 'lucide-react';
import { getStoredUser } from '@/lib/auth';

// The full ADR-009 ontology (closed set + CUSTOM).
const ENTITY_TYPES = [
  'PERSON', 'ORGANIZATION', 'PROJECT', 'DEPARTMENT', 'TEAM', 'POLICY',
  'PRODUCT', 'TECHNOLOGY', 'LOCATION', 'DOCUMENT', 'MEETING', 'EVENT',
  'DATE', 'SKILL', 'CUSTOM',
];

function GraphToolbar() {
  const {
    searchQuery,
    setSearchQuery,
    filterType,
    setFilterType,
    minConfidence,
    setMinConfidence,
  } = useGraph();

  return (
    <div className="flex flex-col md:flex-row gap-4 p-4 bg-white/90 dark:bg-slate-900/60 border border-slate-200 dark:border-slate-800 rounded-xl backdrop-blur-sm">
      {/* Search Input */}
      <div className="flex-1 relative">
        <Search className="absolute left-3 top-2.5 h-4 w-4 text-slate-500" />
        <input
          type="text"
          placeholder="Search entities by name or description..."
          value={searchQuery}
          onChange={e => setSearchQuery(e.target.value)}
          className="w-full bg-slate-50 dark:bg-slate-950/60 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-800 dark:text-slate-200 pl-10 pr-4 py-2 rounded-lg text-sm outline-none transition"
        />
      </div>

      {/* Filter Dropdown */}
      <div className="flex items-center gap-2">
        <Filter size={16} className="text-slate-500" />
        <select
          value={filterType}
          onChange={e => setFilterType(e.target.value)}
          className="bg-slate-50 dark:bg-slate-950/60 border border-slate-200 dark:border-slate-800 focus:border-indigo-500 text-slate-500 dark:text-slate-400 focus:text-slate-900 dark:focus:text-slate-200 px-3 py-2 rounded-lg text-sm outline-none transition"
        >
          <option value="">All Entity Types</option>
          {ENTITY_TYPES.map(t => (
            <option key={t} value={t}>{t}</option>
          ))}
        </select>
      </div>

      {/* Minimum Confidence Slider */}
      <div className="flex items-center gap-4 bg-slate-50 dark:bg-slate-950/40 border border-slate-200 dark:border-slate-800/40 px-3 py-2 rounded-lg">
        <span className="text-xs text-slate-500 font-medium whitespace-nowrap">Min Confidence: {Math.round(minConfidence * 100)}%</span>
        <input
          type="range"
          min="0"
          max="1"
          step="0.05"
          value={minConfidence}
          onChange={e => setMinConfidence(parseFloat(e.target.value))}
          className="w-24 accent-indigo-500 cursor-pointer"
        />
      </div>
    </div>
  );
}

function ExplorerContent() {
  // Tri-state, not boolean: while unconfirmed, use the personal copy rather
  // than defaulting to the org-only "your organization's collective
  // intelligence" framing, which reads wrong for a single-user brain (see
  // dashboard-layout.tsx for the same never-default-to-org reasoning).
  const [isPersonal, setIsPersonal] = React.useState<boolean | null>(null);

  React.useEffect(() => {
    React.startTransition(() => {
      setIsPersonal(getStoredUser()?.account_type === 'personal');
    });
  }, []);

  const showOrgCopy = isPersonal === false;

  return (
    <div className="space-y-6">
      {/* Page Title & Summary */}
      <div className="flex flex-col gap-2">
        <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200">
          {showOrgCopy ? 'Intelligence Explorer' : 'Knowledge Map'}
        </h2>
        <p className="text-sm text-slate-500 max-w-3xl leading-relaxed">
          {showOrgCopy
            ? "Navigate your organization's collective intelligence projection. Drill down into entities, trace multi-hop connections, and audit supporting verification links back to original files."
            : "Navigate everything you've saved, connected. Drill down into entities, trace multi-hop connections, and audit supporting verification links back to your library."}
        </p>
      </div>

      {/* Stats Widgets */}
      <StatsPanel />

      {/* Toolbar Filter Controls */}
      <GraphToolbar />

      {/* Temporal knowledge: what did the graph know at T? (ADR-009) */}
      <TimeTravelBar />

      {/* Human-review queues: discovered relationships + entity merges */}
      <ReviewQueue />

      {/* Interactive Visual Canvas Container */}
      <div className="bg-slate-50 dark:bg-slate-950/40 border border-slate-200 dark:border-slate-900 rounded-2xl overflow-hidden relative shadow-inner">
        <GraphCanvas />
      </div>

      {/* Floating sliding drawer panel for node evidence inspection */}
      <DetailsPanel />
    </div>
  );
}

export default function GraphExplorerPage() {
  return (
    <DashboardLayout title="Knowledge Map">
      <GraphProvider>
        <ExplorerContent />
      </GraphProvider>
    </DashboardLayout>
  );
}
