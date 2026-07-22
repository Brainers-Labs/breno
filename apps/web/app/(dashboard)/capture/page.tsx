'use client';

import { useState, useCallback } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Globe, Plus, AlertCircle, CheckCircle2, Loader2, Upload } from 'lucide-react';

interface ParsedBookmark {
  url: string;
  title: string;
  status: 'pending' | 'queued' | 'error';
  errorMsg?: string;
}

export default function CapturePage() {
  const [urlInput, setUrlInput] = useState('');
  const [tagsInput, setTagsInput] = useState('');
  const [depth, setDepth] = useState('detailed');
  const [loading, setLoading] = useState(false);
  const [message, setMessage] = useState<{ type: 'success' | 'error'; text: string } | null>(null);

  // Bulk parser state
  const [parsedLinks, setParsedLinks] = useState<ParsedBookmark[]>([]);
  const [isProcessingBulk, setIsProcessingBulk] = useState(false);
  const [progress, setProgress] = useState(0);

  const handleCapture = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!urlInput.trim()) return;

    setLoading(true);
    setMessage(null);

    const tags = tagsInput.split(',').map(t => t.trim()).filter(Boolean);

    try {
      const res = await fetch('/api/documents/capture', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ url: urlInput, depth, tags }),
      });

      const data = await res.json();
      // The backend wraps a successful response as {success, data: {status,
      // document_id, ...}} — checking the top-level `data.status` (always
      // undefined) instead of `data.data.status` made every successful
      // capture look like a failure here, even though it had already queued.
      if (res.ok && data.data?.status) {
        setMessage({ type: 'success', text: `Successfully queued capture! Document ID: ${data.data.document_id}` });
        setUrlInput('');
        setTagsInput('');
      } else {
        const errMsg = data.error?.message || data.message || 'Failed to queue capture';
        setMessage({ type: 'error', text: errMsg });
      }
    } catch {
      setMessage({ type: 'error', text: 'Connection error. Make sure the backend server is running.' });
    } finally {
      setLoading(false);
    }
  };

  const handleBookmarkUpload = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;

    const reader = new FileReader();
    reader.onload = (event) => {
      const text = event.target?.result as string;
      // Regex to extract anchor tags with href from Netscape bookmarks HTML
      const matches = [...text.matchAll(/<A\s+[^>]*HREF="([^"]+)"[^>]*>(.*?)<\/A>/gi)];
      const bookmarks: ParsedBookmark[] = matches.map(m => ({
        url: m[1],
        title: m[2] || m[1],
        status: 'pending'
      }));

      setParsedLinks(bookmarks);
      setMessage({ type: 'success', text: `Loaded ${bookmarks.length} links from bookmarks file.` });
    };
    reader.readAsText(file);
  };

  // The whole batch goes in one request. Sending one request per bookmark hit
  // the endpoint rate limit (20/min) long before the plan cap, so most of a
  // bookmarks file came back 429 and was marked as a permanent error.
  const processBulkCaptures = async () => {
    if (parsedLinks.length === 0 || isProcessingBulk) return;

    setIsProcessingBulk(true);
    setProgress(0);
    setMessage(null);

    const linksCopy = parsedLinks.map(l => ({ ...l, status: 'pending' as const }));
    setParsedLinks(linksCopy);

    try {
      const res = await fetch('/api/documents/capture/bulk', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ urls: linksCopy.map(l => l.url), depth }),
      });
      const data = await res.json();

      if (!res.ok) {
        setMessage({ type: 'error', text: data.error?.message || 'Bulk import failed.' });
        setParsedLinks(linksCopy.map(l => ({ ...l, status: 'error' as const, errorMsg: 'Import failed' })));
        return;
      }

      const byURL = new Map<string, { status: string; error?: string; code?: string }>(
        (data.data?.results ?? []).map((r: { url: string; status: string; error?: string; code?: string }) => [r.url, r])
      );
      const updated = linksCopy.map(l => {
        const r = byURL.get(l.url);
        return r && r.status === 'queued'
          ? { ...l, status: 'queued' as const }
          : { ...l, status: 'error' as const, errorMsg: r?.error || 'Not queued' };
      });
      setParsedLinks(updated);
      setProgress(100);

      const queued = data.data?.queued ?? 0;
      const rejected = data.data?.rejected ?? 0;
      // A plan cap reached part-way through is the expected outcome on Free, so
      // it is reported plainly with its own message rather than as a failure.
      const planLimited = (data.data?.results ?? []).find(
        (r: { code?: string }) => r.code === 'PLAN_LIMIT'
      );
      // The API already supplies the plan-limit copy, upgrade path included;
      // this only says how much of the file it applied to.
      setMessage(
        planLimited
          ? { type: 'error', text: `Queued ${queued} of ${linksCopy.length}. ${planLimited.error}` }
          : { type: 'success', text: `Queued ${queued} link${queued === 1 ? '' : 's'}${rejected ? `, ${rejected} skipped` : ''}.` }
      );
    } catch {
      setMessage({ type: 'error', text: 'Network request failed.' });
      setParsedLinks(linksCopy.map(l => ({ ...l, status: 'error' as const, errorMsg: 'Network request failed' })));
    } finally {
      setIsProcessingBulk(false);
    }
  };

  return (
    <DashboardLayout title="Capture">
      <div className="max-w-4xl mx-auto space-y-8 py-4">
        {/* Title Section */}
        <div>
          <h1 className="text-2xl font-semibold tracking-tight text-neutral-900 dark:text-neutral-100">
            sirmX Content Capture
          </h1>
          <p className="text-sm text-neutral-500 dark:text-neutral-400 mt-1">
            Capture, transcribe, and ingest articles, Wikipedia articles, YouTube videos, and podcasts.
          </p>
        </div>

        {/* Status Toast */}
        {message && (
          <div className={`p-4 rounded-md border flex items-start gap-3 ${
            message.type === 'success' 
              ? 'bg-neutral-50 border-neutral-200 text-neutral-900 dark:bg-neutral-900 dark:border-neutral-800 dark:text-neutral-100'
              : 'bg-red-50 border-red-200 text-red-800 dark:bg-red-950/20 dark:border-red-900/50 dark:text-red-400'
          }`}>
            {message.type === 'success' ? <CheckCircle2 className="h-5 w-5 shrink-0" /> : <AlertCircle className="h-5 w-5 shrink-0" />}
            <span className="text-sm font-medium">{message.text}</span>
          </div>
        )}

        {/* Capture Form */}
        <Card className="border border-neutral-200 dark:border-neutral-800 shadow-none rounded-lg overflow-hidden bg-white dark:bg-neutral-950">
          <CardHeader className="border-b border-neutral-200 dark:border-neutral-800">
            <CardTitle className="text-lg font-medium text-neutral-900 dark:text-neutral-100">Capture Single URL</CardTitle>
            <CardDescription className="text-neutral-500 dark:text-neutral-400">
              Provide any URL to fetch text or media. Audio content will be automatically transcribed.
            </CardDescription>
          </CardHeader>
          <CardContent className="pt-6">
            <form onSubmit={handleCapture} className="space-y-4">
              <div className="flex flex-col gap-2">
                <label className="text-xs font-semibold uppercase tracking-wider text-neutral-500 dark:text-neutral-400">URL</label>
                <div className="flex gap-2">
                  <div className="relative flex-grow">
                    <input
                      type="url"
                      placeholder="https://en.wikipedia.org/wiki/Artificial_intelligence"
                      value={urlInput}
                      onChange={(e) => setUrlInput(e.target.value)}
                      className="w-full bg-neutral-50 dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-md px-4 py-2 text-sm focus:outline-none focus:ring-1 focus:ring-neutral-900 dark:focus:ring-neutral-100 text-neutral-900 dark:text-neutral-100"
                      disabled={loading}
                    />
                  </div>
                  <Button type="submit" disabled={loading || !urlInput.trim()} variant="primary" className="h-10">
                    {loading ? <Loader2 className="h-4 w-4 animate-spin" /> : <Plus className="h-4 w-4" />}
                    <span>Capture</span>
                  </Button>
                </div>
              </div>

              {/* Depth Selector */}
              <div className="flex flex-col gap-2">
                <label className="text-xs font-semibold uppercase tracking-wider text-neutral-500 dark:text-neutral-400">Summary Depth</label>
                <div className="flex gap-4">
                  {['concise', 'detailed', 'full-notes'].map(opt => (
                    <label key={opt} className="inline-flex items-center gap-2 text-sm text-neutral-700 dark:text-neutral-300 cursor-pointer">
                      <input
                        type="radio"
                        name="depth"
                        value={opt}
                        checked={depth === opt}
                        onChange={() => setDepth(opt)}
                        className="accent-neutral-900 dark:accent-neutral-100"
                      />
                      <span className="capitalize">{opt.replace('-', ' ')}</span>
                    </label>
                  ))}
                </div>
              </div>

              {/* Tags */}
              <div className="flex flex-col gap-2">
                <label className="text-xs font-semibold uppercase tracking-wider text-neutral-500 dark:text-neutral-400">Tags (optional)</label>
                <input
                  type="text"
                  placeholder="health, sedentary lifestyle"
                  value={tagsInput}
                  onChange={(e) => setTagsInput(e.target.value)}
                  className="w-full bg-neutral-50 dark:bg-neutral-900 border border-neutral-200 dark:border-neutral-800 rounded-md px-4 py-2 text-sm focus:outline-none focus:ring-1 focus:ring-neutral-900 dark:focus:ring-neutral-100 text-neutral-900 dark:text-neutral-100"
                  disabled={loading}
                />
                <span className="text-xs text-neutral-400">Comma-separated. Shows up as chips on the card.</span>
              </div>
            </form>
          </CardContent>
        </Card>

        {/* Bulk Bookmarks Import */}
        <Card className="border border-neutral-200 dark:border-neutral-800 shadow-none rounded-lg overflow-hidden bg-white dark:bg-neutral-950">
          <CardHeader className="border-b border-neutral-200 dark:border-neutral-800">
            <CardTitle className="text-lg font-medium text-neutral-900 dark:text-neutral-100">Bulk Bookmark Import</CardTitle>
            <CardDescription className="text-neutral-500 dark:text-neutral-400">
              Upload a standard Netscape HTML bookmarks file. Links will be queued with progressive rate limiting.
            </CardDescription>
          </CardHeader>
          <CardContent className="pt-6 space-y-6">
            <div className="flex items-center justify-center border-2 border-dashed border-neutral-200 dark:border-neutral-800 rounded-lg p-6 hover:bg-neutral-50 dark:hover:bg-neutral-900 transition-colors relative cursor-pointer">
              <input
                type="file"
                accept=".html"
                onChange={handleBookmarkUpload}
                className="absolute inset-0 opacity-0 cursor-pointer"
                disabled={isProcessingBulk}
              />
              <div className="flex flex-col items-center gap-2 text-center">
                <Upload className="h-8 w-8 text-neutral-400" />
                <span className="text-sm font-medium text-neutral-900 dark:text-neutral-100">Upload bookmarks.html</span>
                <span className="text-xs text-neutral-500 dark:text-neutral-400">Drag & drop or click to choose file</span>
              </div>
            </div>

            {parsedLinks.length > 0 && (
              <div className="space-y-4 pt-4 border-t border-neutral-200 dark:border-neutral-800">
                <div className="flex items-center justify-between">
                  <span className="text-sm font-semibold text-neutral-900 dark:text-neutral-100">{parsedLinks.length} URLs Loaded</span>
                  <Button onClick={processBulkCaptures} disabled={isProcessingBulk} variant="primary">
                    {isProcessingBulk ? <Loader2 className="h-4 w-4 animate-spin mr-2" /> : null}
                    Start Bulk Capture
                  </Button>
                </div>

                {isProcessingBulk && (
                  <div className="space-y-2">
                    <div className="flex justify-between text-xs font-semibold text-neutral-500 dark:text-neutral-400">
                      <span>Progress</span>
                      <span>{progress}%</span>
                    </div>
                    <div className="w-full bg-neutral-100 dark:bg-neutral-900 h-2 rounded-full overflow-hidden">
                      <div className="bg-neutral-900 dark:bg-neutral-100 h-full transition-all duration-300" style={{ width: `${progress}%` }}></div>
                    </div>
                  </div>
                )}

                {/* Scrolled list of items */}
                <div className="max-h-60 overflow-y-auto border border-neutral-200 dark:border-neutral-800 rounded-md divide-y divide-neutral-200 dark:divide-neutral-800">
                  {parsedLinks.map((item, idx) => (
                    <div key={idx} className="flex items-center justify-between p-3 text-xs bg-neutral-50 dark:bg-neutral-950">
                      <div className="flex flex-col max-w-[80%]">
                        <span className="font-semibold truncate text-neutral-900 dark:text-neutral-100">{item.title}</span>
                        <span className="text-neutral-500 dark:text-neutral-400 truncate">{item.url}</span>
                      </div>
                      <div>
                        {item.status === 'pending' && <span className="text-neutral-400">Pending</span>}
                        {item.status === 'queued' && <span className="text-neutral-900 dark:text-neutral-100 font-semibold">Queued</span>}
                        {item.status === 'error' && (
                          <span className="text-red-500 font-medium" title={item.errorMsg}>
                            Error
                          </span>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </CardContent>
        </Card>
      </div>
    </DashboardLayout>
  );
}
