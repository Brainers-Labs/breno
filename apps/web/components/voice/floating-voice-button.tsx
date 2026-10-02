'use client';

import React, { useEffect, useRef, useState } from 'react';
import { AnimatePresence, motion } from 'framer-motion';
import {
  Mic,
  MicOff,
  Square,
  Volume2,
  VolumeX,
  X,
  Sparkles,
  BookOpen,
  Loader2,
  Send,
} from 'lucide-react';
import { useAsk, AskAnswer } from '@/hooks/use-ask';
import { CitedAnswer } from '@/components/ui/cited-answer';

interface SpeechRecognitionInstance extends EventTarget {
  continuous: boolean;
  interimResults: boolean;
  lang: string;
  start: () => void;
  stop: () => void;
  abort: () => void;
  onstart: () => void;
  onresult: (event: any) => void;
  onerror: (event: any) => void;
  onend: () => void;
}

type SpeechRecognitionConstructor = new () => SpeechRecognitionInstance;

declare global {
  interface Window {
    SpeechRecognition?: SpeechRecognitionConstructor;
    webkitSpeechRecognition?: SpeechRecognitionConstructor;
  }
}

export function FloatingVoiceButton() {
  const [isOpen, setIsOpen] = useState(false);
  const [isListening, setIsListening] = useState(false);
  const [transcript, setTranscript] = useState('');
  const [isSpeaking, setIsSpeaking] = useState(false);
  const [answer, setAnswer] = useState<AskAnswer | null>(null);
  const [audioLevel, setAudioLevel] = useState(0);

  const recognitionRef = useRef<SpeechRecognitionInstance | null>(null);
  const silenceTimerRef = useRef<NodeJS.Timeout | null>(null);
  const utteranceRef = useRef<SpeechSynthesisUtterance | null>(null);

  const { askStream, asking } = useAsk<AskAnswer>();

  // Initialize Speech Recognition
  useEffect(() => {
    if (typeof window === 'undefined') return;

    const SpeechRec = window.SpeechRecognition || window.webkitSpeechRecognition;
    if (!SpeechRec) return;

    try {
      const recognition = new SpeechRec();
      recognition.continuous = true;
      recognition.interimResults = true;
      recognition.lang = 'en-US';

      recognition.onstart = () => {
        setIsListening(true);
      };

      recognition.onresult = (event: any) => {
        let interim = '';
        let final = '';

        for (let i = event.resultIndex; i < event.results.length; ++i) {
          if (event.results[i].isFinal) {
            final += event.results[i][0].transcript;
          } else {
            interim += event.results[i][0].transcript;
          }
        }

        const currentText = (final || interim).trim();
        if (currentText) {
          setTranscript(currentText);
          setAudioLevel(Math.min(10, Math.floor(Math.random() * 8) + 3));

          // Auto-submit after 2.2 seconds of silence if text is non-empty
          if (silenceTimerRef.current) clearTimeout(silenceTimerRef.current);
          silenceTimerRef.current = setTimeout(() => {
            if (currentText.length >= 4) {
              handleSend(currentText);
            }
          }, 2200);
        }
      };

      recognition.onerror = (e: any) => {
        if (e.error !== 'no-speech') {
          setIsListening(false);
        }
      };

      recognition.onend = () => {
        setIsListening(false);
        setAudioLevel(0);
      };

      recognitionRef.current = recognition;
    } catch {
      /* ignore */
    }

    return () => {
      if (recognitionRef.current) {
        try {
          recognitionRef.current.abort();
        } catch {
          /* ignore */
        }
      }
      if (silenceTimerRef.current) clearTimeout(silenceTimerRef.current);
    };
  }, []);

  // Stop TTS on unmount
  useEffect(() => {
    return () => {
      if (typeof window !== 'undefined' && window.speechSynthesis) {
        window.speechSynthesis.cancel();
      }
    };
  }, []);

  const startListening = () => {
    setIsOpen(true);
    setTranscript('');
    setAnswer(null);
    stopSpeaking();

    if (recognitionRef.current) {
      try {
        recognitionRef.current.start();
        setIsListening(true);
      } catch {
        // May already be active
        setIsListening(true);
      }
    }
  };

  const stopListening = () => {
    if (silenceTimerRef.current) clearTimeout(silenceTimerRef.current);
    if (recognitionRef.current) {
      try {
        recognitionRef.current.stop();
      } catch {
        /* ignore */
      }
    }
    setIsListening(false);
    setAudioLevel(0);
  };

  const toggleVoice = () => {
    if (!isOpen) {
      startListening();
    } else if (isListening) {
      stopListening();
    } else {
      startListening();
    }
  };

  const handleSend = async (queryText?: string) => {
    const q = (queryText || transcript).trim();
    if (!q || asking) return;

    stopListening();
    setAnswer(null);

    const res = await askStream(
      q,
      undefined,
      'knowledge',
      (delta) => {
        // Stream chunk update if needed
      }
    );

    if (res) {
      setAnswer(res);
      speakAnswer(res.answer);
    }
  };

  const speakAnswer = (text: string) => {
    if (typeof window === 'undefined' || !window.speechSynthesis) return;

    window.speechSynthesis.cancel();
    const cleanText = text.replace(/\[\^?\d+\]/g, '').replace(/[*_#`]/g, '');
    const utterance = new SpeechSynthesisUtterance(cleanText);
    utterance.rate = 1.05;
    utterance.onend = () => setIsSpeaking(false);
    utterance.onerror = () => setIsSpeaking(false);

    utteranceRef.current = utterance;
    setIsSpeaking(true);
    window.speechSynthesis.speak(utterance);
  };

  const stopSpeaking = () => {
    if (typeof window !== 'undefined' && window.speechSynthesis) {
      window.speechSynthesis.cancel();
    }
    setIsSpeaking(false);
  };

  const handleClose = () => {
    stopListening();
    stopSpeaking();
    setIsOpen(false);
    setTranscript('');
    setAnswer(null);
  };

  return (
    <>
      {/* Floating Voice Hub Modal / Popover */}
      <AnimatePresence>
        {isOpen && (
          <motion.div
            initial={{ opacity: 0, y: 20, scale: 0.95 }}
            animate={{ opacity: 1, y: 0, scale: 1 }}
            exit={{ opacity: 0, y: 15, scale: 0.95 }}
            transition={{ duration: 0.2, ease: [0.16, 1, 0.3, 1] }}
            className="fixed bottom-24 right-6 z-50 w-[92vw] sm:w-[420px] max-h-[75vh] flex flex-col rounded-3xl border border-brand-white/10 bg-brand-deep/95 shadow-2xl shadow-black/80 backdrop-blur-2xl overflow-hidden"
          >
            {/* Header */}
            <div className="flex items-center justify-between px-5 py-3.5 border-b border-brand-white/[0.08]">
              <div className="flex items-center gap-2">
                <span className="h-2 w-2 rounded-full bg-brand-mint animate-pulse" />
                <span className="text-xs font-bold tracking-wide uppercase text-brand-white/90">Breno Voice</span>
              </div>
              <div className="flex items-center gap-1.5">
                {isSpeaking && (
                  <button
                    onClick={stopSpeaking}
                    title="Mute spoken response"
                    className="h-7 w-7 rounded-lg flex items-center justify-center text-brand-white/60 hover:text-brand-white hover:bg-brand-white/10 transition"
                  >
                    <VolumeX size={14} />
                  </button>
                )}
                <button
                  onClick={handleClose}
                  className="h-7 w-7 rounded-lg flex items-center justify-center text-brand-white/60 hover:text-brand-white hover:bg-brand-white/10 transition"
                >
                  <X size={14} />
                </button>
              </div>
            </div>

            {/* Content Body */}
            <div className="p-5 flex-1 overflow-y-auto space-y-4 text-brand-white custom-scrollbar">
              {/* Animated Waveform Visualizer using obsidian, amber, and brand-white gradients */}
              <div className="flex flex-col items-center justify-center py-4 rounded-2xl bg-brand-white/[0.02] border border-brand-white/[0.05]">
                <div className="flex items-center gap-1.5 h-12 px-6">
                  {[...Array(9)].map((_, i) => {
                    const activeHeight = isListening ? Math.max(12, ((audioLevel + i * 3) % 9) * 5 + 10) : 6;
                    return (
                      <motion.div
                        key={i}
                        animate={{
                          height: isListening ? [activeHeight, Math.max(8, activeHeight * 0.7), activeHeight] : 6,
                          opacity: isListening ? 1 : 0.35,
                        }}
                        transition={{
                          repeat: Infinity,
                          duration: 0.6 + (i % 4) * 0.15,
                          ease: 'easeInOut',
                        }}
                        className="w-1.5 rounded-full bg-gradient-to-t from-brand-deep via-brand-mint to-brand-white"
                      />
                    );
                  })}
                </div>
                <p className="text-[11px] font-medium tracking-wide mt-2 text-brand-white/50">
                  {isListening ? 'Listening… speak naturally' : asking ? 'Finding evidence…' : 'Tap mic to speak'}
                </p>
              </div>

              {/* User Live Transcript */}
              {transcript && (
                <div className="rounded-xl bg-brand-white/[0.04] border border-brand-white/[0.06] p-3 text-xs text-brand-white/90">
                  <span className="text-[10px] uppercase tracking-wider font-bold text-brand-lavender block mb-1">
                    You asked
                  </span>
                  &ldquo;{transcript}&rdquo;
                </div>
              )}

              {/* AI Answer & Citations */}
              {asking && (
                <div className="flex items-center gap-2.5 text-xs text-brand-white/60 py-2">
                  <Loader2 size={14} className="animate-spin text-brand-mint" />
                  <span>Synthesizing answer from your library…</span>
                </div>
              )}

              {answer && (
                <div className="space-y-3 pt-1">
                  <div className="flex items-center justify-between">
                    <span className="text-[10px] uppercase tracking-wider font-bold text-brand-mint flex items-center gap-1">
                      <Sparkles size={11} /> Evidence-backed response
                    </span>
                    {isSpeaking ? (
                      <span className="text-[10px] text-brand-white/40 flex items-center gap-1">
                        <Volume2 size={11} className="text-brand-mint animate-pulse" /> Speaking
                      </span>
                    ) : (
                      <button
                        onClick={() => speakAnswer(answer.answer)}
                        className="text-[10px] text-brand-white/50 hover:text-brand-white flex items-center gap-1 underline"
                      >
                        <Volume2 size={11} /> Read aloud
                      </button>
                    )}
                  </div>

                  <div className="text-xs leading-relaxed text-brand-white/90 bg-brand-white/[0.03] p-3.5 rounded-xl border border-brand-white/[0.06]">
                    <CitedAnswer content={answer.answer} evidence={answer.evidence} />
                  </div>

                  {answer.evidence && answer.evidence.length > 0 && (
                    <div className="pt-2">
                      <p className="text-[10px] uppercase tracking-wider font-bold text-brand-white/40 mb-1.5">
                        Sources ({answer.evidence.length})
                      </p>
                      <div className="space-y-1.5">
                        {answer.evidence.slice(0, 3).map((ev, i) => (
                          <div
                            key={ev.chunk_id || i}
                            className="text-[11px] p-2 rounded-lg bg-brand-white/[0.02] border border-brand-white/[0.04] text-brand-white/70 flex items-start gap-1.5"
                          >
                            <BookOpen size={12} className="text-brand-lavender shrink-0 mt-0.5" />
                            <span className="line-clamp-2">{ev.text || 'Document citation'}</span>
                          </div>
                        ))}
                      </div>
                    </div>
                  )}
                </div>
              )}
            </div>

            {/* Footer Quick Action Bar */}
            <div className="p-3 border-t border-brand-white/[0.08] bg-brand-deep/60 flex items-center justify-between gap-2">
              <button
                onClick={isListening ? stopListening : startListening}
                className={`flex-1 flex items-center justify-center gap-2 py-2 px-3 rounded-xl text-xs font-bold transition ${
                  isListening
                    ? 'bg-brand-white/15 text-brand-white border border-brand-white/25 hover:bg-brand-white/20'
                    : 'bg-brand-white/10 text-brand-white hover:bg-brand-white/15'
                }`}
              >
                {isListening ? (
                  <>
                    <Square size={13} fill="currentColor" /> Stop listening
                  </>
                ) : (
                  <>
                    <Mic size={13} /> Speak again
                  </>
                )}
              </button>

              {transcript && !asking && (
                <button
                  onClick={() => handleSend(transcript)}
                  className="flex items-center justify-center gap-1.5 py-2 px-4 rounded-xl bg-gradient-to-r from-brand-lavender via-brand-emerald to-brand-mint text-brand-white text-xs font-bold shadow-lg shadow-brand-lavender/20 hover:opacity-95 transition"
                >
                  Ask <Send size={12} />
                </button>
              )}
            </div>
          </motion.div>
        )}
      </AnimatePresence>

      {/* Floating Circular Trigger Orb */}
      <motion.button
        onClick={toggleVoice}
        whileHover={{ scale: 1.06 }}
        whileTap={{ scale: 0.94 }}
        aria-label="Ask Breno with Voice"
        title="Voice assistant — talk to Breno"
        className={`fixed bottom-6 right-6 z-40 h-14 w-14 rounded-full flex items-center justify-center shadow-2xl transition-all duration-300 ${
          isListening
            ? 'bg-gradient-to-tr from-brand-lavender via-brand-emerald to-brand-mint shadow-[0_0_30px_rgba(234,88,12,0.45)] ring-4 ring-brand-white/20'
            : isOpen
            ? 'bg-brand-forest border-2 border-brand-mint text-brand-mint shadow-[0_0_20px_rgba(245,158,11,0.25)]'
            : 'bg-brand-deep border border-brand-white/15 text-brand-white hover:border-brand-mint hover:shadow-[0_0_24px_rgba(245,158,11,0.3)]'
        }`}
      >
        {isListening ? (
          <div className="flex items-center gap-0.5">
            <span className="w-1 h-3 rounded-full bg-brand-white animate-pulse" />
            <span className="w-1 h-5 rounded-full bg-brand-white animate-pulse delay-75" />
            <span className="w-1 h-3 rounded-full bg-brand-white animate-pulse delay-150" />
          </div>
        ) : (
          <Mic size={22} className={isOpen ? 'text-brand-mint' : 'text-brand-white/90'} />
        )}
      </motion.button>
    </>
  );
}
export default FloatingVoiceButton;
