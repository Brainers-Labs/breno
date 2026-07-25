'use client';

import React from 'react';
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from '@/components/ui/card';
import { EmptyState } from '@/components/ui/empty-state';
import { HeartPulse } from 'lucide-react';
import { MetricBarChart, MetricDatum } from '@/components/charts/metric-bar-chart';
import { GraphHealth } from '@/hooks/use-dashboard-data';

function ringColor(score: number): string {
  if (score >= 75) return '#10B981';
  if (score >= 50) return '#F59E0B';
  return '#EF4444';
}

// ScoreRing draws the overall 0..100 health score as an SVG gauge.
const ScoreRing: React.FC<{ score: number }> = ({ score }) => {
  const radius = 34;
  const circumference = 2 * Math.PI * radius;
  const pct = Math.max(0, Math.min(100, score));
  const dash = (pct / 100) * circumference;

  return (
    <svg width="92" height="92" viewBox="0 0 92 92" role="img" aria-label={`Overall graph health ${Math.round(score)} out of 100`}>
      <circle
        cx="46"
        cy="46"
        r={radius}
        fill="none"
        strokeWidth="8"
        className="stroke-slate-200 dark:stroke-slate-800"
      />
      <circle
        cx="46"
        cy="46"
        r={radius}
        fill="none"
        stroke={ringColor(pct)}
        strokeWidth="8"
        strokeLinecap="round"
        strokeDasharray={`${dash} ${circumference - dash}`}
        transform="rotate(-90 46 46)"
      />
      <text
        x="46"
        y="44"
        textAnchor="middle"
        className="fill-slate-900 dark:fill-slate-100"
        fontSize="22"
        fontWeight="800"
      >
        {Math.round(score)}
      </text>
      <text
        x="46"
        y="60"
        textAnchor="middle"
        className="fill-slate-400 dark:fill-slate-500"
        fontSize="10"
        fontWeight="600"
      >
        / 100
      </text>
    </svg>
  );
};

interface Props {
  health: GraphHealth | null;
  loading?: boolean;
}

// GraphHealthPanel surfaces the org's graph health: an overall score gauge plus
// a per-metric bar chart. All values are real and org-scoped; an org with no
// ingested knowledge honestly shows an empty state rather than fake bars.
export const GraphHealthPanel: React.FC<Props> = ({ health, loading }) => {
  const metrics: MetricDatum[] = health
    ? [
        { name: 'Knowledge density', value: health.knowledgeDensity * 100 },
        { name: 'Doc coverage', value: health.docCoverage * 100 },
        { name: 'Freshness', value: health.freshness * 100 },
        { name: 'Decision confidence', value: health.decisionConfidence * 100 },
        { name: 'Compliance', value: health.complianceRate * 100 },
      ]
    : [];

  const hasData = !!health && health.overallScore > 0;

  return (
    <Card className="h-full">
      <CardHeader>
        <CardTitle>Graph health</CardTitle>
        <CardDescription>Knowledge quality across five org-scoped signals.</CardDescription>
      </CardHeader>
      <CardContent>
        {loading ? (
          <div className="space-y-3">
            {Array.from({ length: 5 }).map((_, i) => (
              <div key={i} className="h-6 bg-slate-100 dark:bg-white/[0.06] rounded animate-pulse" />
            ))}
          </div>
        ) : hasData ? (
          <div className="flex flex-col sm:flex-row sm:items-center gap-6">
            <div className="flex flex-col items-center gap-1 flex-shrink-0 self-center">
              <ScoreRing score={health!.overallScore} />
              <span className="text-[11px] text-slate-400 dark:text-av-faint font-medium">Overall</span>
            </div>
            {/* w-full keeps the chart's width when the row stacks; min-w-0 stops
                the flex child from overflowing and starving ResponsiveContainer. */}
            <div className="w-full sm:flex-1 min-w-0">
              <MetricBarChart data={metrics} ariaLabel="Graph health sub-metrics" />
            </div>
          </div>
        ) : (
          <EmptyState
            title="Not enough data yet"
            description="Ingest documents to populate knowledge density, coverage, freshness, and compliance signals."
            icon={<HeartPulse size={32} className="text-slate-300" />}
          />
        )}
      </CardContent>
    </Card>
  );
};
