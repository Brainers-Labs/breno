'use client';

import React from 'react';
import { TrendingUp, PieChart as PieIcon, Download } from 'lucide-react';
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from '@/components/ui/card';
import { EmptyState } from '@/components/ui/empty-state';
import { useGraphAnalytics } from '@/hooks/use-graph-analytics';
import { HealthTrendChart } from '@/components/charts/health-trend-chart';
import { DistributionDonut } from '@/components/charts/distribution-donut';
import { toCsv, downloadCsv } from '@/lib/csv';

const ChartSkeleton: React.FC = () => (
  <div className="h-[200px] flex items-end gap-2">
    {Array.from({ length: 8 }).map((_, i) => (
      <div
        key={i}
        className="flex-1 bg-slate-100 dark:bg-white/[0.06] rounded animate-pulse"
        style={{ height: `${30 + ((i * 37) % 60)}%` }}
      />
    ))}
  </div>
);

const ExportButton: React.FC<{ onClick: () => void; label: string }> = ({ onClick, label }) => (
  <button
    onClick={onClick}
    aria-label={label}
    title={label}
    className="flex-shrink-0 inline-flex items-center gap-1.5 text-[11px] font-semibold px-2.5 py-1.5 rounded-md text-slate-500 dark:text-av-faint border border-slate-200 dark:border-white/[0.08] hover:bg-slate-50 dark:hover:bg-white/[0.05] hover:text-slate-700 dark:hover:text-white transition-colors duration-150"
  >
    <Download size={13} />
    CSV
  </button>
);

// AnalyticsRow renders the knowledge-health trend and entity-distribution
// charts. Both are backed by real endpoints, degrade to honest empty states,
// and can export exactly the data they display.
export const AnalyticsRow: React.FC = () => {
  const { distribution, history, loading } = useGraphAnalytics();

  const exportHistory = () => {
    const csv = toCsv(
      ['calculated_at', 'overall_score', 'knowledge_density', 'doc_coverage', 'freshness', 'decision_confidence', 'compliance_rate'],
      history.map((h) => [
        h.at,
        h.overallScore,
        h.knowledgeDensity,
        h.docCoverage,
        h.freshness,
        h.decisionConfidence,
        h.complianceRate,
      ])
    );
    downloadCsv('knowledge-health-trend.csv', csv);
  };

  const exportDistribution = () => {
    const csv = toCsv(['type', 'count'], distribution.map((d) => [d.type, d.count]));
    downloadCsv('entity-distribution.csv', csv);
  };

  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-8">
      <div className="lg:col-span-8">
        <Card className="h-full">
          <CardHeader className="flex-row items-start justify-between gap-3">
            <div className="min-w-0">
              <CardTitle>Knowledge health trend</CardTitle>
              <CardDescription>Overall graph health score over recent calculations.</CardDescription>
            </div>
            {history.length >= 2 && <ExportButton onClick={exportHistory} label="Export health trend as CSV" />}
          </CardHeader>
          <CardContent>
            {loading ? (
              <ChartSkeleton />
            ) : history.length >= 2 ? (
              <HealthTrendChart data={history} ariaLabel="Knowledge health score over time" />
            ) : (
              <EmptyState
                title="Not enough history yet"
                description="Health scores accumulate over time. Check back after the graph has been active for a while."
                icon={<TrendingUp size={30} className="text-slate-300" />}
              />
            )}
          </CardContent>
        </Card>
      </div>

      <div className="lg:col-span-4">
        <Card className="h-full">
          <CardHeader className="flex-row items-start justify-between gap-3">
            <div className="min-w-0">
              <CardTitle>Entity distribution</CardTitle>
              <CardDescription>Knowledge graph nodes by type.</CardDescription>
            </div>
            {distribution.length > 0 && (
              <ExportButton onClick={exportDistribution} label="Export entity distribution as CSV" />
            )}
          </CardHeader>
          <CardContent>
            {loading ? (
              <div className="h-[160px] flex items-center justify-center">
                <div className="h-32 w-32 rounded-full border-8 border-slate-100 dark:border-white/[0.06] animate-pulse" />
              </div>
            ) : distribution.length > 0 ? (
              <DistributionDonut data={distribution} ariaLabel="Entity counts by type" />
            ) : (
              <EmptyState
                title="No entities yet"
                description="Ingest documents to extract entities into the knowledge graph."
                icon={<PieIcon size={30} className="text-slate-300" />}
              />
            )}
          </CardContent>
        </Card>
      </div>
    </div>
  );
};
