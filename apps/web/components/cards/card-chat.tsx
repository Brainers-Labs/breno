'use client';

import { useEffect, useRef, useState } from 'react';
import { Sparkles, Send, User, Bot, Globe } from 'lucide-react';
import { useAsk, AskAnswer, AskEvidence } from '@/hooks/use-ask';
import { SourceToggle, AskSources } from '@/components/cards/source-toggle';
import { CitedAnswer } from '@/components/ui/cited-answer';

interface ChatMessage {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  streaming?: boolean;
  question?: string;
  insufficientEvidence?: boolean;
  evidence?: AskEvidence[];
}

const STARTERS = ['Concise summary', 'Detailed summary'];

export function CardChat({ docId }: { docId: string }) {
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [input, setInput] = useState('');
  const [sources, setSources] = useState<AskSources>('knowledge');
  const { askStream, asking } = useAsk<AskAnswer>();
  const endRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    endRef.current?.scrollIntoView({ behavior: 'smooth' });
  }, [messages]);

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

    const final = await askStream(
      q,
      undefined,
      effectiveSources === 'knowledge' ? undefined : effectiveSources,
      (chunk) => {
        setMessages((prev) =>
          prev.map((m) => (m.id === assistantId ? { ...m, content: m.content + chunk } : m))
        );
      },
      docId
    );

    setMessages((prev) =>
      prev.map((m) =>
        m.id === assistantId
          ? {
              ...m,
              content: final?.answer || m.content || 'I could not find an answer to that in this item.',
              evidence: final?.evidence,
              insufficientEvidence: effectiveSources === 'knowledge' && !!final?.insufficient_evidence,
              streaming: false,
            }
          : m
      )
    );
  };

  const searchWebInstead = (question: string) => send(question, 'web');

  const empty = messages.length === 0;

  return (
    <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 flex flex-col h-[60vh] min-h-[420px]">
      <div className="flex items-center justify-end px-4 pt-3">
        <SourceToggle value={sources} onChange={setSources} />
      </div>
      <div className="flex-1 min-h-0 overflow-y-auto custom-scrollbar p-5 space-y-4">
        {empty ? (
          <div className="h-full flex flex-col items-center justify-center gap-4 text-center">
            <span className="inline-flex h-11 w-11 items-center justify-center rounded-2xl bg-violet/10 text-violet">
              <Sparkles size={20} />
            </span>
            <div>
              <p className="text-sm font-semibold text-ink-1000 dark:text-paper-0">What would you like to know?</p>
              <p className="text-xs text-ink-500 mt-1">Ask questions or run actions on this item.</p>
            </div>
            <div className="flex flex-wrap justify-center gap-2">
              {STARTERS.map((s) => (
                <button
                  key={s}
                  onClick={() => send(s)}
                  className="text-xs px-3 py-1.5 rounded-full border border-ink-150 dark:border-ink-700 text-ink-700 dark:text-ink-150 hover:border-ink-500 transition"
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
                <div className="h-7 w-7 shrink-0 rounded-full bg-violet/10 text-violet flex items-center justify-center">
                  <Bot size={14} />
                </div>
              )}
              <div className="flex flex-col gap-1.5 max-w-[80%]">
                <div
                  className={`px-3.5 py-2.5 rounded-2xl text-sm leading-relaxed ${
                    msg.role === 'user'
                      ? 'bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 rounded-br-md'
                      : 'bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0 rounded-bl-md'
                  }`}
                >
                  {msg.content ? (
                    <CitedAnswer content={msg.content} evidence={msg.evidence} />
                  ) : msg.streaming ? (
                    <TypingDots />
                  ) : null}
                </div>
                {!msg.streaming && msg.insufficientEvidence && msg.question && (
                  <button
                    onClick={() => searchWebInstead(msg.question!)}
                    className="self-start inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full border border-ink-150 dark:border-ink-700 text-[11px] font-semibold text-ink-700 dark:text-ink-150 hover:border-ink-500 transition"
                  >
                    <Globe size={11} /> Search the web instead?
                  </button>
                )}
              </div>
              {msg.role === 'user' && (
                <div className="h-7 w-7 shrink-0 rounded-full bg-ink-075 dark:bg-ink-700 text-ink-500 flex items-center justify-center">
                  <User size={14} />
                </div>
              )}
            </div>
          ))
        )}
        <div ref={endRef} />
      </div>

      <form
        onSubmit={(e) => { e.preventDefault(); send(input); }}
        className="flex items-center gap-2 border-t border-ink-075 dark:border-ink-700 p-3"
      >
        <input
          type="text"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder="Ask anything…"
          className="flex-1 bg-transparent px-2 py-2 text-sm outline-none text-ink-1000 dark:text-paper-0 placeholder:text-ink-500"
          disabled={asking}
        />
        <button
          type="submit"
          disabled={!input.trim() || asking}
          className="h-8 w-8 flex items-center justify-center rounded-full bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 disabled:opacity-40 transition"
        >
          <Send size={14} />
        </button>
      </form>
    </div>
  );
}
export default CardChat;

const TypingDots = () => (
  <span className="flex gap-1 py-0.5" aria-label="Thinking">
    {[0, 150, 300].map((delay) => (
      <span key={delay} className="h-1.5 w-1.5 bg-ink-500 rounded-full animate-bounce" style={{ animationDelay: `${delay}ms` }} />
    ))}
  </span>
);
