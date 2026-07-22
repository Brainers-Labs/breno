'use client';

import { useEffect, useRef, useState } from 'react';
import {
  BookOpen,
  ChevronDown,
  FileText,
  Globe,
  Link2,
  Loader2,
  Newspaper,
  PenLine,
  PlaySquare,
  Podcast,
  UploadCloud,
  Upload,
  X,
} from 'lucide-react';
import { useCreateBlockNote } from '@blocknote/react';
import { BlockNoteView } from '@blocknote/mantine';
import type { BlockNoteEditor } from '@blocknote/core';
import '@blocknote/mantine/style.css';
import { useTheme } from '@/components/providers/theme-provider';
import { lightTheme, darkTheme } from '@/components/cards/note-editor';

type ContentType = 'youtube' | 'podcast' | 'wikipedia' | 'pdf' | 'article' | null;
type Mode = 'url' | 'note' | 'bulk';
type Depth = 'concise' | 'detailed' | 'full-notes';

const DEPTH_OPTIONS: { value: Depth; label: string }[] = [
  { value: 'concise', label: 'Concise summary' },
  { value: 'detailed', label: 'Detailed summary' },
  { value: 'full-notes', label: 'Open reader' },
];

const EXAMPLES: { label: string; icon: typeof PlaySquare }[] = [
  { label: 'YouTube video', icon: PlaySquare },
  { label: 'Spotify podcast', icon: Podcast },
  { label: 'Apple Podcast', icon: Podcast },
  { label: 'News article', icon: Newspaper },
  { label: 'PDF', icon: FileText },
];

function detectType(url: string): ContentType {
  if (!url.trim()) return null;
  try {
    const u = new URL(url);
    const host = u.hostname.replace(/^www\./, '');
    if (/youtube\.com|youtu\.be/.test(host)) return 'youtube';
    if (/open\.spotify\.com|podcasts\.apple\.com/.test(host)) return 'podcast';
    if (/wikipedia\.org/.test(host)) return 'wikipedia';
    if (/arxiv\.org/.test(host) || u.pathname.toLowerCase().endsWith('.pdf')) return 'pdf';
    return 'article';
  } catch {
    return null;
  }
}

const TYPE_HINT: Record<Exclude<ContentType, null>, string> = {
  youtube: 'Looks like a YouTube video.',
  podcast: 'Looks like a podcast episode.',
  wikipedia: 'Looks like a Wikipedia article.',
  pdf: 'Looks like a PDF.',
  article: 'Looks like a web article.',
};

// Notifies the Cards grid (and anything else listening) that a new capture
// was queued, so it can refetch without polling.
function notifyCardsChanged() {
  window.dispatchEvent(new Event('cards-changed'));
}

function defaultDepth(): Depth {
  if (typeof window === 'undefined') return 'detailed';
  const stored = localStorage.getItem('arvix-default-depth') as Depth | null;
  return stored || 'detailed';
}

export function AddContentModal() {
  const [open, setOpen] = useState(false);
  const [mode, setMode] = useState<Mode>('url');
  const [url, setUrl] = useState('');
  const [depth, setDepth] = useState<Depth>(defaultDepth);
  const [depthMenuOpen, setDepthMenuOpen] = useState(false);
  const [dragOver, setDragOver] = useState(false);
  const [noteTitle, setNoteTitle] = useState('');
  const [noteHasContent, setNoteHasContent] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [message, setMessage] = useState<{ type: 'success' | 'error'; text: string } | null>(null);

  const urlInputRef = useRef<HTMLInputElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const bulkInputRef = useRef<HTMLInputElement>(null);
  const depthMenuRef = useRef<HTMLDivElement>(null);
  const noteEditorRef = useRef<BlockNoteEditor | null>(null);

  const reset = () => {
    setMode('url');
    setUrl('');
    setDepth(defaultDepth());
    setNoteTitle('');
    setNoteHasContent(false);
    // NoteComposer unmounts with the modal (JSX-conditional on mode/open), so
    // the next note starts from a fresh editor — nothing to clear here.
    setMessage(null);
  };

  const close = () => {
    setOpen(false);
    reset();
  };

  useEffect(() => {
    const openWith = (type?: string) => {
      setOpen(true);
      setMessage(null);
      if (type === 'note') {
        setMode('note');
      } else if (type === 'wikipedia') {
        setMode('url');
        setUrl('https://en.wikipedia.org/wiki/');
      } else if (type === 'pdf') {
        setMode('url');
        setTimeout(() => fileInputRef.current?.click(), 50);
      } else {
        setMode('url');
      }
      setTimeout(() => urlInputRef.current?.focus(), 50);
    };

    const onCustomEvent = (e: Event) => {
      const detail = (e as CustomEvent<{ type?: string }>).detail;
      openWith(detail?.type);
    };
    // Personal accounts bind Ctrl+K to this modal directly (the org command
    // palette keeps Ctrl+K for itself — see command-palette.tsx).
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        openWith();
      }
      if (e.key === 'Escape') close();
    };

    window.addEventListener('open-add-content', onCustomEvent);
    window.addEventListener('keydown', onKeyDown);
    return () => {
      window.removeEventListener('open-add-content', onCustomEvent);
      window.removeEventListener('keydown', onKeyDown);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (depthMenuRef.current && !depthMenuRef.current.contains(e.target as Node)) setDepthMenuOpen(false);
    };
    document.addEventListener('mousedown', onClick);
    return () => document.removeEventListener('mousedown', onClick);
  }, []);

  if (!open) return null;

  const type = detectType(url);

  const submitUrl = async () => {
    if (!url.trim()) return;
    setSubmitting(true);
    setMessage(null);
    try {
      const res = await fetch('/api/documents/capture', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url: url.trim(), depth }),
      });
      const data = await res.json();
      // The backend wraps a successful response as {success, data: {status, ...}}
      // — checking the top-level `data.status` (always undefined) instead of
      // `data.data.status` made every successful capture look like a failure
      // here, even though the backend had already queued it.
      if (res.ok && data.data?.status) {
        notifyCardsChanged();
        close();
      } else {
        setMessage({ type: 'error', text: data.error?.message || data.message || 'Failed to queue capture.' });
      }
    } catch {
      setMessage({ type: 'error', text: 'Connection error. Try again.' });
    } finally {
      setSubmitting(false);
    }
  };

  const submitFile = async (file: File) => {
    setSubmitting(true);
    setMessage(null);
    try {
      const form = new FormData();
      form.append('file', file);
      const res = await fetch('/api/documents/upload', { method: 'POST', body: form });
      const data = await res.json();
      if (res.ok && data.success !== false) {
        notifyCardsChanged();
        close();
      } else {
        setMessage({ type: 'error', text: data.error?.message || 'Upload failed.' });
      }
    } catch {
      setMessage({ type: 'error', text: 'Connection error. Try again.' });
    } finally {
      setSubmitting(false);
    }
  };

  const submitNote = async () => {
    const editor = noteEditorRef.current;
    const noteBody = editor ? editor.blocksToMarkdownLossy(editor.document).trim() : '';
    const title = noteTitle.trim() || 'Untitled note';
    if (!noteBody && !noteTitle.trim()) return;
    const blob = new Blob([`# ${title}\n\n${noteBody}`], { type: 'text/markdown' });
    await submitFile(new File([blob], `${title}.md`, { type: 'text/markdown' }));
  };

  // Bulk import routes by what was picked: a browser-bookmarks HTML file
  // becomes a batch of URL captures; markdown files (or a zip of them — an
  // Obsidian/Notion export) upload as documents directly.
  const submitBulk = async (files: FileList) => {
    setSubmitting(true);
    setMessage(null);
    try {
      const list = Array.from(files);
      const html = list.find(f => /\.html?$/i.test(f.name));
      if (html) {
        const text = await html.text();
        const matches = [...text.matchAll(/<A\s+[^>]*HREF="([^"]+)"[^>]*>/gi)];
        const urls = matches.map(m => m[1]);
        if (urls.length === 0) {
          setMessage({ type: 'error', text: 'No links found in that file.' });
          return;
        }
        const res = await fetch('/api/documents/capture/bulk', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ urls, depth }),
        });
        const data = await res.json();
        if (res.ok) {
          notifyCardsChanged();
          setMessage({ type: 'success', text: `Queued ${data.data?.queued ?? urls.length} link(s).` });
          setTimeout(close, 1200);
        } else {
          setMessage({ type: 'error', text: data.error?.message || 'Bulk import failed.' });
        }
        return;
      }

      const form = new FormData();
      for (const f of list) form.append('files', f);
      const res = await fetch('/api/documents/upload/bulk', { method: 'POST', body: form });
      const data = await res.json();
      if (res.ok && (data.data?.queued ?? 0) > 0) {
        notifyCardsChanged();
        const rejected = data.data?.rejected ?? 0;
        setMessage({
          type: 'success',
          text: rejected > 0
            ? `Imported ${data.data.queued} note(s) — ${rejected} skipped.`
            : `Imported ${data.data.queued} note(s).`,
        });
        setTimeout(close, 1200);
      } else {
        const firstError = data.data?.results?.find((r: { error?: string }) => r.error)?.error;
        setMessage({ type: 'error', text: firstError || data.error?.message || 'Bulk import failed.' });
      }
    } catch {
      setMessage({ type: 'error', text: 'Could not read those files.' });
    } finally {
      setSubmitting(false);
    }
  };

  const handleCreate = () => {
    if (mode === 'note') return submitNote();
    return submitUrl();
  };

  return (
    <div className="fixed inset-0 z-modal bg-ink-1000/40 backdrop-blur-sm flex items-start justify-center pt-20 px-4" onClick={close}>
      <div
        className="w-full max-w-xl bg-paper-0 dark:bg-ink-900 border border-ink-150 dark:border-ink-700 rounded-2xl shadow-2xl overflow-hidden"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between px-6 pt-5 pb-3">
          <h2 className="text-xl font-bold text-ink-1000 dark:text-paper-0">Add Content</h2>
          <button onClick={close} aria-label="Close" className="h-8 w-8 flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition">
            <X size={16} />
          </button>
        </div>

        {mode !== 'note' ? (
          <div className="px-6">
            <p className="text-sm text-ink-500 mb-3">Paste a link or upload a file. We&rsquo;ll summarise it, organise it, and make it chat-ready.</p>

            <div className={`flex items-center gap-2.5 rounded-xl border px-3.5 py-2.5 transition ${
              url ? 'border-violet/50' : 'border-ink-150 dark:border-ink-700'
            }`}>
              {type === 'youtube' && <PlaySquare size={16} className="text-ink-500 shrink-0" />}
              {type === 'podcast' && <Podcast size={16} className="text-ink-500 shrink-0" />}
              {type === 'wikipedia' && <BookOpen size={16} className="text-ink-500 shrink-0" />}
              {type === 'pdf' && <FileText size={16} className="text-ink-500 shrink-0" />}
              {(type === 'article' || !type) && <Globe size={16} className="text-ink-500 shrink-0" />}
              <input
                ref={urlInputRef}
                type="text"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                onKeyDown={(e) => { if (e.key === 'Enter') { e.preventDefault(); submitUrl(); } }}
                placeholder="Paste a URL — article, video, podcast, PDF…"
                className="flex-1 bg-transparent text-sm outline-none text-ink-1000 dark:text-paper-0 placeholder:text-ink-500"
              />
              {url && (
                <button onClick={() => setUrl('')} aria-label="Clear" className="text-ink-500 hover:text-ink-1000 dark:hover:text-paper-0 transition">
                  <X size={14} />
                </button>
              )}
            </div>
            {type && (
              <div className="mt-2 rounded-lg bg-ink-075 dark:bg-ink-700/60 px-3.5 py-2 text-xs text-ink-700 dark:text-ink-150">
                {TYPE_HINT[type]} Press <kbd className="px-1 py-0.5 rounded bg-paper-0 dark:bg-ink-900 border border-ink-150 dark:border-ink-700">↵</kbd> to add it.
              </div>
            )}

            <p className="mt-4 text-[10px] font-bold uppercase tracking-wider text-ink-500">Examples</p>
            <div className="mt-2 flex flex-wrap gap-x-5 gap-y-2">
              {EXAMPLES.map(({ label, icon: Icon }) => (
                <span key={label} className="inline-flex items-center gap-1.5 text-xs text-ink-500">
                  <Icon size={13} /> {label}
                </span>
              ))}
            </div>

            <div
              onDragOver={(e) => { e.preventDefault(); setDragOver(true); }}
              onDragLeave={() => setDragOver(false)}
              onDrop={(e) => {
                e.preventDefault();
                setDragOver(false);
                const f = e.dataTransfer.files?.[0];
                if (f) submitFile(f);
              }}
              onClick={() => fileInputRef.current?.click()}
              className={`mt-4 rounded-xl border-2 border-dashed px-4 py-7 flex flex-col items-center gap-2 text-center cursor-pointer transition ${
                dragOver ? 'border-violet bg-violet/5' : 'border-ink-150 dark:border-ink-700 hover:border-ink-500'
              }`}
            >
              <UploadCloud size={22} className="text-ink-500" />
              <p className="text-sm text-ink-700 dark:text-ink-150">
                Drop a file here, or <span className="font-semibold underline">browse</span>
              </p>
              {dragOver && (
                <div className="flex items-center gap-2 mt-1">
                  {['PDF', 'TXT', 'MD'].map(ext => (
                    <span key={ext} className="px-2 py-0.5 rounded-md bg-paper-0 dark:bg-ink-900 border border-ink-150 dark:border-ink-700 text-[10px] font-bold text-ink-700 dark:text-ink-150">{ext}</span>
                  ))}
                  <span className="text-[10px] font-bold text-ink-500">Bulk upload</span>
                </div>
              )}
              <input
                ref={fileInputRef}
                type="file"
                accept=".pdf,.txt,.md,.docx"
                className="hidden"
                onChange={(e) => { const f = e.target.files?.[0]; if (f) submitFile(f); }}
              />
            </div>
          </div>
        ) : (
          <div className="px-6 space-y-3">
            <input
              type="text"
              value={noteTitle}
              onChange={(e) => setNoteTitle(e.target.value)}
              placeholder="Note title"
              className="w-full bg-transparent text-base font-semibold outline-none text-ink-1000 dark:text-paper-0 placeholder:text-ink-500 border-b border-ink-150 dark:border-ink-700 pb-2"
            />
            <NoteComposer
              onReady={(editor) => { noteEditorRef.current = editor; }}
              onContentChange={setNoteHasContent}
            />
          </div>
        )}

        {message && (
          <div className={`mx-6 mt-3 px-3.5 py-2 rounded-lg text-xs font-medium ${
            message.type === 'success' ? 'bg-success/10 text-success' : 'bg-error/10 text-error'
          }`}>
            {message.text}
          </div>
        )}

        <input
          ref={bulkInputRef}
          type="file"
          accept=".html,.htm,.md,.markdown,.txt,.zip"
          multiple
          className="hidden"
          onChange={(e) => { const fs = e.target.files; if (fs && fs.length > 0) submitBulk(fs); e.target.value = ''; }}
        />

        <div className="mt-4 flex items-center justify-between gap-3 border-t border-ink-075 dark:border-ink-700 px-6 py-3.5">
          <div className="flex items-center gap-1">
            <button
              onClick={() => setMode('note')}
              className={`flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-semibold transition ${
                mode === 'note' ? 'bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0' : 'text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700'
              }`}
            >
              <PenLine size={13} /> Note
            </button>
            <button
              onClick={() => { setMode('url'); setUrl('https://en.wikipedia.org/wiki/'); setTimeout(() => urlInputRef.current?.focus(), 30); }}
              className="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-semibold text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
            >
              <BookOpen size={13} /> Wiki
            </button>
            <button
              onClick={() => bulkInputRef.current?.click()}
              className="flex items-center gap-1.5 px-2.5 py-1.5 rounded-lg text-xs font-semibold text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
            >
              <Upload size={13} /> Bulk import
            </button>
          </div>

          <div className="flex items-center gap-2">
            <div className="relative" ref={depthMenuRef}>
              <button
                onClick={() => setDepthMenuOpen(v => !v)}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg border border-ink-150 dark:border-ink-700 text-xs font-semibold text-ink-700 dark:text-ink-150"
              >
                {DEPTH_OPTIONS.find(d => d.value === depth)?.label} <ChevronDown size={12} />
              </button>
              {depthMenuOpen && (
                <div className="absolute right-0 bottom-9 w-40 bg-paper-0 dark:bg-ink-900 border border-ink-150 dark:border-ink-700 rounded-lg shadow-lg py-1 z-modal">
                  {DEPTH_OPTIONS.map(opt => (
                    <button
                      key={opt.value}
                      onClick={() => { setDepth(opt.value); setDepthMenuOpen(false); }}
                      className={`w-full text-left px-3 py-1.5 text-xs font-medium hover:bg-ink-075 dark:hover:bg-ink-700 transition ${
                        depth === opt.value ? 'text-ink-1000 dark:text-paper-0' : 'text-ink-500'
                      }`}
                    >
                      {opt.label}
                    </button>
                  ))}
                </div>
              )}
            </div>
            <button
              onClick={handleCreate}
              disabled={submitting || (mode === 'url' ? !url.trim() : !noteHasContent && !noteTitle.trim())}
              className="flex items-center gap-1.5 px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-bold disabled:opacity-40 hover:opacity-90 transition"
            >
              {submitting ? <Loader2 size={14} className="animate-spin" /> : <Link2 size={14} />} Create
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}
// NoteComposer hosts the block editor for a NEW note. It has no docId yet —
// there's nothing to autosave to — so it just hands the live editor instance
// up to the parent via onReady, which reads its content at submit time and
// funnels it through the existing markdown-blob upload path.
function NoteComposer({
  onReady,
  onContentChange,
}: {
  onReady: (editor: BlockNoteEditor) => void;
  onContentChange: (hasContent: boolean) => void;
}) {
  const { theme } = useTheme();
  const editor = useCreateBlockNote();

  useEffect(() => {
    onReady(editor);
    const unsubscribe = editor.onChange(() => {
      onContentChange(editor.blocksToMarkdownLossy(editor.document).trim().length > 0);
    });
    return unsubscribe;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [editor]);

  return (
    <div className="min-h-[180px] text-sm">
      <BlockNoteView editor={editor} theme={theme === 'dark' ? darkTheme : lightTheme} />
    </div>
  );
}

export default AddContentModal;
