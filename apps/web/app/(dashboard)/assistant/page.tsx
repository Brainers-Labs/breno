'use client';

import React, { Suspense, useCallback, useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import { ArrowUp, FileText, Globe, Plus, SquarePen, Sparkles } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { useAsk, AskEvidence } from '@/hooks/use-ask';
import { SourceToggle, AskSources } from '@/components/cards/source-toggle';
import { CitedAnswer } from '@/components/ui/cited-answer';

interface HistoryEntry {
  id: string;
  question: string;
  answer: string;
  insufficient_evidence?: boolean;
}

interface ChatMessage {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  streaming?: boolean;
  evidence?: AskEvidence[];
  question?: string; // the question this reply answered — lets the web-search nudge re-ask it
  insufficientEvidence?: boolean;
}

// Distinct source documents cited in an answer, for the source chips.
function sourceIds(evidence: AskEvidence[] | undefined): string[] {
  if (!evidence?.length) return [];
  return Array.from(new Set(evidence.map((e) => e.document_id).filter(Boolean)));
}

// useSearchParams() requires a Suspense boundary during static prerender —
// this used to be silently satisfied by the app's root loading.tsx (now
// removed since it was causing a full-screen splash on every navigation).
export default function AssistantPage() {
  return (
    <Suspense fallback={null}>
      <AssistantPageInner />
    </Suspense>
  );
}

// The Ask Arvix page: one centered question, one pill, nothing else — the
// whole surface is the conversation (see chat-page inspiration in the brief).
function AssistantPageInner() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const urlConversationId = searchParams.get('conversation');

  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [input, setInput] = useState('');
  const [sources, setSources] = useState<AskSources>('knowledge');
  const [conversationId, setConversationId] = useState(() => urlConversationId || crypto.randomUUID());
  const [loadingConversation, setLoadingConversation] = useState(!!urlConversationId);
  const { askStream, asking } = useAsk();
  const endRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  // A conversation link from the sidebar (?conversation=<id>) hydrates the
  // full thread from history — evidence detail isn't persisted per chunk, so
  // past answers render as plain cited text without live tooltip snippets.
  useEffect(() => {
    if (!urlConversationId) return;
    setConversationId(urlConversationId);
    setLoadingConversation(true);
    fetch(`/api/search/conversations/${urlConversationId}`)
      .then(r => r.json())
      .then(d => {
        const entries: HistoryEntry[] = Array.isArray(d.data) ? d.data : [];
        const hydrated: ChatMessage[] = entries.flatMap((e) => [
          { id: `${e.id}-q`, role: 'user' as const, content: e.question },
          { id: `${e.id}-a`, role: 'assistant' as const, content: e.answer, question: e.question, insufficientEvidence: e.insufficient_evidence },
        ]);
        setMessages(hydrated);
      })
      .catch(() => {})
      .finally(() => setLoadingConversation(false));
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [urlConversationId]);

  const newChat = useCallback(() => {
    setConversationId(crypto.randomUUID());
    setMessages([]);
    setInput('');
    router.replace('/assistant');
    setTimeout(() => inputRef.current?.focus(), 30);
  }, [router]);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages]);

  useEffect(() => {
    inputRef.current?.focus();
  }, []);

  const send = async (question: string, sourcesOverride?: AskSources) => {
    const q = question.trim();
    if (!q || asking) return;
    setInput('');

    const effectiveSources = sourcesOverride ?? sources;
    const assistantId = crypto.randomUUID();
    setMessages((prev) => [
      ...prev,
      { id: crypto.randomUUID(), role: 'user', content: q },
      { id: assistantId, role: 'assistant', content: '', streaming: true, question: q },
    ]);

    const final = await askStream(q, undefined, effectiveSources === 'knowledge' ? undefined : effectiveSources, (chunk) => {
      setMessages((prev) =>
        prev.map((m) => (m.id === assistantId ? { ...m, content: m.content + chunk } : m))
      );
    }, undefined, conversationId);

    setMessages((prev) =>
      prev.map((m) =>
        m.id === assistantId
          ? {
              ...m,
              content: final?.answer || m.content || 'I could not find an answer to that in your library.',
              evidence: final?.evidence,
              insufficientEvidence: effectiveSources === 'knowledge' && !!final?.insufficient_evidence,
              streaming: false,
            }
          : m
      )
    );
  };

  // Re-asks the same question against the live web, from the insufficient-
  // evidence nudge — doesn't change the persistent toggle, just this one ask.
  const searchWebInstead = (question: string) => send(question, 'web');

  const empty = messages.length === 0 && !loadingConversation;

  const composer = (
    <div className="w-full space-y-2">
      <div className="flex justify-center">
        <SourceToggle value={sources} onChange={setSources} />
      </div>
      <form
        onSubmit={(e) => { e.preventDefault(); send(input); }}
        className="w-full flex items-center gap-2 rounded-full bg-ink-075 dark:bg-ink-700/60 pl-2 pr-2 py-2 focus-within:ring-1 focus-within:ring-ink-500 transition"
      >
        <button
          type="button"
          onClick={() => window.dispatchEvent(new CustomEvent('open-add-content'))}
          aria-label="Add content"
          title="Add content"
          className="h-9 w-9 shrink-0 flex items-center justify-center rounded-full text-ink-500 hover:bg-paper-0 dark:hover:bg-ink-900 transition"
        >
          <Plus size={18} />
        </button>
        <input
          ref={inputRef}
          type="text"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder="Ask Arvix"
          disabled={asking}
          className="flex-1 min-w-0 bg-transparent text-sm outline-none text-ink-1000 dark:text-paper-0 placeholder:text-ink-500"
        />
        <button
          type="submit"
          disabled={!input.trim() || asking}
          aria-label="Send"
          className="h-9 w-9 shrink-0 flex items-center justify-center rounded-full bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 disabled:opacity-30 hover:opacity-90 transition"
        >
          <ArrowUp size={16} />
        </button>
      </form>
    </div>
  );

  return (
    <DashboardLayout title="Ask Arvix">
      <div className="h-full flex flex-col max-w-2xl mx-auto">
        {empty ? (
          <div className="flex-1 flex flex-col items-center justify-center gap-8 -mt-10">
            <h1 className="text-3xl sm:text-4xl font-medium text-ink-1000 dark:text-paper-0 text-center">
              Where should we start?
            </h1>
            <div className="w-full max-w-xl">{composer}</div>
          </div>
        ) : (
          <>
            <div className="flex justify-end pt-3">
              <button
                onClick={newChat}
                className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg text-xs font-semibold text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 hover:text-ink-1000 dark:hover:text-paper-0 transition"
              >
                <SquarePen size={13} /> New chat
              </button>
            </div>
            <div className="flex-1 overflow-y-auto custom-scrollbar py-4 space-y-6">
              {messages.map((msg) =>
                msg.role === 'user' ? (
                  <div key={msg.id} className="flex justify-end">
                    <div className="max-w-[85%] px-4 py-2.5 rounded-3xl rounded-br-lg bg-ink-075 dark:bg-ink-700 text-sm text-ink-1000 dark:text-paper-0">
                      {msg.content}
                    </div>
                  </div>
                ) : (
                  <div key={msg.id} className="flex gap-3">
                    <span className="mt-1 h-7 w-7 shrink-0 flex items-center justify-center rounded-full bg-violet/10 text-violet">
                      <Sparkles size={14} />
                    </span>
                    <div className="min-w-0 flex-1 space-y-2">
                      <div className="text-sm leading-relaxed text-ink-1000 dark:text-paper-0 whitespace-pre-line">
                        {msg.content ? (
                          <CitedAnswer content={msg.content} evidence={msg.evidence} />
                        ) : msg.streaming ? (
                          <TypingDots />
                        ) : null}
                      </div>
                      {!msg.streaming && sourceIds(msg.evidence).length > 0 && (
                        <div className="flex flex-wrap gap-1.5">
                          {sourceIds(msg.evidence).slice(0, 4).map((id) => (
                            <Link
                              key={id}
                              href={`/library/${id}`}
                              className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full border border-ink-150 dark:border-ink-700 text-[10px] font-semibold text-ink-500 hover:border-ink-500 hover:text-ink-1000 dark:hover:text-paper-0 transition"
                            >
                              <FileText size={10} /> Source
                            </Link>
                          ))}
                        </div>
                      )}
                      {!msg.streaming && msg.insufficientEvidence && msg.question && (
                        <button
                          onClick={() => searchWebInstead(msg.question!)}
                          className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full border border-ink-150 dark:border-ink-700 text-[11px] font-semibold text-ink-700 dark:text-ink-150 hover:border-ink-500 transition"
                        >
                          <Globe size={11} /> Search the web instead?
                        </button>
                      )}
                    </div>
                  </div>
                )
              )}
              <div ref={endRef} />
            </div>
            <div className="pb-4 pt-2">{composer}</div>
          </>
        )}
      </div>
    </DashboardLayout>
  );
}

const TypingDots = () => (
  <span className="flex gap-1 py-1.5" aria-label="Thinking">
    {[0, 150, 300].map((delay) => (
      <span key={delay} className="h-1.5 w-1.5 bg-ink-500 rounded-full animate-bounce" style={{ animationDelay: `${delay}ms` }} />
    ))}
  </span>
);
