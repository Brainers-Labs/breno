'use client';

import React, { useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import { Bot, Send, Sparkles, User, FileText, ArrowRight } from 'lucide-react';
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from '@/components/ui/card';
import { Button } from '@/components/ui/button';
import { Badge } from '@/components/ui/badge';
import { useAsk, AskEvidence } from '@/hooks/use-ask';
import { CitedAnswer } from '@/components/ui/cited-answer';

interface ChatMessage {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  streaming?: boolean;
  evidence?: AskEvidence[];
}

const STARTERS = [
  'Why was the authentication method updated?',
  'What risks are blocking the roadmap?',
  'Who owns the payments service?',
];

// Distinct source documents cited in an answer, for the citation chips.
function sourceIds(evidence: AskEvidence[] | undefined): string[] {
  if (!evidence?.length) return [];
  return Array.from(new Set(evidence.map((e) => e.document_id).filter(Boolean)));
}

// AskBrainPanel is the dashboard's embedded conversational surface. It streams
// the answer token-by-token via useAsk.askStream, then settles on the final
// trust-gated answer and shows the documents it was grounded in.
export const AskBrainPanel: React.FC = () => {
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [input, setInput] = useState('');
  const { askStream, asking } = useAsk();
  const endRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages]);

  const send = async (question: string) => {
    const q = question.trim();
    if (!q || asking) return;
    setInput('');

    const assistantId = crypto.randomUUID();
    setMessages((prev) => [
      ...prev,
      { id: crypto.randomUUID(), role: 'user', content: q },
      { id: assistantId, role: 'assistant', content: '', streaming: true },
    ]);

    const final = await askStream(q, undefined, undefined, (chunk) => {
      setMessages((prev) =>
        prev.map((m) => (m.id === assistantId ? { ...m, content: m.content + chunk } : m))
      );
    });

    setMessages((prev) =>
      prev.map((m) =>
        m.id === assistantId
          ? {
              ...m,
              // Prefer the final trust-gated answer; otherwise keep whatever
              // streamed in, and fall back to a message only when both are
              // empty (|| so an empty stream still yields the fallback).
              content: final?.answer || m.content || 'Sorry, I could not find an answer to your question.',
              evidence: final?.evidence,
              streaming: false,
            }
          : m
      )
    );
  };

  const empty = messages.length === 0;

  return (
    <Card className="relative flex flex-col h-[60vh] min-h-[440px] max-h-[640px] border-accent/30 dark:border-accent/40 shadow-elevated">
      {/* Thin brand-gradient bar marks Ask Brain as the dashboard's primary surface. */}
      <div className="absolute inset-x-0 top-0 h-1 bg-brand-gradient" aria-hidden="true" />
      <CardHeader className="flex-row items-start justify-between gap-4">
        <div className="flex flex-col gap-1.5">
          <CardTitle className="flex items-center gap-2 text-lg">
            <span className="inline-flex h-7 w-7 items-center justify-center rounded-lg bg-accent-light text-accent dark:bg-accent/15 dark:text-violet-300">
              <Sparkles size={16} />
            </span>
            Ask Breno
          </CardTitle>
          <CardDescription>Grounded answers from your knowledge graph.</CardDescription>
        </div>
        <div className="flex items-center gap-2 flex-shrink-0">
          <Badge variant="accent">Grounded</Badge>
          <Link
            href="/assistant"
            className="hidden sm:inline-flex items-center gap-1 text-xs font-semibold text-accent hover:text-accent-hover transition-colors"
          >
            Full workspace <ArrowRight size={13} />
          </Link>
        </div>
      </CardHeader>

      <CardContent className="flex-1 flex flex-col min-h-0">
        <div className="flex-1 min-h-0 overflow-y-auto custom-scrollbar space-y-4 pr-1">
          {empty ? (
            <div className="h-full flex flex-col justify-center items-center gap-4">
              <div className="flex flex-col items-center gap-1.5 text-center">
                <span className="inline-flex h-12 w-12 items-center justify-center rounded-2xl bg-accent-light text-accent dark:bg-accent/15 dark:text-violet-300">
                  <Sparkles size={22} />
                </span>
                <p className="text-sm font-semibold text-slate-700 dark:text-white">Ask anything about your organization</p>
                <p className="text-xs text-slate-400 dark:text-av-faint font-medium">Every answer is grounded in your documents and graph.</p>
              </div>
              <div className="flex flex-wrap justify-center gap-2 max-w-xl">
                {STARTERS.map((s) => (
                  <button
                    key={s}
                    onClick={() => send(s)}
                    className="text-xs bg-slate-50 dark:bg-white/[0.04] border border-slate-200 dark:border-white/[0.08] hover:bg-accent-light dark:hover:bg-white/[0.08] hover:border-accent/40 dark:hover:border-violet/40 hover:text-accent dark:hover:text-violet text-slate-600 dark:text-av-mist px-4 py-2 rounded-full transition-all duration-150 font-medium"
                  >
                    {s}
                  </button>
                ))}
              </div>
            </div>
          ) : (
            messages.map((msg) => (
              <div key={msg.id} className={`flex gap-3 ${msg.role === 'user' ? 'justify-end' : 'justify-start'}`}>
                {msg.role === 'assistant' && (
                  <div className="h-8 w-8 rounded-full bg-accent-light dark:bg-violet-500/15 flex items-center justify-center text-accent dark:text-violet-300 flex-shrink-0">
                    <Bot size={16} />
                  </div>
                )}
                <div className={`max-w-[80%] ${msg.role === 'user' ? 'order-1' : ''}`}>
                  <div
                    className={`px-4 py-3 rounded-2xl text-sm ${
                      msg.role === 'user'
                        ? 'bg-primary text-white rounded-br-md'
                        : 'bg-slate-100 dark:bg-white/[0.06] text-slate-700 dark:text-white rounded-bl-md'
                    }`}
                  >
                    {msg.content ? (
                      <CitedAnswer content={msg.content} evidence={msg.evidence} />
                    ) : msg.streaming ? (
                      <TypingDots />
                    ) : null}
                    {msg.streaming && msg.content ? <span className="inline-block w-1.5 h-4 ml-0.5 align-middle bg-slate-400 animate-pulse" /> : null}
                  </div>
                  {msg.role === 'assistant' && sourceIds(msg.evidence).length > 0 && (
                    <div className="flex flex-wrap gap-1.5 mt-2">
                      {sourceIds(msg.evidence)
                        .slice(0, 3)
                        .map((id) => (
                          <span
                            key={id}
                            className="inline-flex items-center gap-1 text-[11px] font-medium text-slate-500 dark:text-av-faint bg-white dark:bg-av-canvas border border-slate-200 dark:border-white/[0.08] px-2 py-0.5 rounded-full"
                          >
                            <FileText size={11} />
                            {id.slice(0, 8)}
                          </span>
                        ))}
                      {sourceIds(msg.evidence).length > 3 && (
                        <span className="text-[10px] font-medium text-slate-400 px-1 py-0.5">
                          +{sourceIds(msg.evidence).length - 3} more
                        </span>
                      )}
                    </div>
                  )}
                </div>
                {msg.role === 'user' && (
                  <div className="h-8 w-8 rounded-full bg-slate-200 dark:bg-white/[0.08] flex items-center justify-center text-slate-600 dark:text-av-mist flex-shrink-0 order-2">
                    <User size={16} />
                  </div>
                )}
              </div>
            ))
          )}
          <div ref={endRef} />
        </div>

        <form
          onSubmit={(e) => {
            e.preventDefault();
            send(input);
          }}
          className="flex gap-2 pt-4 mt-2 border-t border-slate-100 dark:border-white/[0.08]"
        >
          <input
            type="text"
            value={input}
            onChange={(e) => setInput(e.target.value)}
            placeholder="Ask about people, decisions, or projects..."
            className="flex-1 px-4 py-2.5 rounded-btn border border-neutral-border dark:border-white/[0.08] dark:bg-av-canvas dark:text-white dark:placeholder:text-av-faint focus:outline-none focus:border-primary dark:focus:border-electric/50 text-sm shadow-sm"
            disabled={asking}
          />
          <Button type="submit" variant="primary" loading={asking} disabled={!input.trim() || asking}>
            <Send size={14} />
            Send
          </Button>
        </form>
      </CardContent>
    </Card>
  );
};

const TypingDots: React.FC = () => (
  <span className="flex gap-1 py-1" aria-label="Assistant is thinking">
    {[0, 150, 300].map((delay) => (
      <span
        key={delay}
        className="h-2 w-2 bg-slate-400 rounded-full animate-bounce"
        style={{ animationDelay: `${delay}ms` }}
      />
    ))}
  </span>
);
