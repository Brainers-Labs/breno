'use client';

import { useEffect, useState } from 'react';
import { useParams } from 'next/navigation';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { Loader2, FileText } from 'lucide-react';
import { LogoMark } from '@/components/brand/Logo';

interface SharedDocument {
  title: string;
  tags: string[];
  created_at: string;
  text: string;
}

// Public, unauthenticated "Share" page for a library item — no dashboard
// chrome. The share token is the entire access control (see migration 058);
// anyone with the link can read it.
export default function SharedLibraryItemPage() {
  const params = useParams<{ token: string }>();
  const token = params?.token as string;

  const [doc, setDoc] = useState<SharedDocument | null>(null);
  const [state, setState] = useState<'loading' | 'error' | 'ready'>('loading');

  useEffect(() => {
    if (!token) return;
    fetch(`/api/library/shared/${token}`)
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setState('error');
          return;
        }
        setDoc(d.data);
        setState('ready');
      })
      .catch(() => setState('error'));
  }, [token]);

  return (
    <div className="min-h-screen bg-canvas flex flex-col items-center px-4 py-10">
      <div className="mb-8">
        <LogoMark size={30} />
      </div>

      <div className="w-full max-w-2xl">
        {state === 'loading' && (
          <div className="py-16 flex flex-col items-center gap-3 text-secondary">
            <Loader2 size={24} className="animate-spin" />
            <p className="text-sm">Loading…</p>
          </div>
        )}

        {state === 'error' && (
          <div className="py-16 flex flex-col items-center gap-2 text-center text-secondary">
            <p className="text-sm font-semibold text-primary">This link isn&rsquo;t available</p>
            <p className="text-xs max-w-xs">It may have been revoked, or the item it was made from no longer exists.</p>
          </div>
        )}

        {state === 'ready' && doc && (
          <div className="rounded-xl border border-hairline bg-surface overflow-hidden">
            <div className="px-6 py-5 border-b border-hairline space-y-2">
              <div className="flex items-center gap-2 text-xs font-semibold text-secondary">
                <FileText size={13} /> Someone shared this with you
              </div>
              <h1 className="text-xl font-bold text-primary">{doc.title}</h1>
              {doc.tags.length > 0 && (
                <div className="flex flex-wrap gap-1.5">
                  {doc.tags.map(tag => (
                    <span key={tag} className="px-2 py-0.5 rounded-md border border-hairline text-[11px] font-semibold text-primary">
                      {tag}
                    </span>
                  ))}
                </div>
              )}
            </div>
            <div className="p-6">
              <div className="max-w-[70ch] space-y-3 text-sm leading-relaxed text-primary">
                {doc.text ? (
                  <ReactMarkdown remarkPlugins={[remarkGfm]}>{doc.text}</ReactMarkdown>
                ) : (
                  <p className="text-secondary">No content extracted yet.</p>
                )}
              </div>
            </div>
          </div>
        )}
      </div>
    </div>
  );
}
