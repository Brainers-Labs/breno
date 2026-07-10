'use client';

import React from 'react';
import { TrendingUp, PieChart as PieIcon } from 'lucide-react';
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from '@/components/ui/card';
import { EmptyState } from '@/components/ui/empty-state';
import { useGraphAnalytics } from '@/hooks/use-graph-analytics';
import { HealthTrendChart } from '@/components/charts/health-trend-chart';
import { DistributionDonut } from '@/components/charts/distribution-donut';

const ChartSkeleton: React.FC = () => (
  <div className="h-[200px] flex items-end gap-2">
    {Array.from({ length: 8 }).map((_, i) => (
      <div key={i} className="flex-1 bg-slate-100 rounded animate-pulse" style={{ height: `${30 + ((i * 37) % 60)}%` }} />
    ))}
  </div>
);

// AnalyticsRow renders the knowledge-health trend and entity-distribution
// charts. Both are backed by real endpoints and degrade to honest empty states.
export const AnalyticsRow: React.FC = () => {
  const { distribution, history, loading } = useGraphAnalytics();

  return (
    <div className="grid grid-cols-1 lg:grid-cols-12 gap-8">
      <div className="lg:col-span-8">
        <Card className="h-full">
          <CardHeader>
            <CardTitle>Knowledge health trend</CardTitle>
            <CardDescription>Overall graph health score over recent calculations.</CardDescription>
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
          <CardHeader>
            <CardTitle>Entity distribution</CardTitle>
            <CardDescription>Knowledge graph nodes by type.</CardDescription>
          </CardHeader>
          <CardContent>
            {loading ? (
              <div className="h-[160px] flex items-center justify-center">
                <div className="h-32 w-32 rounded-full border-8 border-slate-100 animate-pulse" />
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
