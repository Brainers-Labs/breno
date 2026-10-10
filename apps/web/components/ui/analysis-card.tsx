'use client';

import { useEffect, useState, useCallback } from 'react';
import { AlertCircle } from 'lucide-react';
import ConfidenceGauge from '@/components/ui/confidence-gauge';

interface Entity {
  id: string;
  entity_type: string;
  name: string;
  description: string;
  confidence_score: number;
  source_text: string;
  chunk_id: string;
}

interface Relationship {
  id: string;
  relation_type: string;
  from_entity_id: string;
  to_entity_id: string;
  confidence_score: number;
  source_text: string;
}

interface AnalysisData {
  document_id: string;
  job_id: string;
  status: string;
  summary: string;
  entities: Entity[];
  relationships: Relationship[];
  entity_count: number;
  relationship_count: number;
  evidence_count: number;
  confidence_score: number;
  model_provider: string;
  prompt_version: string;
  tokens_used: number;
  processing_ms: number;
}

const ENTITY_TYPE_COLORS: Record<string, string> = {
  PERSON: '#6366f1', ORGANIZATION: '#8b5cf6', PROJECT: '#06b6d4',
  TECHNOLOGY: '#22c55e', POLICY: '#f59e0b', TEAM: '#ec4899',
  MEETING: '#f97316', DATE: '#64748b', SKILL: '#14b8a6',
  LOCATION: '#3b82f6', DEPARTMENT: '#a855f7', PRODUCT: '#ef4444',
  DOCUMENT: '#84cc16', EVENT: '#fb923c', CUSTOM: '#94a3b8',
};

function EntityBadge({ type }: { type: string }) {
  const color = ENTITY_TYPE_COLORS[type] || '#94a3b8';
  return (
    <span style={{
      background: `${color}20`, color, border: `1px solid ${color}40`,
      borderRadius: '6px', padding: '2px 8px',
      fontSize: '0.7rem', fontWeight: 600, letterSpacing: '0.06em',
    }}>
      {type}
    </span>
  );
}

interface AnalysisCardProps {
  docId: string;
}

export default function AnalysisCard({ docId }: AnalysisCardProps) {
  const [data, setData] = useState<AnalysisData | null>(null);
  const [loading, setLoading] = useState(true);
  const [polling, setPolling] = useState(false);
  const [activeTab, setActiveTab] = useState<'entities' | 'relationships'>('entities');

  const fetchAnalysis = useCallback(async () => {
    try {
      const res = await fetch(`/api/documents/${docId}/analysis`);
      const json = await res.json();
      if (json.success) {
        const d: AnalysisData = json.data;
        setData(d);
        setLoading(false);
        if (d.status === 'completed' || d.status === 'failed') {
          setPolling(false);
        } else {
          setPolling(true);
        }
      }
    } catch {
      setLoading(false);
    }
  }, [docId]);

  useEffect(() => {
    fetchAnalysis();
  }, [fetchAnalysis]);

  // Live polling while processing
  useEffect(() => {
    if (!polling) return;
    const interval = setInterval(fetchAnalysis, 3000);
    return () => clearInterval(interval);
  }, [polling, fetchAnalysis]);

  if (loading) {
    return (
      <div className="analysis-card analysis-card--loading" id="analysis-loading">
        <div className="analysis-card__spinner" />
        <p className="analysis-card__loading-text">Loading analysis...</p>
      </div>
    );
  }

  if (!data || data.status === 'queued' || data.status === 'processing') {
    return (
      <div className="analysis-card analysis-card--processing" id="analysis-processing">
        <div className="analysis-card__processing-icon">
          <svg width="32" height="32" viewBox="0 0 24 24" fill="none" stroke="#F59E0B" strokeWidth="2">
            <path d="M12 2v4M12 18v4M4.93 4.93l2.83 2.83M16.24 16.24l2.83 2.83M2 12h4M18 12h4M4.93 19.07l2.83-2.83M16.24 7.76l2.83-2.83" strokeLinecap="round"/>
          </svg>
        </div>
        <p className="analysis-card__title">AI Processing in Progress</p>
        <p className="analysis-card__subtitle">Extracting entities and relationships from your document...</p>
        <div className="analysis-card__pulse-bar">
          <div className="analysis-card__pulse-bar-fill" />
        </div>
      </div>
    );
  }

  if (data.status === 'failed') {
    return (
      <div className="analysis-card analysis-card--failed" id="analysis-failed">
        <AlertCircle size={28} color="#A1A1AA" aria-hidden="true" />
        <p className="analysis-card__title">Processing Failed</p>
        <p className="analysis-card__subtitle">The AI pipeline encountered an error. You may retry processing.</p>
      </div>
    );
  }

  return (
    <div className="analysis-card" id="analysis-complete">
      {/* Header */}
      <div className="analysis-card__header">
        <div>
          <h3 className="analysis-card__title">Knowledge Extraction Complete</h3>
          <p className="analysis-card__meta">
            {data.model_provider} · Prompt {data.prompt_version} · {data.tokens_used?.toLocaleString()} tokens · {data.processing_ms}ms
          </p>
        </div>
        <ConfidenceGauge score={data.confidence_score} size={72} />
      </div>

      {/* Summary */}
      {data.summary && (
        <div className="analysis-card__summary">
          <p>{data.summary}</p>
        </div>
      )}

      {/* Stats Row */}
      <div className="analysis-card__stats">
        <div className="analysis-stat">
          <span className="analysis-stat__value">{data.entity_count}</span>
          <span className="analysis-stat__label">Entities</span>
        </div>
        <div className="analysis-stat">
          <span className="analysis-stat__value">{data.relationship_count}</span>
          <span className="analysis-stat__label">Relationships</span>
        </div>
        <div className="analysis-stat">
          <span className="analysis-stat__value">{data.evidence_count}</span>
          <span className="analysis-stat__label">Evidence</span>
        </div>
        <div className="analysis-stat">
          <span className="analysis-stat__value">{Math.round(data.confidence_score * 100)}%</span>
          <span className="analysis-stat__label">Confidence</span>
        </div>
      </div>

      {/* Tab Navigation */}
      <div className="analysis-card__tabs">
        <button
          className={`analysis-tab ${activeTab === 'entities' ? 'analysis-tab--active' : ''}`}
          onClick={() => setActiveTab('entities')}
          id="tab-entities"
        >
          Entities ({data.entity_count})
        </button>
        <button
          className={`analysis-tab ${activeTab === 'relationships' ? 'analysis-tab--active' : ''}`}
          onClick={() => setActiveTab('relationships')}
          id="tab-relationships"
        >
          Relationships ({data.relationship_count})
        </button>
      </div>

      {/* Entity List */}
      {activeTab === 'entities' && (
        <div className="analysis-card__list" id="entities-list">
          {(data.entities || []).length === 0 && (
            <p className="analysis-card__empty">No entities extracted</p>
          )}
          {(data.entities || []).map(e => (
            <div key={e.id} className="analysis-item" id={`entity-${e.id}`}>
              <div className="analysis-item__header">
                <EntityBadge type={e.entity_type} />
                <span className="analysis-item__name">{e.name}</span>
                <span className="analysis-item__confidence">{Math.round(e.confidence_score * 100)}%</span>
              </div>
              {e.description && (
                <p className="analysis-item__desc">{e.description}</p>
              )}
              {e.source_text && (
                <blockquote className="analysis-item__evidence">
                  <span className="analysis-item__evidence-label">Evidence</span>
                  {e.source_text}
                </blockquote>
              )}
            </div>
          ))}
        </div>
      )}

      {/* Relationship List */}
      {activeTab === 'relationships' && (
        <div className="analysis-card__list" id="relationships-list">
          {(data.relationships || []).length === 0 && (
            <p className="analysis-card__empty">No relationships extracted</p>
          )}
          {(data.relationships || []).map(r => (
            <div key={r.id} className="analysis-item" id={`rel-${r.id}`}>
              <div className="analysis-item__header">
                <span className="analysis-item__relation-type">{r.relation_type}</span>
                <span className="analysis-item__confidence">{Math.round(r.confidence_score * 100)}%</span>
              </div>
              {r.source_text && (
                <blockquote className="analysis-item__evidence">
                  <span className="analysis-item__evidence-label">Evidence</span>
                  {r.source_text}
                </blockquote>
              )}
            </div>
          ))}
        </div>
      )}

      {/* This card is an intentionally always-dark "command center" panel (no dark:
          pairs anywhere in the component), so colors below are the raw, theme-invariant
          brand tokens from DESIGN.md rather than the light/dark CSS vars. */}
      <style jsx>{`
        .analysis-card {
          background: rgba(24,24,27,0.6); border: 1px solid rgba(255,255,255,0.10);
          border-radius: 20px; padding: 24px; display: flex; flex-direction: column; gap: 20px;
        }
        .analysis-card--loading, .analysis-card--processing, .analysis-card--failed {
          align-items: center; justify-content: center; min-height: 200px; text-align: center; gap: 12px;
        }
        .analysis-card__spinner {
          width: 32px; height: 32px; border: 3px solid rgba(255,255,255,0.10); border-top-color: #F59E0B;
          border-radius: 50%; animation: spin 0.8s linear infinite;
        }
        @keyframes spin { to { transform: rotate(360deg); } }
        .analysis-card__processing-icon svg { animation: spin 1.2s linear infinite; }
        .analysis-card__loading-text, .analysis-card__subtitle { color: #A1A1AA; font-size: 0.9rem; margin: 0; }
        .analysis-card__title { font-size: 1.1rem; font-weight: 600; color: #FAFAFA; margin: 0; }

        .analysis-card__header {
          display: flex; justify-content: space-between; align-items: flex-start; gap: 16px;
        }
        .analysis-card__meta { color: #A1A1AA; font-size: 0.78rem; margin: 4px 0 0; }

        .analysis-card__summary {
          background: rgba(196,181,253,0.08); border: 1px solid rgba(196,181,253,0.20);
          border-radius: 12px; padding: 14px 16px;
        }
        .analysis-card__summary p { color: #A1A1AA; font-size: 0.9rem; margin: 0; line-height: 1.6; }

        .analysis-card__stats { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; }
        .analysis-stat {
          background: rgba(255,255,255,0.03); border: 1px solid rgba(255,255,255,0.10);
          border-radius: 12px; padding: 12px; text-align: center;
        }
        .analysis-stat__value { display: block; font-size: 1.4rem; font-weight: 700; color: #FAFAFA; }
        .analysis-stat__label { font-size: 0.72rem; color: #A1A1AA; text-transform: uppercase; letter-spacing: 0.06em; }

        .analysis-card__tabs { display: flex; gap: 8px; border-bottom: 1px solid rgba(255,255,255,0.10); padding-bottom: 8px; }
        .analysis-tab {
          background: none; border: none; padding: 6px 16px; font-size: 0.85rem;
          color: #A1A1AA; cursor: pointer; border-radius: 8px; transition: all 0.15s;
        }
        .analysis-tab:hover { background: rgba(255,255,255,0.05); color: #FAFAFA; }
        .analysis-tab--active { background: rgba(234,88,12,0.14); color: #F97316; font-weight: 600; }

        .analysis-card__list { display: flex; flex-direction: column; gap: 10px; max-height: 400px; overflow-y: auto; }
        .analysis-card__empty { color: #A1A1AA; font-size: 0.9rem; text-align: center; padding: 24px; }

        .analysis-item {
          background: rgba(255,255,255,0.02); border: 1px solid rgba(255,255,255,0.10);
          border-radius: 12px; padding: 12px 14px; display: flex; flex-direction: column; gap: 6px;
          transition: background 0.15s;
        }
        .analysis-item:hover { background: rgba(255,255,255,0.04); }
        .analysis-item__header { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
        .analysis-item__name { font-weight: 600; color: #FAFAFA; font-size: 0.9rem; flex: 1; }
        .analysis-item__relation-type {
          background: rgba(196,181,253,0.15); color: #C4B5FD;
          border: 1px solid rgba(196,181,253,0.25);
          border-radius: 6px; padding: 2px 8px; font-size: 0.72rem; font-weight: 600;
          letter-spacing: 0.06em;
        }
        .analysis-item__confidence { font-size: 0.75rem; color: #F59E0B; font-weight: 600; margin-left: auto; }
        .analysis-item__desc { color: #A1A1AA; font-size: 0.82rem; margin: 0; }
        .analysis-item__evidence {
          background: rgba(255,255,255,0.03); border-left: 2px solid rgba(255,255,255,0.18);
          padding: 8px 12px; border-radius: 0 8px 8px 0; margin: 0;
          color: #A1A1AA; font-size: 0.8rem; font-style: italic;
          display: flex; flex-direction: column; gap: 4px;
        }
        .analysis-item__evidence-label {
          font-style: normal; font-size: 0.68rem; font-weight: 600;
          text-transform: uppercase; letter-spacing: 0.08em; color: #A1A1AA;
        }

        .analysis-card__pulse-bar {
          width: 100%; max-width: 200px; height: 4px;
          background: rgba(255,255,255,0.10); border-radius: 999px; overflow: hidden;
        }
        .analysis-card__pulse-bar-fill {
          height: 100%; width: 40%; background: linear-gradient(90deg, #F59E0B, #C4B5FD);
          border-radius: 999px; animation: pulse-slide 1.5s ease-in-out infinite;
        }
        @keyframes pulse-slide {
          0% { transform: translateX(-100%); }
          100% { transform: translateX(350%); }
        }
      `}</style>
    </div>
  );
}
