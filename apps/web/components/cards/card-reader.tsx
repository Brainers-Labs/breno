'use client';

import { useEffect, useState } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { Check, Copy, Loader2, Volume2, VolumeX } from 'lucide-react';

export function CardReader({ docId }: { docId: string }) {
  const [text, setText] = useState('');
  const [state, setState] = useState<'loading' | 'error' | 'ready'>('loading');
  const [copied, setCopied] = useState(false);
  const [speaking, setSpeaking] = useState(false);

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

  useEffect(() => () => window.speechSynthesis?.cancel(), []);

  const copy = () => {
    navigator.clipboard.writeText(text).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    });
  };

  // Same browser-TTS approach and Settings-configured voice/rate as the
  // summary's "Listen" button (card-notebook.tsx) — this one reads the full
  // extracted text instead, for the longer-form content a captured
  // article/PDF/transcript actually is.
  const toggleListen = () => {
    if (speaking) {
      window.speechSynthesis.cancel();
      setSpeaking(false);
      return;
    }
    const utterance = new SpeechSynthesisUtterance(text);
    const voiceURI = localStorage.getItem('arvix-tts-voice');
    if (voiceURI) {
      const voice = window.speechSynthesis.getVoices().find(v => v.voiceURI === voiceURI);
      if (voice) utterance.voice = voice;
    }
    utterance.rate = Number(localStorage.getItem('arvix-tts-rate')) || 1;
    utterance.onend = () => setSpeaking(false);
    window.speechSynthesis.speak(utterance);
    setSpeaking(true);
  };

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
        <p className="text-xs max-w-xs">This item's source is still being processed, or extraction hasn't started.</p>
      </div>
    );
  }

  return (
    <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 overflow-hidden">
      <div className="flex items-center justify-end gap-3 px-4 py-2 border-b border-ink-075 dark:border-ink-700 h-8">
        <button
          onClick={toggleListen}
          className="flex items-center gap-1.5 text-xs font-semibold text-ink-700 dark:text-ink-150 hover:text-ink-1000 dark:hover:text-paper-0 transition"
        >
          {speaking ? <VolumeX size={13} /> : <Volume2 size={13} />} {speaking ? 'Stop' : 'Listen'}
        </button>
        <button
          onClick={copy}
          className="flex items-center gap-1.5 text-xs font-semibold text-ink-700 dark:text-ink-150 hover:text-ink-1000 dark:hover:text-paper-0 transition"
        >
          {copied ? <Check size={13} /> : <Copy size={13} />} {copied ? 'Copied' : 'Copy'}
        </button>
      </div>
      <div className="p-6">
        <div className="max-w-[70ch] space-y-3 text-sm leading-relaxed text-ink-700 dark:text-ink-150 [&_strong]:font-bold [&_strong]:text-ink-1000 dark:[&_strong]:text-paper-0">
          <ReactMarkdown
            remarkPlugins={[remarkGfm]}
            components={{
              h1: ({ children }) => <h1 className="text-xl font-bold text-ink-1000 dark:text-paper-0 mt-4 first:mt-0">{children}</h1>,
              h2: ({ children }) => <h2 className="text-lg font-bold text-ink-1000 dark:text-paper-0 mt-4 first:mt-0">{children}</h2>,
              h3: ({ children }) => <h3 className="text-base font-bold text-ink-1000 dark:text-paper-0 mt-3 first:mt-0">{children}</h3>,
              p: ({ children }) => <p className="whitespace-pre-line">{children}</p>,
              ul: ({ children }) => <ul className="list-disc pl-5 space-y-1">{children}</ul>,
              ol: ({ children }) => <ol className="list-decimal pl-5 space-y-1">{children}</ol>,
              a: ({ children, href }) => (
                <a href={href} target="_blank" rel="noopener noreferrer" className="underline underline-offset-2 hover:text-ink-1000 dark:hover:text-paper-0">
                  {children}
                </a>
              ),
              blockquote: ({ children }) => (
                <blockquote className="border-l-2 border-ink-150 dark:border-ink-700 pl-3 italic text-ink-500">{children}</blockquote>
              ),
              table: ({ children }) => (
                <div className="overflow-x-auto"><table className="w-full text-left border-collapse">{children}</table></div>
              ),
              th: ({ children }) => <th className="border-b border-ink-150 dark:border-ink-700 px-2 py-1.5 font-semibold text-ink-1000 dark:text-paper-0">{children}</th>,
              td: ({ children }) => <td className="border-b border-ink-075 dark:border-ink-700 px-2 py-1.5">{children}</td>,
            }}
          >
            {text}
          </ReactMarkdown>
        </div>
      </div>
    </div>
  );
}
export default CardReader;
