'use client';

import { useEffect, useState } from 'react';
import { Loader2 } from 'lucide-react';

export function CardReader({ docId }: { docId: string }) {
  const [text, setText] = useState('');
  const [state, setState] = useState<'loading' | 'error' | 'ready'>('loading');

  useEffect(() => {
    let cancelled = false;
    fetch(`/api/documents/${docId}/text`)
      .then(r => r.json())
      .then(d => {
        if (cancelled) return;
        if (d.success === false) { setState('error'); return; }
        setText(d.data?.text || '');
        setState('ready');
      })
      .catch(() => { if (!cancelled) setState('error'); });
    return () => { cancelled = true; };
  }, [docId]);

  if (state === 'loading') {
    return (
      <div className="py-16 flex flex-col items-center gap-3 text-ink-500">
        <Loader2 size={24} className="animate-spin" />
        <p className="text-sm">Loading the source text…</p>
      </div>
    );
  }

  if (state === 'error' || !text) {
    return (
      <div className="py-16 flex flex-col items-center gap-2 text-center text-ink-500">
        <p className="text-sm font-semibold text-ink-1000 dark:text-paper-0">No text extracted yet</p>
        <p className="text-xs max-w-xs">This card's source is still being processed, or extraction hasn't started.</p>
      </div>
    );
  }

  return (
    <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 p-6">
      <div className="space-y-4 max-w-[70ch]">
        {text.split(/\n{2,}/).map((para, i) => (
          <p key={i} className="text-sm leading-relaxed text-ink-700 dark:text-ink-150 whitespace-pre-line">
            {para}
          </p>
        ))}
      </div>
    </div>
  );
}
export default CardReader;
