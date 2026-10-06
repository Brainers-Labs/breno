'use client';

import { useState, useEffect, useCallback } from 'react';
import { useParams } from 'next/navigation';
import AnalysisCard from '@/components/ui/analysis-card';
import { DashboardLayout } from '@/components/layout/dashboard-layout';

interface Document {
  id: string;
  title: string;
  status: string;
  content_hash: string;
  created_at: string;
  updated_at: string;
  can_edit?: boolean;
}

interface JobStatus {
  job_id: string;
  status: string;
  last_error?: string;
}

export default function DocumentDetailPage() {
  const params = useParams();
  const docId = params.id as string;

  const [doc, setDoc] = useState<Document | null>(null);
  const [job, setJob] = useState<JobStatus | null>(null);
  const [loadState, setLoadState] = useState<'loading' | 'done' | 'error'>('loading');
  const [triggering, setTriggering] = useState(false);
  const [triggerMsg, setTriggerMsg] = useState('');

  const fetchDocument = useCallback(async () => {
    try {
      const res = await fetch(`/api/documents/${docId}`);
      const data = await res.json();
      if (data.success) {
        setDoc(data.data);
        setLoadState('done');
      } else {
        setLoadState('error');
      }
    } catch {
      setLoadState('error');
    }
  }, [docId]);

  const fetchJobStatus = useCallback(async () => {
    if (!doc?.id) return;
    try {
      const res = await fetch(`/api/documents/${docId}/status`);
      const data = await res.json();
      if (data.success && data.data?.job) {
        setJob(data.data.job);
      }
    } catch { /* non-fatal */ }
  }, [docId, doc?.id]);

  useEffect(() => { fetchDocument(); }, [fetchDocument]);
  useEffect(() => { fetchJobStatus(); }, [fetchJobStatus]);

  const triggerProcessing = async () => {
    setTriggering(true);
    setTriggerMsg('');
    try {
      const res = await fetch(`/api/processing/run/${docId}`, { method: 'POST' });
      const data = await res.json();
      if (data.success) {
        setTriggerMsg('AI processing pipeline started successfully');
        fetchJobStatus();
      } else {
        setTriggerMsg(data.error?.message || 'Failed to trigger processing');
      }
    } catch {
      setTriggerMsg('Network error — try again');
    } finally {
      setTriggering(false);
    }
  };

  if (loadState === 'loading') {
    return (
      <DashboardLayout title="Document">
        <div className="doc-detail-page">
          <div className="doc-detail-loading">
            <div className="doc-detail-spinner" />
            <span>Loading document...</span>
          </div>
        </div>
      </DashboardLayout>
    );
  }

  if (loadState === 'error' || !doc) {
    return (
      <DashboardLayout title="Document">
        <div className="doc-detail-page">
          <p style={{ color: 'var(--text-secondary)' }}>Document not found or failed to load.</p>
        </div>
      </DashboardLayout>
    );
  }

  return (
    <DashboardLayout title="Document">
    <div className="doc-detail-page">
      {/* Breadcrumb */}
      <nav className="doc-detail-breadcrumb">
        <a href="/documents" className="doc-detail-breadcrumb__link">Knowledge Base</a>
        <span className="doc-detail-breadcrumb__sep">›</span>
        <span className="doc-detail-breadcrumb__current">{doc.title}</span>
      </nav>

      {/* Document Header */}
      <div className="doc-detail-header">
        <div>
          <h1 className="doc-detail-title">{doc.title}</h1>
          <div className="doc-detail-meta">
            <span
              className="doc-detail-status"
              style={{ color: 'var(--text-secondary)', background: 'var(--bg-surface-subtle)', border: '1px solid var(--border-default)' }}
            >
              {doc.status}
            </span>
            <span className="doc-detail-hash">
              <code title={doc.content_hash}>{doc.content_hash.slice(0, 16)}…</code>
            </span>
            <span className="doc-detail-date">
              Uploaded {new Date(doc.created_at).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })}
            </span>
          </div>
        </div>
        <button
          className="doc-detail-process-btn"
          onClick={triggerProcessing}
          disabled={triggering || doc.can_edit === false}
          title={doc.can_edit === false ? "Only this space's owners and contributors, or workspace admins, can reprocess it" : undefined}
          id="trigger-processing-btn"
        >
          {triggering ? (
            <>
              <div className="btn-spinner" />
              Processing...
            </>
          ) : (
            <>
              <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                <polygon points="5 3 19 12 5 21 5 3"/>
              </svg>
              Run AI Pipeline
            </>
          )}
        </button>
      </div>

      {triggerMsg && (
        <div className="doc-detail-trigger-msg" id="trigger-msg">
          {triggerMsg}
        </div>
      )}

      {/* Analysis Card */}
      <div className="doc-detail-analysis">
        <AnalysisCard docId={docId} />
      </div>

      <style jsx>{`
        /* Theme-aware via the app's CSS custom properties (globals.css). */
        .doc-detail-page { max-width: 960px; }
        .doc-detail-loading {
          display: flex; align-items: center; gap: 12px; color: var(--text-secondary); padding: 48px;
        }
        .doc-detail-spinner {
          width: 24px; height: 24px; border: 2px solid var(--border-default); border-top-color: var(--action-primary);
          border-radius: 50%; animation: spin 0.7s linear infinite;
        }
        @keyframes spin { to { transform: rotate(360deg); } }

        .doc-detail-breadcrumb { display: flex; align-items: center; gap: 8px; margin-bottom: 24px; }
        .doc-detail-breadcrumb__link { color: var(--action-primary); font-size: 0.85rem; text-decoration: none; }
        .doc-detail-breadcrumb__link:hover { text-decoration: underline; }
        .doc-detail-breadcrumb__sep { color: var(--text-secondary); font-size: 0.85rem; }
        .doc-detail-breadcrumb__current { color: var(--text-secondary); font-size: 0.85rem; }

        .doc-detail-header {
          display: flex; justify-content: space-between; align-items: flex-start;
          margin-bottom: 24px; gap: 16px;
        }
        .doc-detail-title { font-size: 1.6rem; font-weight: 700; color: var(--text-primary); margin: 0 0 10px; }
        .doc-detail-meta { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; }
        .doc-detail-status {
          border-radius: 6px; padding: 3px 10px; font-size: 0.75rem; font-weight: 600;
          letter-spacing: 0.04em; text-transform: uppercase;
        }
        .doc-detail-hash code { font-size: 0.8rem; color: var(--text-secondary); font-family: monospace; }
        .doc-detail-date { font-size: 0.8rem; color: var(--text-secondary); }

        .doc-detail-process-btn {
          display: flex; align-items: center; gap: 8px;
          background: var(--gradient-intelligence);
          color: white; border: none; border-radius: 12px;
          padding: 10px 20px; font-size: 0.875rem; font-weight: 500;
          cursor: pointer; transition: all 0.15s; white-space: nowrap;
        }
        .doc-detail-process-btn:hover:not(:disabled) { opacity: 0.9; transform: translateY(-1px); }
        .doc-detail-process-btn:disabled { opacity: 0.6; cursor: not-allowed; }
        .btn-spinner {
          width: 14px; height: 14px; border: 2px solid rgba(255,255,255,0.3);
          border-top-color: white; border-radius: 50%; animation: spin 0.7s linear infinite;
        }

        .doc-detail-trigger-msg {
          background: var(--intelligence-soft); border: 1px solid var(--border-default);
          border-radius: 10px; padding: 10px 16px; color: var(--intelligence-accent); font-size: 0.875rem;
          margin-bottom: 20px;
        }

        .doc-detail-analysis { margin-top: 8px; }
      `}</style>
    </div>
    </DashboardLayout>
  );
}
