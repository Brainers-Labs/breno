'use client';

import { useCallback, useEffect, useState } from 'react';
import { ChevronDown, Loader2, Volume2, VolumeX } from 'lucide-react';
import { splitBrief, bodyLines } from '@/lib/card-brief';

interface AnalysisData {
  status: string;
  summary: string;
}

export function CardNotebook({ docId }: { docId: string }) {
  const [data, setData] = useState<AnalysisData | null>(null);
  const [loading, setLoading] = useState(true);
  const [collapsed, setCollapsed] = useState(false);
  const [speaking, setSpeaking] = useState(false);

  const fetchAnalysis = useCallback(async () => {
    try {
      const res = await fetch(`/api/documents/${docId}/analysis`);
      const json = await res.json();
      if (json.success) {
        setData(json.data);
      }
    } finally {
      setLoading(false);
    }
  }, [docId]);

  useEffect(() => { fetchAnalysis(); }, [fetchAnalysis]);

  useEffect(() => {
    const processing = data?.status === 'queued' || data?.status === 'processing' || !data;
    if (!processing || loading) return;
    const interval = setInterval(fetchAnalysis, 3000);
    return () => clearInterval(interval);
  }, [data, loading, fetchAnalysis]);

  // No TTS provider yet (roadmap PE5) — the browser's own speech synthesis
  // gets the "Listen" affordance working without new backend infrastructure.
  // Voice/speed come from Settings → Text to Speech.
  const toggleListen = (headline: string, lines: string[]) => {
    if (speaking) {
      window.speechSynthesis.cancel();
      setSpeaking(false);
      return;
    }
    const utterance = new SpeechSynthesisUtterance([headline, ...lines].join('. '));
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

  if (loading) {
    return (
      <div className="py-16 flex flex-col items-center gap-3 text-ink-500">
        <Loader2 size={24} className="animate-spin" />
        <p className="text-sm">Loading notebook…</p>
      </div>
    );
  }

  if (!data || data.status === 'queued' || data.status === 'processing') {
    return (
      <div className="py-16 flex flex-col items-center gap-3 text-center text-ink-500">
        <Loader2 size={24} className="animate-spin" />
        <p className="text-sm font-semibold text-ink-1000 dark:text-paper-0">Reading this item…</p>
        <p className="text-xs max-w-xs">The AI pipeline is extracting a summary. This updates automatically.</p>
      </div>
    );
  }

  if (data.status === 'failed') {
    return (
      <div className="py-16 flex flex-col items-center gap-2 text-center">
        <p className="text-sm font-semibold text-error">Processing failed</p>
        <p className="text-xs text-ink-500">This item could not be summarised.</p>
      </div>
    );
  }

  const { headline, body } = splitBrief(data.summary);
  const lines = bodyLines(body);

  return (
    <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 overflow-hidden">
      <button
        onClick={() => setCollapsed((v) => !v)}
        className="w-full flex items-center justify-between gap-3 px-4 py-3 border-b border-ink-075 dark:border-ink-700 text-left"
      >
        <span className="flex items-center gap-2 text-xs font-semibold text-ink-500">
          <ChevronDown size={14} className={`transition-transform ${collapsed ? '-rotate-90' : ''}`} />
          Concise summary
        </span>
        <span
          role="button"
          onClick={(e) => { e.stopPropagation(); toggleListen(headline, lines); }}
          className="flex items-center gap-1.5 text-xs font-semibold text-ink-700 dark:text-ink-150 hover:text-ink-1000 dark:hover:text-paper-0 transition"
        >
          {speaking ? <VolumeX size={13} /> : <Volume2 size={13} />} {speaking ? 'Stop' : 'Listen'}
        </span>
      </button>

      {!collapsed && (
        <div className="p-5 space-y-3">
          {headline && <h3 className="text-lg font-bold text-ink-1000 dark:text-paper-0">{headline}</h3>}
          {lines.length > 0 ? (
            <ul className="space-y-2">
              {lines.map((l, i) => (
                <li key={i} className="text-sm leading-relaxed text-ink-700 dark:text-ink-150">{l}</li>
              ))}
            </ul>
          ) : (
            <p className="text-sm text-ink-500">No summary yet.</p>
          )}
        </div>
      )}
    </div>
  );
}
export default CardNotebook;
