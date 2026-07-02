'use client';

import { useRef, useState, useCallback } from 'react';

export type UploadState = 'idle' | 'uploading' | 'success' | 'failed' | 'duplicate';

interface UploadResult {
  id: string;
  status: string;
  job_id: string;
  duplicate: boolean;
  metadata: {
    filename: string;
    mime_type: string;
    size: number;
    content_hash: string;
    word_count: number;
    character_count: number;
    page_count: number;
  };
}

interface UploadZoneProps {
  onUploadComplete?: (result: UploadResult) => void;
  orgId?: string;
}

const ACCEPTED_TYPES = ['.pdf', '.docx', '.txt', '.md'];
const MAX_SIZE_MB = 10;

export default function UploadZone({ onUploadComplete, orgId = '00000000-0000-0000-0000-000000000001' }: UploadZoneProps) {
  const [state, setState] = useState<UploadState>('idle');
  const [isDragging, setIsDragging] = useState(false);
  const [progress, setProgress] = useState(0);
  const [errorMessage, setErrorMessage] = useState('');
  const [result, setResult] = useState<UploadResult | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const uploadFile = useCallback(async (file: File) => {
    // Client-side pre-validation
    const ext = '.' + file.name.split('.').pop()?.toLowerCase();
    if (!ACCEPTED_TYPES.includes(ext)) {
      setState('failed');
      setErrorMessage(`Unsupported file type: ${ext}. Accepted: ${ACCEPTED_TYPES.join(', ')}`);
      return;
    }
    if (file.size > MAX_SIZE_MB * 1024 * 1024) {
      setState('failed');
      setErrorMessage(`File too large. Maximum size is ${MAX_SIZE_MB}MB`);
      return;
    }
    if (file.size === 0) {
      setState('failed');
      setErrorMessage('File is empty');
      return;
    }

    setState('uploading');
    setProgress(0);
    setErrorMessage('');

    const formData = new FormData();
    formData.append('file', file);
    formData.append('org_id', orgId);

    try {
      // Simulate upload progress
      const progressInterval = setInterval(() => {
        setProgress(prev => Math.min(prev + 15, 90));
      }, 200);

      const res = await fetch('/api/documents/upload', {
        method: 'POST',
        body: formData,
      });

      clearInterval(progressInterval);
      setProgress(100);

      const data = await res.json();

      if (!res.ok || !data.success) {
        setState('failed');
        setErrorMessage(data.error?.message || 'Upload failed');
        return;
      }

      const uploadResult: UploadResult = data.data;
      setResult(uploadResult);
      setState(uploadResult.duplicate ? 'duplicate' : 'success');
      onUploadComplete?.(uploadResult);
    } catch (err) {
      setState('failed');
      setErrorMessage('Network error — please try again');
    }
  }, [orgId, onUploadComplete]);

  const handleDrop = useCallback((e: React.DragEvent) => {
    e.preventDefault();
    setIsDragging(false);
    const file = e.dataTransfer.files[0];
    if (file) uploadFile(file);
  }, [uploadFile]);

  const handleFileChange = useCallback((e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (file) uploadFile(file);
    e.target.value = '';
  }, [uploadFile]);

  const reset = () => {
    setState('idle');
    setProgress(0);
    setErrorMessage('');
    setResult(null);
  };

  return (
    <div className="upload-zone-wrapper">
      {state === 'idle' && (
        <div
          className={`upload-dropzone ${isDragging ? 'upload-dropzone--dragging' : ''}`}
          onDragOver={(e) => { e.preventDefault(); setIsDragging(true); }}
          onDragLeave={() => setIsDragging(false)}
          onDrop={handleDrop}
          onClick={() => fileInputRef.current?.click()}
          role="button"
          tabIndex={0}
          aria-label="Upload document — click or drag and drop"
          onKeyDown={(e) => e.key === 'Enter' && fileInputRef.current?.click()}
          id="upload-dropzone"
        >
          <input
            ref={fileInputRef}
            type="file"
            accept={ACCEPTED_TYPES.join(',')}
            onChange={handleFileChange}
            style={{ display: 'none' }}
            id="upload-file-input"
          />
          <div className="upload-dropzone__icon">
            <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.5">
              <path d="M21 15v4a2 2 0 01-2 2H5a2 2 0 01-2-2v-4M17 8l-5-5-5 5M12 3v12" strokeLinecap="round" strokeLinejoin="round"/>
            </svg>
          </div>
          <h3 className="upload-dropzone__title">
            {isDragging ? 'Drop to upload' : 'Upload Document'}
          </h3>
          <p className="upload-dropzone__subtitle">
            Drag & drop or <span className="upload-dropzone__link">browse files</span>
          </p>
          <p className="upload-dropzone__hint">
            Supports PDF, DOCX, TXT, MD · Max {MAX_SIZE_MB}MB
          </p>
        </div>
      )}

      {state === 'uploading' && (
        <div className="upload-state upload-state--uploading" id="upload-progress-state">
          <div className="upload-state__icon upload-state__icon--spin">
            <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
              <path d="M12 2v4M12 18v4M4.93 4.93l2.83 2.83M16.24 16.24l2.83 2.83M2 12h4M18 12h4M4.93 19.07l2.83-2.83M16.24 7.76l2.83-2.83" strokeLinecap="round"/>
            </svg>
          </div>
          <p className="upload-state__title">Uploading...</p>
          <div className="upload-progress-bar">
            <div className="upload-progress-bar__fill" style={{ width: `${progress}%` }} />
          </div>
          <p className="upload-state__subtitle">{progress}%</p>
        </div>
      )}

      {state === 'success' && result && (
        <div className="upload-state upload-state--success" id="upload-success-state">
          <div className="upload-state__icon">
            <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
              <path d="M22 11.08V12a10 10 0 11-5.93-9.14" strokeLinecap="round" strokeLinejoin="round"/>
              <path d="M22 4L12 14.01l-3-3" strokeLinecap="round" strokeLinejoin="round"/>
            </svg>
          </div>
          <p className="upload-state__title">Upload Complete!</p>
          <p className="upload-state__subtitle">{result.metadata.filename}</p>
          <div className="upload-result-grid">
            <div className="upload-result-item">
              <span className="upload-result-item__label">Words</span>
              <span className="upload-result-item__value">{result.metadata.word_count.toLocaleString()}</span>
            </div>
            <div className="upload-result-item">
              <span className="upload-result-item__label">Pages</span>
              <span className="upload-result-item__value">{result.metadata.page_count}</span>
            </div>
            <div className="upload-result-item">
              <span className="upload-result-item__label">Status</span>
              <span className="upload-result-item__value upload-result-item__value--badge">{result.status}</span>
            </div>
          </div>
          <button className="upload-btn upload-btn--secondary" onClick={reset} id="upload-again-btn">
            Upload Another
          </button>
        </div>
      )}

      {state === 'duplicate' && result && (
        <div className="upload-state upload-state--duplicate" id="upload-duplicate-state">
          <div className="upload-state__icon">
            <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
              <circle cx="12" cy="12" r="10"/>
              <path d="M12 8v4M12 16h.01" strokeLinecap="round"/>
            </svg>
          </div>
          <p className="upload-state__title">Duplicate Detected</p>
          <p className="upload-state__subtitle">
            This document already exists in your knowledge base.
          </p>
          <p className="upload-state__hash">
            SHA-256: <code>{result.metadata.content_hash.slice(0, 16)}…</code>
          </p>
          <button className="upload-btn upload-btn--secondary" onClick={reset} id="upload-new-btn">
            Upload Different File
          </button>
        </div>
      )}

      {state === 'failed' && (
        <div className="upload-state upload-state--failed" id="upload-failed-state">
          <div className="upload-state__icon">
            <svg width="40" height="40" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
              <circle cx="12" cy="12" r="10"/>
              <path d="M15 9l-6 6M9 9l6 6" strokeLinecap="round"/>
            </svg>
          </div>
          <p className="upload-state__title">Upload Failed</p>
          <p className="upload-state__subtitle">{errorMessage}</p>
          <button className="upload-btn upload-btn--primary" onClick={reset} id="upload-retry-btn">
            Try Again
          </button>
        </div>
      )}

      <style jsx>{`
        .upload-zone-wrapper { width: 100%; }
        
        .upload-dropzone {
          border: 2px dashed #334155;
          border-radius: 20px;
          padding: 48px 32px;
          text-align: center;
          cursor: pointer;
          transition: all 0.2s ease;
          background: rgba(15, 23, 42, 0.4);
        }
        .upload-dropzone:hover, .upload-dropzone--dragging {
          border-color: #6366f1;
          background: rgba(99, 102, 241, 0.08);
          transform: scale(1.01);
        }
        .upload-dropzone__icon { color: #6366f1; margin-bottom: 16px; }
        .upload-dropzone__title { font-size: 1.25rem; font-weight: 600; color: #f1f5f9; margin: 0 0 8px; }
        .upload-dropzone__subtitle { color: #94a3b8; margin: 0 0 8px; }
        .upload-dropzone__link { color: #6366f1; text-decoration: underline; }
        .upload-dropzone__hint { font-size: 0.8rem; color: #475569; margin: 0; }
        
        .upload-state {
          border-radius: 20px;
          padding: 48px 32px;
          text-align: center;
          border: 1px solid transparent;
        }
        .upload-state--uploading { border-color: #334155; background: rgba(15, 23, 42, 0.4); }
        .upload-state--success { border-color: #22c55e40; background: rgba(34, 197, 94, 0.06); }
        .upload-state--duplicate { border-color: #f59e0b40; background: rgba(245, 158, 11, 0.06); }
        .upload-state--failed { border-color: #ef444440; background: rgba(239, 68, 68, 0.06); }
        
        .upload-state__icon { margin-bottom: 16px; }
        .upload-state__icon--spin svg { animation: spin 1s linear infinite; }
        @keyframes spin { from { transform: rotate(0deg); } to { transform: rotate(360deg); } }
        .upload-state--uploading .upload-state__icon { color: #6366f1; }
        .upload-state--success .upload-state__icon { color: #22c55e; }
        .upload-state--duplicate .upload-state__icon { color: #f59e0b; }
        .upload-state--failed .upload-state__icon { color: #ef4444; }
        
        .upload-state__title { font-size: 1.2rem; font-weight: 600; color: #f1f5f9; margin: 0 0 8px; }
        .upload-state__subtitle { color: #94a3b8; margin: 0 0 16px; font-size: 0.9rem; }
        .upload-state__hash { font-size: 0.8rem; color: #64748b; margin: 0 0 20px; }
        .upload-state__hash code { color: #f59e0b; }
        
        .upload-progress-bar {
          width: 100%; max-width: 300px; margin: 12px auto;
          height: 6px; background: #1e293b; border-radius: 999px; overflow: hidden;
        }
        .upload-progress-bar__fill {
          height: 100%; background: linear-gradient(90deg, #6366f1, #8b5cf6);
          border-radius: 999px; transition: width 0.2s ease;
        }
        
        .upload-result-grid {
          display: flex; gap: 16px; justify-content: center; margin: 16px 0 24px;
        }
        .upload-result-item {
          background: rgba(255,255,255,0.04); border-radius: 12px;
          padding: 12px 16px; display: flex; flex-direction: column; gap: 4px;
        }
        .upload-result-item__label { font-size: 0.7rem; color: #64748b; text-transform: uppercase; letter-spacing: 0.08em; }
        .upload-result-item__value { font-size: 1rem; font-weight: 600; color: #f1f5f9; }
        .upload-result-item__value--badge {
          background: rgba(34, 197, 94, 0.15); color: #22c55e;
          border-radius: 6px; padding: 2px 8px; font-size: 0.75rem;
        }
        
        .upload-btn {
          border: none; border-radius: 12px; padding: 10px 24px;
          font-size: 0.9rem; font-weight: 500; cursor: pointer; transition: all 0.15s ease;
        }
        .upload-btn--primary { background: #6366f1; color: white; }
        .upload-btn--primary:hover { background: #4f46e5; transform: translateY(-1px); }
        .upload-btn--secondary { background: rgba(255,255,255,0.06); color: #94a3b8; border: 1px solid #334155; }
        .upload-btn--secondary:hover { background: rgba(255,255,255,0.1); color: #f1f5f9; }
      `}</style>
    </div>
  );
}
