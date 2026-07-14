'use client';

import { useEffect, useState } from 'react';

export interface DistributionSlice {
  type: string;
  count: number;
}

export interface HealthPoint {
  overallScore: number;
  knowledgeDensity: number;
  docCoverage: number;
  freshness: number;
  decisionConfidence: number;
  complianceRate: number;
  at: string;
}

interface AnalyticsState {
  distribution: DistributionSlice[];
  history: HealthPoint[];
  loading: boolean;
}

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

interface HealthRow {
  overall_score: number;
  knowledge_density: number;
  doc_coverage: number;
  freshness: number;
  decision_confidence: number;
  compliance_rate: number;
  calculated_at: string;
}

// useGraphAnalytics loads the entity-type distribution and the health-score
// history that back the dashboard's distribution and trend charts.
export function useGraphAnalytics(): AnalyticsState {
  const [state, setState] = useState<AnalyticsState>({ distribution: [], history: [], loading: true });

  useEffect(() => {
    let active = true;

    Promise.all([
      fetchData<DistributionSlice[]>('/api/graph/distribution'),
      fetchData<HealthRow[]>('/api/graph/health/history?limit=30'),
    ])
      .then(([dist, hist]) => {
        if (!active) return;
        setState({
          distribution: (dist ?? []).filter((d) => d.count > 0),
          history: (hist ?? []).map((h) => ({
            overallScore: h.overall_score ?? 0,
            knowledgeDensity: h.knowledge_density ?? 0,
            docCoverage: h.doc_coverage ?? 0,
            freshness: h.freshness ?? 0,
            decisionConfidence: h.decision_confidence ?? 0,
            complianceRate: h.compliance_rate ?? 0,
            at: h.calculated_at,
          })),
          loading: false,
        });
      })
      .catch(() => {
        if (active) setState({ distribution: [], history: [], loading: false });
      });

    return () => {
      active = false;
    };
  }, []);

  return state;
}
