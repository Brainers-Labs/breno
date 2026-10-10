'use client';

import React, { Suspense, useCallback, useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import { useRouter, useSearchParams } from 'next/navigation';
import {
  ArrowUp, CheckCircle2, ChevronDown, ChevronUp, Globe, Info, Loader2, ShieldCheck, ThumbsDown, ThumbsUp,
} from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Button, Notice, PageContainer, SkeletonRows } from '@/components/page/primitives';
import { CitedAnswer, sourceLine } from '@/components/ui/cited-answer';
import { AskFilterBar } from '@/components/ui/ask-filter-bar';
import { providerLabel } from '@/lib/source-provenance';
import { MemoryContext } from '@/components/ui/memory-context';
import { useAsk, type AskCitation, type AskEvidence, type AskFilters, type MemoryContext as MemoryContextData } from '@/hooks/use-ask';
import { cn } from '@/lib/utils';

// /chat — ask questions of your own knowledge and get answers back with
// citations and provenance. The sidebar's "New Chat" lands here with no
// params; its history links land on /chat?c=<conversationId>. /search and
// /assistant redirect here (next.config.ts), so ?q=<question> auto-asks.

interface AnswerData {
  answer: string;
  confidence: number;
  processing_time_ms?: number;
  evidence: AskEvidence[];
  history_id: string;
  suggestions?: string[];
  context?: MemoryContextData;
  insufficient_evidence?: boolean;
  // The items a reopened turn's answer was grounded in. Absent on a live
  // answer, whose provenance is its evidence array.
  citations?: AskCitation[];
}

// One row of GET /search/conversations/{id} (domain.SearchHistoryEntry).
interface HistoryEntry {
  id: string;
  question: string;
  answer: string;
  confidence: number;
  feedback?: string;
  insufficient_evidence?: boolean;
  citations?: AskCitation[];
}

type Rating = 'thumbs_up' | 'thumbs_down';

interface Turn {
  key: string;
  question: string;
  sources?: string;
  // Present once the answer has landed (or was loaded from history).
  answer?: AnswerData;
  streaming?: string;
  pending?: boolean;
  error?: string;
  feedback?: Rating | null;
  // Turns hydrated from history carry the answer text and its citations, but
  // not the per-passage evidence a live answer has.
  fromHistory?: boolean;
}

const STARTERS = [
  'What did we decide about pricing?',
  'Summarise what I saved this week',
  'What do I know about our onboarding process?',
  'What changed in my notes since last month?',
];

export default function ChatPage() {
  return (
    <DashboardLayout title="Chat" bare>
      {/* useSearchParams() needs a Suspense boundary during prerender. */}
      <Suspense fallback={<PageContainer width="narrow"><SkeletonRows rows={3} /></PageContainer>}>
        <ChatInner />
      </Suspense>
    </DashboardLayout>
  );
}

function newId() {
  return typeof crypto !== 'undefined' && 'randomUUID' in crypto
    ? crypto.randomUUID()
    : `${Date.now()}-${Math.random().toString(16).slice(2)}`;
}

function ChatInner() {
  const router = useRouter();
  const searchParams = useSearchParams();
  const urlConversation = searchParams.get('c');
  const urlQuestion = searchParams.get('q');

  const { askStream, asking } = useAsk<AnswerData>();
  const [turns, setTurns] = useState<Turn[]>([]);
  const [draft, setDraft] = useState('');
  const [filters, setFilters] = useState<AskFilters>({});
  const [loadingThread, setLoadingThread] = useState(false);
  const [threadError, setThreadError] = useState<string | null>(null);

  // The thread this page is currently writing to. Minted on the first ask of
  // a new chat (the backend groups turns by the id the client sends).
  const conversationRef = useRef<string | null>(urlConversation);
  const autoAsked = useRef(false);
  const bottomRef = useRef<HTMLDivElement>(null);

  // Follow the URL: a sidebar history link hydrates that thread; "New Chat"
  // (no ?c) clears the page. Our own router.replace to the thread we just
  // created is skipped so the live turns aren't clobbered.
  useEffect(() => {
    if (urlConversation && urlConversation === conversationRef.current && turns.length > 0) return;
    if (!urlConversation) {
      conversationRef.current = null;
      setTurns([]);
      setThreadError(null);
      setLoadingThread(false);
      return;
    }
    conversationRef.current = urlConversation;
    let cancelled = false;
    setLoadingThread(true);
    setThreadError(null);
    setTurns([]);
    fetch(`/api/search/conversations/${encodeURIComponent(urlConversation)}`)
      .then((r) => r.json().then((d) => ({ ok: r.ok, d })))
      .then(({ ok, d }) => {
        if (cancelled) return;
        if (!ok || !d.success) {
          setThreadError(d?.error?.message || 'This conversation could not be loaded.');
          return;
        }
        const entries: HistoryEntry[] = Array.isArray(d.data) ? d.data : [];
        setTurns(
          entries.map((e) => ({
            key: e.id,
            question: e.question,
            fromHistory: true,
            feedback: e.feedback === 'thumbs_up' || e.feedback === 'thumbs_down' ? e.feedback : null,
            answer: {
              answer: e.answer,
              confidence: e.confidence,
              evidence: [],
              history_id: e.id,
              insufficient_evidence: e.insufficient_evidence,
              citations: e.citations ?? [],
            },
          })),
        );
      })
      .catch(() => !cancelled && setThreadError('Network error while loading this conversation.'))
      .finally(() => !cancelled && setLoadingThread(false));
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [urlConversation]);

  // Keep the newest turn in view as it streams.
  const lastTurn = turns[turns.length - 1];
  useEffect(() => {
    bottomRef.current?.scrollIntoView({ block: 'end' });
  }, [turns.length, lastTurn?.streaming, lastTurn?.answer]);

  const send = useCallback(
    async (raw: string, sources?: string) => {
      const question = raw.trim();
      if (!question || asking) return;
      const isNew = !conversationRef.current;
      const conversationId = conversationRef.current ?? newId();
      conversationRef.current = conversationId;

      const key = newId();
      setDraft('');
      setTurns((prev) => [...prev, { key, question, sources, pending: true, streaming: '' }]);
      const patch = (p: Partial<Turn>) => setTurns((prev) => prev.map((t) => (t.key === key ? { ...t, ...p } : t)));

      const result = await askStream(
        question,
        sources === 'web' ? undefined : 'knowledge',
        sources ?? 'knowledge',
        (text) => setTurns((prev) => prev.map((t) => (t.key === key ? { ...t, streaming: (t.streaming ?? '') + text } : t))),
        undefined,
        conversationId,
        filters,
      );

      if (!result) {
        patch({ pending: false, streaming: undefined, error: 'Breno could not answer that just now. Try again in a moment.' });
        if (isNew) conversationRef.current = null;
        return;
      }
      patch({ pending: false, streaming: undefined, answer: result, feedback: null });

      if (isNew) router.replace(`/chat?c=${encodeURIComponent(conversationId)}`, { scroll: false });
      window.dispatchEvent(new Event('breno:conversations-changed'));
    },
    [askStream, asking, router, filters],
  );

  // ?q=<question> (old /search links) asks once on arrival.
  useEffect(() => {
    if (autoAsked.current || !urlQuestion || urlConversation) return;
    autoAsked.current = true;
    void send(urlQuestion);
  }, [urlQuestion, urlConversation, send]);

  const rate = (turnKey: string, historyId: string, rating: Rating) => {
    fetch('/api/search/feedback', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ history_id: historyId, rating }),
    })
      .then((r) => r.json())
      .then((d) => {
        if (d.success) setTurns((prev) => prev.map((t) => (t.key === turnKey ? { ...t, feedback: rating } : t)));
      })
      .catch(() => {});
  };

  const empty = turns.length === 0 && !loadingThread && !threadError;
  const followUps = lastTurn?.answer?.suggestions?.filter(Boolean).slice(0, 3) ?? [];

  if (empty) {
    return (
      <div className="flex min-h-full flex-col items-center justify-center px-5 py-12 md:px-8">
        <div className="w-full max-w-[720px]">
          <div className="mb-8 text-center">
            <h1 className="text-[28px] font-semibold tracking-tight text-primary">Ask anything about your knowledge</h1>
            <p className="mt-2 text-sm text-secondary">
              Answers come from what you have saved and connected, with a citation for every claim.
            </p>
          </div>
          <Composer value={draft} onChange={setDraft} onSubmit={() => send(draft)} busy={asking} autoFocus />
          <div className="mt-3">
            <AskFilterBar value={filters} onChange={setFilters} />
          </div>
          <div className="mt-5 grid gap-2 sm:grid-cols-2">
            {STARTERS.map((s) => (
              <button
                key={s}
                type="button"
                onClick={() => send(s)}
                className="rounded-[12px] border border-hairline bg-surface px-4 py-3 text-left text-[13px] text-secondary transition hover:border-hairline-strong hover:text-primary"
              >
                {s}
              </button>
            ))}
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="flex min-h-full flex-col">
      <div className="mx-auto w-full max-w-[780px] flex-1 px-5 pt-8 md:px-8">
        {loadingThread && <SkeletonRows rows={4} />}
        {threadError && (
          <div className="space-y-3">
            <Notice kind="error">{threadError}</Notice>
            <Link href="/chat" className="text-[13px] font-semibold text-action-primary hover:underline">
              Start a new chat
            </Link>
          </div>
        )}

        <div className="space-y-8 pb-6">
          {turns.map((t) => (
            <TurnView
              key={t.key}
              turn={t}
              onRate={rate}
              onRetry={() => send(t.question, t.sources)}
              onSearchWeb={() => send(t.question, 'web')}
            />
          ))}
        </div>

        {followUps.length > 0 && !asking && (
          <div className="flex flex-wrap gap-2 pb-6">
            {followUps.map((s) => (
              <button
                key={s}
                type="button"
                onClick={() => send(s)}
                className="rounded-full border border-hairline bg-surface px-3 py-1.5 text-xs text-secondary transition hover:border-hairline-strong hover:text-primary"
              >
                {s}
              </button>
            ))}
          </div>
        )}
        <div ref={bottomRef} />
      </div>

      <div className="sticky bottom-0 border-t border-hairline bg-canvas">
        <div className="mx-auto w-full max-w-[780px] px-5 py-4 md:px-8">
          <div className="mb-2">
            <AskFilterBar value={filters} onChange={setFilters} />
          </div>
          <Composer value={draft} onChange={setDraft} onSubmit={() => send(draft)} busy={asking} placeholder="Ask a follow-up" />
          <p className="mt-2 text-center text-[11px] text-muted">
            Answers draw only on your knowledge. Check the cited sources before relying on them.
          </p>
        </div>
      </div>
    </div>
  );
}

function Composer({
  value,
  onChange,
  onSubmit,
  busy,
  placeholder = 'Ask anything about your knowledge',
  autoFocus,
}: {
  value: string;
  onChange: (v: string) => void;
  onSubmit: () => void;
  busy: boolean;
  placeholder?: string;
  autoFocus?: boolean;
}) {
  const ref = useRef<HTMLTextAreaElement>(null);

  // Grow with the text, up to a cap.
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = `${Math.min(el.scrollHeight, 200)}px`;
  }, [value]);

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit();
      }}
      className="flex items-end gap-2 rounded-[16px] border border-hairline bg-surface p-2 shadow-card transition focus-within:border-hairline-strong"
    >
      <label htmlFor="chat-composer" className="sr-only">
        Your question
      </label>
      <textarea
        id="chat-composer"
        ref={ref}
        rows={1}
        value={value}
        autoFocus={autoFocus}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
            e.preventDefault();
            onSubmit();
          }
        }}
        placeholder={placeholder}
        className="max-h-[200px] min-h-[40px] flex-1 resize-none bg-transparent px-2 py-2 text-sm text-primary outline-none placeholder:text-muted"
      />
      <button
        type="submit"
        disabled={busy || !value.trim()}
        aria-label={busy ? 'Answering' : 'Send'}
        className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-action-primary text-action-primary-text transition hover:bg-action-primary-hover disabled:cursor-not-allowed disabled:opacity-40"
      >
        {busy ? <Loader2 size={16} className="animate-spin" /> : <ArrowUp size={16} />}
      </button>
    </form>
  );
}

function TurnView({
  turn,
  onRate,
  onRetry,
  onSearchWeb,
}: {
  turn: Turn;
  onRate: (turnKey: string, historyId: string, rating: Rating) => void;
  onRetry: () => void;
  onSearchWeb: () => void;
}) {
  const [showSources, setShowSources] = useState(false);
  const a = turn.answer;

  return (
    <div className="space-y-4">
      <div className="flex justify-end">
        <div className="max-w-[85%] whitespace-pre-wrap rounded-[16px] rounded-br-[4px] bg-surface-subtle px-4 py-2.5 text-sm text-primary">
          {turn.question}
        </div>
      </div>

      <div className="text-sm leading-relaxed text-primary">
        {turn.pending && !turn.streaming && (
          <p className="flex items-center gap-2 text-secondary">
            <Loader2 size={14} className="animate-spin text-intelligence-accent" />
            Searching your knowledge…
          </p>
        )}

        {turn.pending && turn.streaming && (
          <div>
            <p className="whitespace-pre-wrap">
              <CitedAnswer content={turn.streaming} />
              <span className="ml-0.5 inline-block h-4 w-1.5 animate-pulse bg-intelligence-accent align-text-bottom" />
            </p>
            <p className="mt-2 flex items-center gap-1.5 text-[11px] text-muted">
              <ShieldCheck size={12} /> Checking every claim against its source…
            </p>
          </div>
        )}

        {turn.error && (
          <div className="space-y-2">
            <Notice kind="error">{turn.error}</Notice>
            <Button variant="secondary" size="sm" onClick={onRetry}>
              Try again
            </Button>
          </div>
        )}

        {a && (
          <div className="space-y-3">
            <div className="whitespace-pre-wrap">
              <CitedAnswer content={a.answer} evidence={a.evidence} />
            </div>
            <MemoryContext context={a.context} />

            {/* A reopened turn has citations, not evidence: show the items it
                was grounded in so the thread still says what it drew on. */}
            {a.citations && a.citations.length > 0 && (
              <div className="flex flex-wrap items-center gap-x-3 gap-y-1 text-xs">
                <span className="text-muted">Grounded in</span>
                {a.citations.map((c, i) => (
                  <Link
                    key={c.document_id || i}
                    href={c.url || `/knowledge/${encodeURIComponent(c.document_id)}`}
                    className="font-semibold text-action-primary hover:underline"
                  >
                    {c.title || c.document_id}
                  </Link>
                ))}
              </div>
            )}

            {a.insufficient_evidence && turn.sources !== 'web' && (
              <div className="flex flex-wrap items-center gap-2 rounded-[12px] border border-hairline bg-surface-subtle px-3 py-2 text-[13px] text-secondary">
                <Info size={14} className="shrink-0" />
                Not enough in your knowledge to answer this.
                <Button variant="ghost" size="sm" icon={<Globe size={13} />} onClick={onSearchWeb}>
                  Search the web instead
                </Button>
              </div>
            )}

            <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-xs text-secondary">
              {a.evidence.length > 0 && (
                <button
                  type="button"
                  onClick={() => setShowSources((v) => !v)}
                  aria-expanded={showSources}
                  className="flex items-center gap-1 font-semibold hover:text-primary"
                >
                  {showSources ? <ChevronUp size={13} /> : <ChevronDown size={13} />}
                  {a.evidence.length} source{a.evidence.length === 1 ? '' : 's'}
                </button>
              )}
              {!turn.fromHistory && <span>{Math.round(a.confidence * 100)}% confidence</span>}
              {a.history_id && (
                <Link
                  href={`/trust?explain=${encodeURIComponent(a.history_id)}`}
                  className="font-semibold text-action-primary hover:underline"
                >
                  Why this answer?
                </Link>
              )}
              {a.history_id && (
                <span className="ml-auto flex items-center gap-1">
                  {turn.feedback ? (
                    <span className="flex items-center gap-1 text-secondary">
                      <CheckCircle2 size={13} /> Thanks for the feedback
                    </span>
                  ) : (
                    <>
                      <span className="mr-1">Helpful?</span>
                      <FeedbackButton label="Helpful" onClick={() => onRate(turn.key, a.history_id, 'thumbs_up')}>
                        <ThumbsUp size={13} />
                      </FeedbackButton>
                      <FeedbackButton label="Not helpful" onClick={() => onRate(turn.key, a.history_id, 'thumbs_down')}>
                        <ThumbsDown size={13} />
                      </FeedbackButton>
                    </>
                  )}
                </span>
              )}
            </div>

            {showSources && a.evidence.length > 0 && (
              <ol className="space-y-2">
                {a.evidence.map((ev, i) => {
                  // Prefer the API's own link; fall back to one built from the
                  // document id for payloads predating the url field.
                  const href = ev.url || (ev.document_id ? `/knowledge/${encodeURIComponent(ev.document_id)}` : undefined);
                  return (
                    <li key={ev.chunk_id} className="rounded-[12px] border border-hairline bg-surface px-3 py-2.5">
                      <div className="flex items-center justify-between gap-3 text-[11px] text-muted">
                        <span className="min-w-0 truncate font-semibold text-secondary">
                          {ev.title && href ? (
                            <Link href={href} className="hover:text-action-primary hover:underline">
                              {ev.title}
                            </Link>
                          ) : (
                            `Source ${i + 1}`
                          )}
                        </span>
                        {ev.final_score != null && <span className="shrink-0">{Math.round(ev.final_score * 100)}% match</span>}
                      </div>
                      {ev.source && <p className="mt-1 text-[11px] text-muted">{sourceLine(ev.source)}</p>}
                      {ev.text && <p className="mt-1 line-clamp-3 text-[13px] text-secondary">&ldquo;{ev.text}&rdquo;</p>}
                      <div className="mt-1 flex flex-wrap gap-x-3">
                        {href && (
                          <Link
                            href={href}
                            className="inline-block text-[11px] font-semibold text-action-primary hover:underline"
                          >
                            Open source
                          </Link>
                        )}
                        {ev.source?.url && (
                          <a
                            href={ev.source.url}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="inline-block text-[11px] font-semibold text-action-primary hover:underline"
                          >
                            Open in {providerLabel(ev.source.provider)}
                          </a>
                        )}
                      </div>
                    </li>
                  );
                })}
              </ol>
            )}
          </div>
        )}
      </div>
    </div>
  );
}

function FeedbackButton({ label, onClick, children }: { label: string; onClick: () => void; children: React.ReactNode }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      onClick={onClick}
      className={cn(
        'flex h-7 w-7 items-center justify-center rounded-full border border-hairline text-secondary transition hover:border-hairline-strong hover:text-primary',
      )}
    >
      {children}
    </button>
  );
}
