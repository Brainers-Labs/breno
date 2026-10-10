'use client';

import { useState, useEffect, useCallback } from 'react';
import UploadZone from '@/components/ui/upload-zone';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Card } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { FileText, Upload, X, Loader2, FileWarning } from 'lucide-react';

interface Document {
  id: string;
  org_id: string;
  title: string;
  status: string;
  content_hash: string;
  created_at: string;
  updated_at: string;
}

// Status is conveyed by the label text alone now — no per-status color-coding.
const STATUS_PILL = 'bg-surface-subtle text-secondary border-hairline';

const STATUS_LABELS: Record<string, string> = {
  queued: 'Queued', processing: 'Processing', completed: 'Completed', failed: 'Failed',
  text_extracted: 'Text Extracted', stored: 'Stored', uploaded: 'Uploaded',
};

function StatusBadge({ status }: { status: string }) {
  return (
    <span className={`inline-flex items-center px-2.5 py-0.5 rounded-full border text-xs font-semibold tracking-wide ${STATUS_PILL}`}>
      {STATUS_LABELS[status] || status}
    </span>
  );
}

function StatCard({ label, value, color }: { label: string; value: number; color: string }) {
  return (
    <Card className="p-5">
      <p className={`text-2xl font-bold ${color}`}>{value}</p>
      <p className="text-xs text-secondary mt-0.5">{label}</p>
    </Card>
  );
}

function StateBlock({ type }: { type: 'empty' | 'loading' | 'error' }) {
  const content = {
    loading: { icon: <Loader2 size={40} className="animate-spin text-action-primary" />, title: 'Loading documents…', sub: '' },
    error:   { icon: <FileWarning size={40} className="text-secondary" />, title: 'Failed to load documents', sub: 'Check your connection and try again.' },
    empty:   { icon: <FileText size={44} className="text-secondary" />, title: 'No documents yet', sub: 'Upload your first document using the panel above to begin building your knowledge base.' },
  }[type];
  return (
    <div className="flex flex-col items-center justify-center gap-3 py-20 px-8 text-center">
      {content.icon}
      <p className="text-lg font-semibold text-primary">{content.title}</p>
      {content.sub && <p className="text-sm text-secondary max-w-sm">{content.sub}</p>}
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

  const stats = {
    total: documents.length,
    processing: documents.filter(d => d.status === 'queued' || d.status === 'processing').length,
    completed: documents.filter(d => d.status === 'completed').length,
    failed: documents.filter(d => d.status === 'failed').length,
  };

  return (
    <DashboardLayout title="Documents">
      <div className="max-w-6xl mx-auto space-y-6">
        {/* Header */}
        <div className="flex items-start justify-between gap-4">
          <div>
            <h1 className="text-2xl font-bold text-primary tracking-tight">Knowledge Base</h1>
            <p className="text-sm text-secondary mt-1">Upload and manage your organisation&apos;s documents.</p>
          </div>
          <Button variant={showUpload ? 'outline' : 'primary'} onClick={() => setShowUpload(v => !v)} id="toggle-upload-panel-btn">
            {showUpload ? <X size={16} /> : <Upload size={16} />}
            {showUpload ? 'Cancel' : 'Upload Document'}
          </Button>
        </div>

        {/* Upload panel */}
        {showUpload && (
          <Card id="upload-panel">
            <UploadZone onUploadComplete={handleUploadComplete} />
          </Card>
        )}

        {/* Stats */}
        {loadState === 'done' && documents.length > 0 && (
          <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
            <StatCard label="Total Documents" value={stats.total} color="text-primary" />
            <StatCard label="Processing" value={stats.processing} color="text-primary" />
            <StatCard label="Completed" value={stats.completed} color="text-primary" />
            <StatCard label="Failed" value={stats.failed} color="text-primary" />
          </div>
        )}

        {/* List */}
        <Card className="p-0 overflow-hidden">
          {loadState === 'loading' && <StateBlock type="loading" />}
          {loadState === 'error' && <StateBlock type="error" />}
          {loadState === 'done' && documents.length === 0 && <StateBlock type="empty" />}
          {loadState === 'done' && documents.length > 0 && (
            <div id="documents-table">
              <div className="hidden md:grid grid-cols-[1fr_140px_160px_120px] gap-4 px-6 py-3 bg-surface-subtle/60 border-b border-hairline text-[11px] font-semibold uppercase tracking-wider text-secondary">
                <span>Title</span><span>Status</span><span>Hash</span><span>Uploaded</span>
              </div>
              {documents.map(doc => (
                <div
                  key={doc.id}
                  id={`doc-row-${doc.id}`}
                  className="grid grid-cols-1 md:grid-cols-[1fr_140px_160px_120px] gap-2 md:gap-4 px-6 py-4 border-b border-hairline last:border-b-0 hover:bg-surface-subtle transition-colors items-center"
                >
                  <div className="flex items-center gap-2.5 min-w-0">
                    <FileText size={16} className="text-secondary flex-shrink-0" />
                    <span className="text-sm font-medium text-primary truncate" title={doc.title}>{doc.title}</span>
                  </div>
                  <div><StatusBadge status={doc.status} /></div>
                  <div className="text-xs font-mono text-secondary" title={doc.content_hash}>{doc.content_hash.slice(0, 12)}…</div>
                  <div className="text-xs text-secondary">
                    {new Date(doc.created_at).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', year: 'numeric' })}
                  </div>
                </div>
              ))}
            </div>
          )}
        </Card>
      </div>
    </DashboardLayout>
  );
}
