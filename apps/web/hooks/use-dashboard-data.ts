'use client';

import { useEffect, useState } from 'react';

// Graph health sub-metrics (0..1 each) plus the 0..100 overall, computed
// org-scoped from real sources on the backend.
export interface GraphHealth {
  knowledgeDensity: number;
  docCoverage: number;
  freshness: number;
  decisionConfidence: number;
  complianceRate: number;
  overallScore: number;
}

export interface DashboardData {
  knowledgeScore: number | null; // health.overall_score (0..100)
  health: GraphHealth | null;
  entities: number;
  relationships: number;
  documents: number;
  openRisks: number | null; // trust conflicts + unresolved alerts
  scoreTrend: number[]; // real overall-score history (oldest-first) for a sparkline
}

interface DashboardState {
  data: DashboardData | null;
  loading: boolean;
  error: string | null;
}

// Unwrap the standard { success, data } envelope, tolerating failures so one
// dead endpoint never blanks the whole dashboard.
async function fetchData<T>(url: string): Promise<T | null> {
  try {
    const res = await fetch(url);
    const body = await res.json();
    if (res.ok && body?.success) return body.data as T;
    return null;
  } catch {
    return null;
  }
}

// useDashboardData aggregates the overview metrics from the graph, documents,
// and trust endpoints into one typed, loading-aware object.
export function useDashboardData(): DashboardState {
  const [state, setState] = useState<DashboardState>({ data: null, loading: true, error: null });

  useEffect(() => {
    let active = true;

    Promise.all([
      fetchData<Record<string, number>>('/api/graph/statistics'),
      fetchData<Record<string, number>>('/api/graph/health'),
      fetchData<unknown[]>('/api/documents'),
      fetchData<Record<string, number>>('/api/trust/metrics'),
      fetchData<Array<{ overall_score: number }>>('/api/graph/health/history?limit=20'),
    ])
      .then(([stats, health, docs, trust, historyRows]) => {
        if (!active) return;

        const scoreTrend = (historyRows ?? [])
          .map((h) => h.overall_score ?? 0)
          .filter((n) => typeof n === 'number');

        const graphHealth: GraphHealth | null = health
          ? {
              knowledgeDensity: health.knowledge_density ?? 0,
              docCoverage: health.doc_coverage ?? 0,
              freshness: health.freshness ?? 0,
              decisionConfidence: health.decision_confidence ?? 0,
              complianceRate: health.compliance_rate ?? 0,
              overallScore: health.overall_score ?? 0,
            }
          : null;

        const openRisks =
          trust != null
            ? (trust.conflict_count ?? 0) + (trust.alert_count ?? 0)
            : null;

        setState({
          data: {
            knowledgeScore: graphHealth ? graphHealth.overallScore : null,
            health: graphHealth,
            entities: stats?.total_entities ?? 0,
            relationships: stats?.total_relationships ?? 0,
            documents: Array.isArray(docs) ? docs.length : stats?.documents_processed ?? 0,
            openRisks,
            scoreTrend,
          },
          loading: false,
          error: null,
        });
      })
      .catch(() => {
        if (active) setState({ data: null, loading: false, error: 'Could not load dashboard data.' });
      });

    return () => {
      active = false;
    };
  }, []);

  return state;
}
