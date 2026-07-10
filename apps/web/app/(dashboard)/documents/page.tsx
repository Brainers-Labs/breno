'use client';

import { useState, useEffect, useCallback } from 'react';
import UploadZone from '@/components/ui/upload-zone';
import { DashboardLayout } from '@/components/layout/dashboard-layout';

interface Document {
  id: string;
  org_id: string;
  title: string;
  status: string;
  content_hash: string;
  created_at: string;
  updated_at: string;
}

const STATUS_COLORS: Record<string, string> = {
  queued:         '#6366f1',
  processing:     '#f59e0b',
  completed:      '#22c55e',
  failed:         '#ef4444',
  text_extracted: '#8b5cf6',
  stored:         '#06b6d4',
  uploaded:       '#64748b',
};

const STATUS_LABELS: Record<string, string> = {
  queued:         'Queued',
  processing:     'Processing',
  completed:      'Completed',
  failed:         'Failed',
  text_extracted: 'Text Extracted',
  stored:         'Stored',
  uploaded:       'Uploaded',
};

function StatusBadge({ status }: { status: string }) {
  const color = STATUS_COLORS[status] || '#64748b';
  return (
    <span style={{
      background: `${color}20`,
      color,
      border: `1px solid ${color}40`,
      borderRadius: '6px',
      padding: '2px 10px',
      fontSize: '0.75rem',
      fontWeight: 600,
      letterSpacing: '0.04em',
    }}>
      {STATUS_LABELS[status] || status}
    </span>
  );
}

function EmptyState({ type }: { type: 'empty' | 'loading' | 'error' }) {
  if (type === 'loading') {
    return (
      <div className="empty-state" id="documents-loading-state">
        <div className="empty-state__icon empty-state__icon--spin">
          <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5">
            <path d="M12 2v4M12 18v4M4.93 4.93l2.83 2.83M16.24 16.24l2.83 2.83M2 12h4M18 12h4M4.93 19.07l2.83-2.83M16.24 7.76l2.83-2.83" strokeLinecap="round"/>
          </svg>
        </div>
        <p className="empty-state__text">Loading documents...</p>
      </div>
    );
  }
  if (type === 'error') {
    return (
      <div className="empty-state" id="documents-error-state">
        <div className="empty-state__icon" style={{ color: '#ef4444' }}>
          <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5">
            <circle cx="12" cy="12" r="10"/><path d="M15 9l-6 6M9 9l6 6" strokeLinecap="round"/>
          </svg>
        </div>
        <p className="empty-state__text">Failed to load documents</p>
        <p className="empty-state__subtext">Check your connection and try again</p>
      </div>
    );
  }
  return (
    <div className="empty-state" id="documents-empty-state">
      <div className="empty-state__icon">
        <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.2">
          <path d="M14 2H6a2 2 0 00-2 2v16a2 2 0 002 2h12a2 2 0 002-2V8z"/><polyline points="14 2 14 8 20 8"/>
          <line x1="16" y1="13" x2="8" y2="13"/><line x1="16" y1="17" x2="8" y2="17"/><polyline points="10 9 9 9 8 9"/>
        </svg>
      </div>
      <p className="empty-state__text">No documents yet</p>
      <p className="empty-state__subtext">Upload your first document using the panel above to begin building your knowledge base.</p>
    </div>
  );
}

export default function DocumentsPage() {
  const [documents, setDocuments] = useState<Document[]>([]);
  const [loadState, setLoadState] = useState<'loading' | 'error' | 'done'>('loading');
  const [showUpload, setShowUpload] = useState(false);

  const fetchDocuments = useCallback(async () => {
    setLoadState('loading');
    try {
      const res = await fetch('/api/documents');
      const data = await res.json();
      if (data.success) {
        setDocuments(data.data || []);
        setLoadState('done');
      } else {
        setLoadState('error');
      }
    } catch {
      setLoadState('error');
    }
  }, []);

  useEffect(() => {
    fetchDocuments();
  }, [fetchDocuments]);

  const handleUploadComplete = useCallback(() => {
    setShowUpload(false);
    fetchDocuments();
  }, [fetchDocuments]);

  return (
    <DashboardLayout title="Documents">
    <div className="documents-page">
      {/* Page Header */}
      <div className="documents-header">
        <div>
          <h1 className="documents-title">Knowledge Base</h1>
          <p className="documents-subtitle">
            Upload and manage your organisation's documents
          </p>
        </div>
        <button
          className="documents-upload-btn"
          onClick={() => setShowUpload(v => !v)}
          id="toggle-upload-panel-btn"
        >
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
            {showUpload
              ? <path d="M18 6L6 18M6 6l12 12" strokeLinecap="round"/>
              : <><path d="M21 15v4a2 2 0 01-2 2H5a2 2 0 01-2-2v-4M17 8l-5-5-5 5M12 3v12" strokeLinecap="round" strokeLinejoin="round"/></>
            }
          </svg>
          {showUpload ? 'Cancel' : 'Upload Document'}
        </button>
      </div>

      {/* Upload Panel */}
      {showUpload && (
        <div className="documents-upload-panel" id="upload-panel">
          <UploadZone onUploadComplete={handleUploadComplete} />
        </div>
      )}

      {/* Stats Row */}
      {loadState === 'done' && documents.length > 0 && (
        <div className="documents-stats">
          <div className="documents-stat">
            <span className="documents-stat__value">{documents.length}</span>
            <span className="documents-stat__label">Total Documents</span>
          </div>
          <div className="documents-stat">
            <span className="documents-stat__value">
              {documents.filter(d => d.status === 'queued' || d.status === 'processing').length}
            </span>
            <span className="documents-stat__label">Processing</span>
          </div>
          <div className="documents-stat">
            <span className="documents-stat__value">
              {documents.filter(d => d.status === 'completed').length}
            </span>
            <span className="documents-stat__label">Completed</span>
          </div>
          <div className="documents-stat">
            <span className="documents-stat__value">
              {documents.filter(d => d.status === 'failed').length}
            </span>
            <span className="documents-stat__label">Failed</span>
          </div>
        </div>
      )}

      {/* Documents List */}
      <div className="documents-list-container">
        {loadState === 'loading' && <EmptyState type="loading" />}
        {loadState === 'error' && <EmptyState type="error" />}
        {loadState === 'done' && documents.length === 0 && <EmptyState type="empty" />}
        {loadState === 'done' && documents.length > 0 && (
          <div className="documents-table" id="documents-table">
            <div className="documents-table__header">
              <span>Title</span>
              <span>Status</span>
              <span>Hash</span>
              <span>Uploaded</span>
            </div>
            {documents.map(doc => (
              <div key={doc.id} className="documents-table__row" id={`doc-row-${doc.id}`}>
                <div className="documents-table__cell documents-table__cell--title">
                  <div className="doc-icon">
                    <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                      <path d="M14 2H6a2 2 0 00-2 2v16a2 2 0 002 2h12a2 2 0 002-2V8z"/><polyline points="14 2 14 8 20 8"/>
                    </svg>
                  </div>
                  <span className="doc-title" title={doc.title}>{doc.title}</span>
                </div>
                <div className="documents-table__cell">
                  <StatusBadge status={doc.status} />
                </div>
                <div className="documents-table__cell documents-table__cell--hash">
                  <code title={doc.content_hash}>{doc.content_hash.slice(0, 12)}…</code>
                </div>
                <div className="documents-table__cell documents-table__cell--date">
                  {new Date(doc.created_at).toLocaleDateString('en-GB', {
                    day: 'numeric', month: 'short', year: 'numeric',
                  })}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      <style jsx>{`
        /* Light theme, aligned with the app shell (bg #F8FAFC, slate text). */
        .documents-page { max-width: 1200px; }

        .documents-header {
          display: flex; justify-content: space-between; align-items: flex-start;
          margin-bottom: 32px;
        }
        .documents-title {
          font-size: 1.75rem; font-weight: 700; color: #0f172a; margin: 0 0 8px;
        }
        .documents-subtitle { color: #64748b; margin: 0; font-size: 0.9rem; }

        .documents-upload-btn {
          display: flex; align-items: center; gap: 8px;
          background: #6366f1; color: white; border: none; border-radius: 12px;
          padding: 10px 20px; font-size: 0.9rem; font-weight: 500; cursor: pointer;
          transition: all 0.15s ease; white-space: nowrap;
        }
        .documents-upload-btn:hover { background: #4f46e5; transform: translateY(-1px); }

        .documents-upload-panel {
          background: #ffffff; border: 1px solid #e2e8f0;
          border-radius: 20px; padding: 24px; margin-bottom: 24px;
        }

        .documents-stats {
          display: grid; grid-template-columns: repeat(4, 1fr); gap: 16px; margin-bottom: 24px;
        }
        .documents-stat {
          background: #ffffff; border: 1px solid #e2e8f0;
          border-radius: 16px; padding: 20px; display: flex; flex-direction: column; gap: 4px;
        }
        .documents-stat__value { font-size: 1.75rem; font-weight: 700; color: #0f172a; }
        .documents-stat__label { font-size: 0.8rem; color: #64748b; }

        .documents-list-container {
          background: #ffffff; border: 1px solid #e2e8f0; border-radius: 20px; overflow: hidden;
        }

        .documents-table__header {
          display: grid; grid-template-columns: 1fr 140px 160px 120px;
          padding: 14px 24px; background: #f8fafc;
          border-bottom: 1px solid #e2e8f0;
          font-size: 0.75rem; color: #64748b; text-transform: uppercase; letter-spacing: 0.06em;
          font-weight: 600;
        }
        .documents-table__row {
          display: grid; grid-template-columns: 1fr 140px 160px 120px;
          padding: 16px 24px; border-bottom: 1px solid #f1f5f9;
          transition: background 0.15s ease; align-items: center;
        }
        .documents-table__row:last-child { border-bottom: none; }
        .documents-table__row:hover { background: #f8fafc; }

        .documents-table__cell--title { display: flex; align-items: center; gap: 10px; overflow: hidden; }
        .doc-icon { color: #6366f1; flex-shrink: 0; }
        .doc-title { color: #334155; font-size: 0.9rem; font-weight: 500; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
        .documents-table__cell--hash code { color: #64748b; font-size: 0.8rem; font-family: monospace; }
        .documents-table__cell--date { color: #64748b; font-size: 0.85rem; }

        .empty-state {
          padding: 64px 32px; text-align: center; display: flex;
          flex-direction: column; align-items: center; gap: 12px;
        }
        .empty-state__icon { color: #cbd5e1; }
        .empty-state__icon--spin svg { animation: spin 1s linear infinite; }
        @keyframes spin { from { transform: rotate(0deg); } to { transform: rotate(360deg); } }
        .empty-state__text { font-size: 1.1rem; color: #475569; font-weight: 500; margin: 0; }
        .empty-state__subtext { color: #94a3b8; font-size: 0.85rem; margin: 0; max-width: 360px; }
      `}</style>
    </div>
    </DashboardLayout>
  );
}
