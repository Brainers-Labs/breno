'use client';

import { useCallback, useEffect, useState } from 'react';
import Link from 'next/link';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { BookOpenCheck, Loader2, Play, TrendingDown } from 'lucide-react';
import { QuizRunner } from '@/components/cards/quiz-runner';

interface DueQuestion {
  id: string;
  question: string;
  options: string[];
  correct_index: number;
  difficulty: string;
  doc_id: string;
  doc_title: string;
  ease_factor: number;
}

// SM-2 starts every question at 2.5; a wrong answer drops it. Below this,
// a document's due questions are trending toward "struggling with this",
// not just "due for review" — the "weak topics" personalization signal.
const WEAK_EASE_THRESHOLD = 2.0;

// Review — the spaced-repetition session. Pulls every question due today
// across the whole library and runs them through the same quiz runner a
// single card uses; each answer feeds the SM-2 schedule, so finishing a
// session is what pushes these questions back out into the future.
export default function ReviewPage() {
  const [questions, setQuestions] = useState<DueQuestion[]>([]);
  const [state, setState] = useState<'loading' | 'empty' | 'ready' | 'running' | 'done'>('loading');

  const load = useCallback(() => {
    setState('loading');
    fetch('/api/quiz/due')
      .then(r => r.json())
      .then(d => {
        const qs: DueQuestion[] = d.data?.questions ?? [];
        setQuestions(qs);
        setState(qs.length > 0 ? 'ready' : 'empty');
      })
      .catch(() => setState('empty'));
  }, []);

  useEffect(() => { load(); }, [load]);

  const recordAnswer = (questionId: string, correct: boolean) => {
    void fetch(`/api/quiz/questions/${questionId}/review`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ correct }),
    });
  };

  // The documents represented in today's session, for the "what am I
  // reviewing" list — deduplicated, weakest (lowest average ease factor)
  // first, so struggling topics surface ahead of merely-due ones.
  const docs = questions
    .reduce<{ id: string; title: string; count: number; totalEase: number }[]>((acc, q) => {
      const existing = acc.find(d => d.id === q.doc_id);
      if (existing) { existing.count++; existing.totalEase += q.ease_factor; }
      else acc.push({ id: q.doc_id, title: q.doc_title, count: 1, totalEase: q.ease_factor });
      return acc;
    }, [])
    .map(d => ({ ...d, avgEase: d.totalEase / d.count }))
    .sort((a, b) => a.avgEase - b.avgEase);

  return (
    <DashboardLayout title="Review">
      <div className="max-w-2xl mx-auto">
        <div className="mb-6">
          <h1 className="text-2xl font-bold text-ink-1000 dark:text-paper-0">Review</h1>
          <p className="text-sm text-ink-500 mt-1">
            Questions come back right before you&rsquo;d forget them — answer them to push them further out.
          </p>
        </div>

        {state === 'loading' && (
          <div className="py-16 flex flex-col items-center gap-3 text-ink-500">
            <Loader2 size={24} className="animate-spin" />
            <p className="text-sm">Checking what&rsquo;s due&hellip;</p>
          </div>
        )}

        {state === 'empty' && (
          <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 py-16 flex flex-col items-center gap-3 text-center">
            <BookOpenCheck size={22} className="text-success" />
            <p className="text-sm font-semibold text-ink-1000 dark:text-paper-0">Nothing due today</p>
            <p className="text-xs text-ink-500 max-w-xs">
              Take a quiz on any item in your <Link href="/library" className="underline">library</Link> and its questions
              enter the review rotation automatically.
            </p>
          </div>
        )}

        {state === 'ready' && (
          <div className="space-y-4">
            <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 p-5">
              <p className="text-sm font-bold text-ink-1000 dark:text-paper-0">
                {questions.length} question{questions.length === 1 ? '' : 's'} due
              </p>
              <p className="text-xs text-ink-500 mt-0.5">
                From {docs.length} item{docs.length === 1 ? '' : 's'} in your library
              </p>
              <button
                onClick={() => setState('running')}
                className="mt-3 flex items-center gap-1.5 px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-bold hover:opacity-90 transition"
              >
                <Play size={14} /> Start Review
              </button>
            </div>

            <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 overflow-hidden">
              {docs.map(d => (
                <Link
                  key={d.id}
                  href={`/library/${d.id}`}
                  className="flex items-center justify-between px-4 py-2.5 border-b border-ink-075 dark:border-ink-700 last:border-0 hover:bg-ink-075/50 dark:hover:bg-ink-700/50 transition"
                >
                  <span className="flex items-center gap-2 min-w-0">
                    <span className="text-sm text-ink-1000 dark:text-paper-0 truncate">{d.title}</span>
                    {d.avgEase < WEAK_EASE_THRESHOLD && (
                      <span title="You've been getting these wrong more often" className="inline-flex items-center gap-1 px-1.5 py-0.5 rounded-md bg-error/10 text-error text-[10px] font-bold shrink-0">
                        <TrendingDown size={10} /> Weak
                      </span>
                    )}
                  </span>
                  <span className="text-xs text-ink-500 shrink-0 ml-3">{d.count} due</span>
                </Link>
              ))}
            </div>
          </div>
        )}

        {state === 'running' && (
          <QuizRunner
            questions={[...questions].sort((a, b) => a.ease_factor - b.ease_factor)}
            onAnswer={recordAnswer}
            onDone={() => { setState('done'); }}
            coach={async (questionId, chosenIndex, correct) => {
              const res = await fetch(`/api/quiz/questions/${questionId}/coach`, {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ chosen_index: chosenIndex, correct }),
              });
              const data = await res.json();
              return data.data?.feedback || '';
            }}
          />
        )}

        {state === 'done' && (
          <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 py-16 flex flex-col items-center gap-3 text-center">
            <BookOpenCheck size={22} className="text-success" />
            <p className="text-sm font-semibold text-ink-1000 dark:text-paper-0">Session complete</p>
            <p className="text-xs text-ink-500 max-w-xs">
              Every answer updated its schedule — these questions will come back when it&rsquo;s time.
            </p>
            <button
              onClick={load}
              className="mt-1 px-4 py-2 rounded-lg border border-ink-150 dark:border-ink-700 text-sm font-semibold text-ink-700 dark:text-ink-150 hover:border-ink-500 transition"
            >
              Check for more
            </button>
          </div>
        )}
      </div>
    </DashboardLayout>
  );
}
