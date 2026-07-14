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

// Theme-aware status pill styles (matches the connectors StateBadge convention).
const STATUS_STYLES: Record<string, string> = {
  queued:         'bg-indigo-500/10 text-indigo-600 dark:text-indigo-400 border-indigo-500/30',
  processing:     'bg-amber-500/10 text-amber-600 dark:text-amber-400 border-amber-500/30',
  completed:      'bg-emerald-500/10 text-emerald-600 dark:text-emerald-400 border-emerald-500/30',
  failed:         'bg-red-500/10 text-red-600 dark:text-red-400 border-red-500/30',
  text_extracted: 'bg-violet-500/10 text-violet-600 dark:text-violet-400 border-violet-500/30',
  stored:         'bg-cyan-500/10 text-cyan-600 dark:text-cyan-400 border-cyan-500/30',
  uploaded:       'bg-slate-500/10 text-slate-600 dark:text-slate-400 border-slate-400/30',
};

const STATUS_LABELS: Record<string, string> = {
  queued: 'Queued', processing: 'Processing', completed: 'Completed', failed: 'Failed',
  text_extracted: 'Text Extracted', stored: 'Stored', uploaded: 'Uploaded',
};

function StatusBadge({ status }: { status: string }) {
  const cls = STATUS_STYLES[status] || STATUS_STYLES.uploaded;
  return (
    <span className={`inline-flex items-center px-2.5 py-0.5 rounded-full border text-xs font-semibold tracking-wide ${cls}`}>
      {STATUS_LABELS[status] || status}
    </span>
  );
}

function StatCard({ label, value, color }: { label: string; value: number; color: string }) {
  return (
    <Card className="p-5">
      <p className={`text-2xl font-bold ${color}`}>{value}</p>
      <p className="text-xs text-slate-500 mt-0.5">{label}</p>
    </Card>
  );
}

function StateBlock({ type }: { type: 'empty' | 'loading' | 'error' }) {
  const content = {
    loading: { icon: <Loader2 size={40} className="animate-spin text-indigo-500" />, title: 'Loading documents…', sub: '' },
    error:   { icon: <FileWarning size={40} className="text-red-500" />, title: 'Failed to load documents', sub: 'Check your connection and try again.' },
    empty:   { icon: <FileText size={44} className="text-slate-300 dark:text-slate-600" />, title: 'No documents yet', sub: 'Upload your first document using the panel above to begin building your knowledge base.' },
  }[type];
  return (
    <div className="flex flex-col items-center justify-center gap-3 py-20 px-8 text-center">
      {content.icon}
      <p className="text-lg font-semibold text-slate-700 dark:text-slate-200">{content.title}</p>
      {content.sub && <p className="text-sm text-slate-500 dark:text-slate-400 max-w-sm">{content.sub}</p>}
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
            <h1 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight">Knowledge Base</h1>
            <p className="text-sm text-slate-500 dark:text-slate-400 mt-1">Upload and manage your organisation&apos;s documents.</p>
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
            <StatCard label="Total Documents" value={stats.total} color="text-slate-800 dark:text-slate-200" />
            <StatCard label="Processing" value={stats.processing} color="text-amber-500 dark:text-amber-400" />
            <StatCard label="Completed" value={stats.completed} color="text-emerald-500 dark:text-emerald-400" />
            <StatCard label="Failed" value={stats.failed} color="text-red-500 dark:text-red-400" />
          </div>
        )}

        {/* List */}
        <Card className="p-0 overflow-hidden">
          {loadState === 'loading' && <StateBlock type="loading" />}
          {loadState === 'error' && <StateBlock type="error" />}
          {loadState === 'done' && documents.length === 0 && <StateBlock type="empty" />}
          {loadState === 'done' && documents.length > 0 && (
            <div id="documents-table">
              <div className="hidden md:grid grid-cols-[1fr_140px_160px_120px] gap-4 px-6 py-3 bg-slate-50 dark:bg-slate-900/60 border-b border-slate-200 dark:border-slate-800 text-[11px] font-semibold uppercase tracking-wider text-slate-500">
                <span>Title</span><span>Status</span><span>Hash</span><span>Uploaded</span>
              </div>
              {documents.map(doc => (
                <div
                  key={doc.id}
                  id={`doc-row-${doc.id}`}
                  className="grid grid-cols-1 md:grid-cols-[1fr_140px_160px_120px] gap-2 md:gap-4 px-6 py-4 border-b border-slate-100 dark:border-slate-800/60 last:border-b-0 hover:bg-slate-50 dark:hover:bg-slate-900/40 transition-colors items-center"
                >
                  <div className="flex items-center gap-2.5 min-w-0">
                    <FileText size={16} className="text-indigo-500 flex-shrink-0" />
                    <span className="text-sm font-medium text-slate-700 dark:text-slate-200 truncate" title={doc.title}>{doc.title}</span>
                  </div>
                  <div><StatusBadge status={doc.status} /></div>
                  <div className="text-xs font-mono text-slate-500 dark:text-slate-400" title={doc.content_hash}>{doc.content_hash.slice(0, 12)}…</div>
                  <div className="text-xs text-slate-500 dark:text-slate-400">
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
