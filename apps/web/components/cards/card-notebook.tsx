'use client';

import { useCallback, useEffect, useRef, useState, type ReactNode } from 'react';
import { AlertCircle, ChevronDown, Loader2, Volume2, VolumeX } from 'lucide-react';
import { splitBrief, bodyLines } from '@/lib/card-brief';
import { NoteEditor } from '@/components/cards/note-editor';
import { CardReader } from '@/components/cards/card-reader';

interface AnalysisData {
  status: string;
  summary: string;
}

// The Notebook tab is a compound view: the AI-written summary (collapsible,
// with a "Listen" affordance) sits above the item's full content — the block
// editor for editable notes, or the read-only extracted text otherwise. This
// used to be two separate tabs ("Notebook" and "Reader"), which was
// confusing next to each other; merging them is also what makes "Copy" a
// single, unambiguous action instead of two similarly-named ones.
export function CardNotebook({ docId, contentEditable, onSaved }: { docId: string; contentEditable: boolean; onSaved?: () => void }) {
  const [data, setData] = useState<AnalysisData | null>(null);
  const [loading, setLoading] = useState(true);
  const [collapsed, setCollapsed] = useState(false);
  const [speaking, setSpeaking] = useState(false);
  // See card-reader.tsx: holding the utterance in a ref (not a bare local)
  // prevents Chromium from garbage-collecting it mid-speech, which
  // otherwise produces silent playback with no error.
  const utteranceRef = useRef<SpeechSynthesisUtterance | null>(null);
  const voicesRef = useRef<SpeechSynthesisVoice[]>([]);

  useEffect(() => {
    if (typeof window === 'undefined' || !window.speechSynthesis) return;
    const loadVoices = () => { voicesRef.current = window.speechSynthesis.getVoices(); };
    loadVoices();
    window.speechSynthesis.onvoiceschanged = loadVoices;
  }, []);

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
    const voiceURI = localStorage.getItem('breno-tts-voice');
    if (voiceURI) {
      const voice = voicesRef.current.find(v => v.voiceURI === voiceURI);
      if (voice) utterance.voice = voice;
    }
    utterance.rate = Number(localStorage.getItem('breno-tts-rate')) || 1;
    utterance.onend = () => setSpeaking(false);
    utteranceRef.current = utterance;
    window.speechSynthesis.speak(utterance);
    setSpeaking(true);
  };

  // The AI summary card has its own loading/processing/failed states, but
  // the item's actual content (below) doesn't depend on the summary pipeline
  // finishing — an editable note is writable immediately, and a captured
  // article's extracted text is readable as soon as extraction (not
  // summarisation) completes. Blocking the whole tab on the summary was the
  // old two-tab split's behavior; the merged tab shouldn't inherit it.
  let summaryCard: React.ReactNode;
  if (loading) {
    summaryCard = (
      <div className="py-10 flex flex-col items-center gap-3 text-secondary">
        <Loader2 size={22} className="animate-spin" />
        <p className="text-sm">Loading notebook…</p>
      </div>
    );
  } else if (!data || data.status === 'queued' || data.status === 'processing') {
    summaryCard = (
      <div className="py-10 flex flex-col items-center gap-3 text-center text-secondary">
        <Loader2 size={22} className="animate-spin" />
        <p className="text-sm font-semibold text-primary">Reading this item…</p>
        <p className="text-xs max-w-xs">The AI pipeline is extracting a summary. This updates automatically.</p>
      </div>
    );
  } else if (data.status === 'failed') {
    summaryCard = (
      <div className="py-10 flex flex-col items-center gap-2 text-center">
        <p className="text-sm font-semibold text-primary flex items-center justify-center gap-1.5">
          <AlertCircle size={14} className="shrink-0" /> Processing failed
        </p>
        <p className="text-xs text-secondary">This item could not be summarised.</p>
      </div>
    );
  } else {
    const { headline, body } = splitBrief(data.summary);
    const lines = bodyLines(body);
    summaryCard = (
      <div className="rounded-xl border border-hairline bg-surface overflow-hidden">
        <button
          onClick={() => setCollapsed((v) => !v)}
          className="w-full flex items-center justify-between gap-3 px-4 py-3 border-b border-hairline text-left"
        >
          <span className="flex items-center gap-2 text-xs font-semibold text-secondary">
            <ChevronDown size={14} className={`transition-transform ${collapsed ? '-rotate-90' : ''}`} />
            Concise summary
          </span>
          <span
            role="button"
            onClick={(e) => { e.stopPropagation(); toggleListen(headline, lines); }}
            className="flex items-center gap-1.5 text-xs font-semibold text-secondary hover:text-primary transition"
          >
            {speaking ? <VolumeX size={13} /> : <Volume2 size={13} />} {speaking ? 'Stop' : 'Listen'}
          </span>
        </button>

        {!collapsed && (
          <div className="p-5 space-y-3">
            {headline && <h3 className="text-lg font-bold text-primary">{headline}</h3>}
            {lines.length > 0 ? (
              <ul className="space-y-2">
                {lines.map((l, i) => (
                  <li key={i} className="text-sm leading-relaxed text-secondary">{l}</li>
                ))}
              </ul>
            ) : (
              <p className="text-sm text-secondary">No summary yet.</p>
            )}
          </div>
        )}
      </div>
    );
  }

  return (
    <div className="space-y-4">
      {summaryCard}
      {contentEditable ? <NoteEditor docId={docId} onSaved={onSaved} /> : <CardReader docId={docId} />}
    </div>
  );
}
export default CardNotebook;
