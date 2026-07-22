'use client';

import { useState } from 'react';
import { Check, Loader2, Sparkles, X } from 'lucide-react';

export interface RunnerQuestion {
  id: string;
  question: string;
  options: string[];
  correct_index: number;
}

// onAnswer, when provided, receives each answered question — the signed-in
// quiz surfaces use it to record the answer into the spaced-repetition
// schedule. The public shared-quiz page passes nothing: an anonymous
// challenge run must not touch the owner's review state.
//
// coach, when provided, fetches a short AI explanation for the just-answered
// question — the "personal learning assistant" layer (session PE follow-up
// item 7). Also owner-only, same reason as onAnswer.
export function QuizRunner({ questions, onDone, onAnswer, coach }: {
  questions: RunnerQuestion[];
  onDone: () => void;
  onAnswer?: (questionId: string, correct: boolean) => void;
  coach?: (questionId: string, chosenIndex: number, correct: boolean) => Promise<string>;
}) {
  const [index, setIndex] = useState(0);
  const [picked, setPicked] = useState<number | null>(null);
  const [revealed, setRevealed] = useState(false);
  const [feedback, setFeedback] = useState('');
  const [feedbackLoading, setFeedbackLoading] = useState(false);
  const [score, setScore] = useState(0);
  const [finished, setFinished] = useState(false);

  const q = questions[index];

  const submit = () => {
    if (picked === null) return;
    const correct = picked === q.correct_index;
    if (correct) setScore(s => s + 1);
    onAnswer?.(q.id, correct);
    setRevealed(true);
    if (coach) {
      setFeedbackLoading(true);
      coach(q.id, picked, correct)
        .then(setFeedback)
        .catch(() => setFeedback(''))
        .finally(() => setFeedbackLoading(false));
    }
  };

  const next = () => {
    if (index + 1 < questions.length) {
      setIndex(i => i + 1);
      setPicked(null);
      setRevealed(false);
      setFeedback('');
    } else {
      setFinished(true);
    }
  };

  if (finished) {
    return (
      <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 py-16 flex flex-col items-center gap-3 text-center">
        <p className="text-2xl font-bold text-ink-1000 dark:text-paper-0">{score} / {questions.length}</p>
        <p className="text-sm text-ink-500">Quiz complete.</p>
        <button onClick={onDone} className="mt-2 px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-semibold">
          Done
        </button>
      </div>
    );
  }

  return (
    <div className="rounded-xl border border-ink-150 dark:border-ink-700 bg-paper-0 dark:bg-ink-900 p-6 space-y-5">
      <p className="text-xs font-semibold text-ink-500">Question {index + 1} of {questions.length}</p>
      <p className="text-base font-semibold text-ink-1000 dark:text-paper-0">{q.question}</p>
      <div className="space-y-2">
        {q.options.map((opt, i) => {
          const isCorrect = revealed && i === q.correct_index;
          const isWrongPick = revealed && i === picked && picked !== q.correct_index;
          return (
            <button
              key={i}
              onClick={() => !revealed && setPicked(i)}
              disabled={revealed}
              className={`w-full flex items-center justify-between gap-2 text-left px-4 py-2.5 rounded-lg border text-sm transition ${
                isCorrect
                  ? 'border-success bg-success/10 text-ink-1000 dark:text-paper-0 font-semibold'
                  : isWrongPick
                  ? 'border-error bg-error/10 text-ink-1000 dark:text-paper-0 font-semibold'
                  : picked === i
                  ? 'border-ink-1000 dark:border-paper-0 bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0 font-semibold'
                  : 'border-ink-150 dark:border-ink-700 text-ink-700 dark:text-ink-150 hover:border-ink-500'
              }`}
            >
              {opt}
              {isCorrect && <Check size={15} className="text-success shrink-0" />}
              {isWrongPick && <X size={15} className="text-error shrink-0" />}
            </button>
          );
        })}
      </div>

      {revealed && (
        <div className="rounded-lg border border-ink-075 dark:border-ink-700 bg-ink-075/50 dark:bg-ink-700/30 p-3.5 flex gap-2.5">
          <Sparkles size={14} className="text-violet shrink-0 mt-0.5" />
          {feedbackLoading ? (
            <span className="flex items-center gap-2 text-xs text-ink-500">
              <Loader2 size={12} className="animate-spin" /> Thinking…
            </span>
          ) : (
            <p className="text-xs leading-relaxed text-ink-700 dark:text-ink-150">
              {feedback || (picked === q.correct_index ? 'Correct!' : 'Not quite — check the highlighted answer above.')}
            </p>
          )}
        </div>
      )}

      <div className="flex justify-end">
        {!revealed ? (
          <button
            onClick={submit}
            disabled={picked === null}
            className="px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-bold disabled:opacity-40 transition"
          >
            Submit
          </button>
        ) : (
          <button
            onClick={next}
            className="px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-bold transition"
          >
            {index + 1 < questions.length ? 'Next' : 'Finish'}
          </button>
        )}
      </div>
    </div>
  );
}
export default QuizRunner;
