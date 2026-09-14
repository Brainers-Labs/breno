'use client';

import { useRef, useState, useCallback, useEffect } from 'react';
import { UploadCloud, Loader2, CheckCircle2, AlertTriangle, XCircle } from 'lucide-react';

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
}

const ACCEPTED_TYPES = ['.pdf', '.docx', '.txt', '.md', '.png', '.jpg', '.jpeg', '.webp'];
const MAX_SIZE_MB = 15;

export default function UploadZone({ onUploadComplete }: UploadZoneProps) {
  const [state, setState] = useState<UploadState>('idle');
  const [isDragging, setIsDragging] = useState(false);
  const [progress, setProgress] = useState(0);
  const [errorMessage, setErrorMessage] = useState('');
  const [result, setResult] = useState<UploadResult | null>(null);
  const [isImageUpload, setIsImageUpload] = useState(false);
  const fileInputRef = useRef<HTMLInputElement>(null);

  const uploadFile = useCallback(async (file: File) => {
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

    const isImg = file.type.startsWith('image/') || ['.png', '.jpg', '.jpeg', '.webp'].includes(ext);
    setIsImageUpload(isImg);
    setState('uploading');
    setProgress(0);
    setErrorMessage('');

    const formData = new FormData();
    formData.append('file', file);

    try {
      const progressInterval = setInterval(() => {
        setProgress(prev => Math.min(prev + 15, 90));
      }, 200);

      const res = await fetch('/api/documents/upload', { method: 'POST', body: formData });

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
    } catch {
      setState('failed');
      setErrorMessage('Network error — please try again');
    }
  }, [onUploadComplete]);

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

  // Global & dropzone clipboard paste listener (Ctrl+V / Cmd+V for screenshots)
  useEffect(() => {
    const handlePaste = (e: ClipboardEvent) => {
      if (!e.clipboardData) return;
      const items = e.clipboardData.items;
      for (let i = 0; i < items.length; i++) {
        if (items[i].type.startsWith('image/')) {
          const blob = items[i].getAsFile();
          if (blob) {
            const ext = items[i].type.split('/')[1] || 'png';
            const file = new File([blob], `screenshot-${Date.now()}.${ext}`, { type: items[i].type });
            uploadFile(file);
            break;
          }
        }
      }
    };
    window.addEventListener('paste', handlePaste);
    return () => window.removeEventListener('paste', handlePaste);
  }, [uploadFile]);

  const reset = () => {
    setState('idle');
    setProgress(0);
    setErrorMessage('');
    setResult(null);
    setIsImageUpload(false);
  };

  const panel = 'rounded-2xl p-12 text-center border flex flex-col items-center';
  const secondaryBtn = 'mt-2 px-5 py-2 rounded-xl text-sm font-medium border border-slate-200 dark:border-slate-700 text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 transition-colors';

  return (
    <div className="w-full">
      {state === 'idle' && (
        <div
          className={`rounded-2xl p-12 text-center cursor-pointer transition-all border-2 border-dashed flex flex-col items-center ${
            isDragging
              ? 'border-indigo-500 bg-indigo-500/5 scale-[1.01]'
              : 'border-slate-300 dark:border-slate-700 bg-slate-50 dark:bg-slate-900/40 hover:border-indigo-500 hover:bg-indigo-500/5'
          }`}
          onDragOver={(e) => { e.preventDefault(); setIsDragging(true); }}
          onDragLeave={() => setIsDragging(false)}
          onDrop={handleDrop}
          onClick={() => fileInputRef.current?.click()}
          role="button"
          tabIndex={0}
          aria-label="Upload document or screenshot — click, drag and drop, or paste"
          onKeyDown={(e) => e.key === 'Enter' && fileInputRef.current?.click()}
          id="upload-dropzone"
        >
          <input
            ref={fileInputRef}
            type="file"
            accept={ACCEPTED_TYPES.join(',')}
            onChange={handleFileChange}
            className="hidden"
            id="upload-file-input"
          />
          <UploadCloud size={44} className="text-indigo-500 mb-4" />
          <h3 className="text-lg font-semibold text-slate-800 dark:text-slate-200 mb-1">
            {isDragging ? 'Drop screenshot or file to upload' : 'Upload Document or Screenshot'}
          </h3>
          <p className="text-sm text-slate-500 dark:text-slate-400 mb-1">
            Drag &amp; drop, <span className="text-indigo-500 underline">browse</span>, or paste screenshot (<kbd className="px-1.5 py-0.5 text-xs bg-slate-200 dark:bg-slate-800 rounded font-mono">Cmd+V</kbd> / <kbd className="px-1.5 py-0.5 text-xs bg-slate-200 dark:bg-slate-800 rounded font-mono">Ctrl+V</kbd>)
          </p>
          <p className="text-xs text-slate-400 dark:text-slate-500">Supports PDF, DOCX, TXT, MD, PNG, JPG, WEBP · Max {MAX_SIZE_MB}MB</p>
        </div>
      )}

      {state === 'uploading' && (
        <div className={`${panel} border-slate-200 dark:border-slate-800 bg-slate-50 dark:bg-slate-900/40`} id="upload-progress-state">
          <Loader2 size={40} className="text-indigo-500 mb-4 animate-spin" />
          <p className="text-lg font-semibold text-slate-800 dark:text-slate-200 mb-1">
            {isImageUpload ? 'Extracting perception with Vision OCR…' : 'Uploading…'}
          </p>
          <p className="text-xs text-slate-500 mb-2">
            {isImageUpload ? 'Reading on-screen text, dates, tables, and commitments' : 'Validating content and hashing'}
          </p>
          <div className="w-full max-w-xs h-1.5 my-3 bg-slate-200 dark:bg-slate-800 rounded-full overflow-hidden">
            <div className="h-full rounded-full bg-gradient-to-r from-indigo-500 to-violet-500 transition-[width] duration-200" style={{ width: `${progress}%` }} />
          </div>
          <p className="text-sm text-slate-500 dark:text-slate-400">{progress}%</p>
        </div>
      )}

      {state === 'success' && result && (
        <div className={`${panel} border-emerald-500/30 bg-emerald-500/[0.06]`} id="upload-success-state">
          <CheckCircle2 size={40} className="text-emerald-500 mb-4" />
          <p className="text-lg font-semibold text-slate-800 dark:text-slate-200 mb-1">Upload Complete!</p>
          <p className="text-sm text-slate-500 dark:text-slate-400 mb-4">{result.metadata.filename}</p>
          <div className="flex gap-4 justify-center mb-5">
            {[
              ['Words', result.metadata.word_count.toLocaleString()],
              ['Pages', String(result.metadata.page_count)],
              ['Status', result.status],
            ].map(([label, value]) => (
              <div key={label} className="bg-slate-100 dark:bg-white/5 rounded-xl px-4 py-3 flex flex-col gap-1">
                <span className="text-[10px] uppercase tracking-wider text-slate-500">{label}</span>
                <span className="text-sm font-semibold text-slate-800 dark:text-slate-200">{value}</span>
              </div>
            ))}
          </div>
          <button className={secondaryBtn} onClick={reset} id="upload-again-btn">Upload Another</button>
        </div>
      )}

      {state === 'duplicate' && result && (
        <div className={`${panel} border-amber-500/30 bg-amber-500/[0.06]`} id="upload-duplicate-state">
          <AlertTriangle size={40} className="text-amber-500 mb-4" />
          <p className="text-lg font-semibold text-slate-800 dark:text-slate-200 mb-1">Duplicate Detected</p>
          <p className="text-sm text-slate-500 dark:text-slate-400 mb-2">This document already exists in your knowledge base.</p>
          <p className="text-xs text-slate-500 mb-4">SHA-256: <code className="text-amber-600 dark:text-amber-400">{result.metadata.content_hash.slice(0, 16)}…</code></p>
          <button className={secondaryBtn} onClick={reset} id="upload-new-btn">Upload Different File</button>
        </div>
      )}

      {state === 'failed' && (
        <div className={`${panel} border-red-500/30 bg-red-500/[0.06]`} id="upload-failed-state">
          <XCircle size={40} className="text-red-500 mb-4" />
          <p className="text-lg font-semibold text-slate-800 dark:text-slate-200 mb-1">Upload Failed</p>
          <p className="text-sm text-slate-500 dark:text-slate-400 mb-4">{errorMessage}</p>
          <button className="mt-2 px-5 py-2 rounded-xl text-sm font-medium bg-indigo-600 hover:bg-indigo-500 text-white transition-colors" onClick={reset} id="upload-retry-btn">Try Again</button>
        </div>
      )}
    </div>
  );
}
