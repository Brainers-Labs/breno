'use client';

import React from 'react';
import { Activity, Network, FileText, ShieldAlert } from 'lucide-react';
import { KpiTile, KpiBadge } from './kpi-tile';
import { DashboardData } from '@/hooks/use-dashboard-data';

function scoreBadge(score: number | null): KpiBadge | undefined {
  if (score == null) return { label: 'No data', tone: 'neutral' };
  if (score >= 75) return { label: 'Healthy', tone: 'success' };
  if (score >= 50) return { label: 'Fair', tone: 'warning' };
  return { label: 'At risk', tone: 'danger' };
}

function riskBadge(risks: number | null): KpiBadge | undefined {
  if (risks == null) return { label: 'No data', tone: 'neutral' };
  if (risks === 0) return { label: 'Clear', tone: 'success' };
  return { label: `${risks} open`, tone: 'warning' };
}

interface Props {
  data: DashboardData | null;
  loading: boolean;
}

// KpiRow is the dashboard's four-metric overview strip. Every value comes from
// real org-scoped data; tiles show "—" rather than a fabricated number when a
// source is unavailable.
export const KpiRow: React.FC<Props> = ({ data, loading }) => {
  const nf = new Intl.NumberFormat();

  return (
    <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-6">
      <KpiTile
        loading={loading}
        label="Knowledge score"
        value={data?.knowledgeScore != null ? String(Math.round(data.knowledgeScore)) : '—'}
        detail="Graph health, overall"
        icon={Activity}
        tone="primary"
        badge={scoreBadge(data?.knowledgeScore ?? null)}
        trend={data?.scoreTrend}
      />
      <KpiTile
        loading={loading}
        label="Entities"
        value={data ? nf.format(data.entities) : '—'}
        detail="Entity nodes in graph"
        icon={Network}
        tone="accent"
      />
      <KpiTile
        loading={loading}
        label="Documents"
        value={data ? nf.format(data.documents) : '—'}
        detail="In the document registry"
        icon={FileText}
        tone="info"
      />
      <KpiTile
        loading={loading}
        label="Open risks"
        value={data?.openRisks != null ? nf.format(data.openRisks) : '—'}
        detail="Conflicts and alerts"
        icon={ShieldAlert}
        tone="danger"
        badge={riskBadge(data?.openRisks ?? null)}
      />
    </div>
  );
};
