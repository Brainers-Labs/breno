'use client';

import { useEffect, useState } from 'react';
import { useParams } from 'next/navigation';
import { Loader2, Sparkles } from 'lucide-react';
import { LogoMark } from '@/components/brand/Logo';
import { QuizRunner, RunnerQuestion } from '@/components/cards/quiz-runner';

interface SharedQuiz {
  id: string;
  questions: RunnerQuestion[];
}

// Public, unauthenticated "Share Challenge" page — no dashboard chrome. The
// share token is the entire access control (see migration 055); anyone with
// the link can take the quiz.
export default function SharedQuizPage() {
  const params = useParams<{ token: string }>();
  const token = params?.token as string;

  const [quiz, setQuiz] = useState<SharedQuiz | null>(null);
  const [state, setState] = useState<'loading' | 'error' | 'ready' | 'done'>('loading');

  useEffect(() => {
    if (!token) return;
    fetch(`/api/quiz/shared/${token}`)
      .then(r => r.json())
      .then(d => {
        if (d.success === false || !d.data?.questions?.length) {
          setState('error');
          return;
        }
        setQuiz(d.data);
        setState('ready');
      })
      .catch(() => setState('error'));
  }, [token]);

  return (
    <div className="min-h-screen bg-paper-0 dark:bg-ink-1000 flex flex-col items-center px-4 py-10">
      <div className="mb-8">
        <LogoMark size={30} />
      </div>

      <div className="w-full max-w-lg">
        {state === 'loading' && (
          <div className="py-16 flex flex-col items-center gap-3 text-ink-500">
            <Loader2 size={24} className="animate-spin" />
            <p className="text-sm">Loading challenge…</p>
          </div>
        )}

        {state === 'error' && (
          <div className="py-16 flex flex-col items-center gap-2 text-center text-ink-500">
            <p className="text-sm font-semibold text-ink-1000 dark:text-paper-0">This quiz link isn&rsquo;t available</p>
            <p className="text-xs max-w-xs">It may have been revoked, or the card it was made from no longer has one.</p>
          </div>
        )}

        {state === 'ready' && quiz && (
          <>
            <div className="mb-4 flex items-center gap-2 justify-center text-xs font-semibold text-ink-500">
              <Sparkles size={13} className="text-violet" /> Someone shared a quiz with you
            </div>
            <QuizRunner questions={quiz.questions} onDone={() => setState('done')} />
          </>
        )}

        {state === 'done' && (
          <div className="py-16 flex flex-col items-center gap-2 text-center">
            <p className="text-sm font-semibold text-ink-1000 dark:text-paper-0">Nice work.</p>
            <p className="text-xs text-ink-500">You can close this page now.</p>
          </div>
        )}
      </div>
    </div>
  );
}
