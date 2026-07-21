'use client';

import { useState } from 'react';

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
export function QuizRunner({ questions, onDone, onAnswer }: {
  questions: RunnerQuestion[];
  onDone: () => void;
  onAnswer?: (questionId: string, correct: boolean) => void;
}) {
  const [index, setIndex] = useState(0);
  const [picked, setPicked] = useState<number | null>(null);
  const [score, setScore] = useState(0);
  const [finished, setFinished] = useState(false);

  const q = questions[index];

  const next = () => {
    const correct = picked === q.correct_index;
    if (correct) setScore(s => s + 1);
    onAnswer?.(q.id, correct);
    if (index + 1 < questions.length) {
      setIndex(i => i + 1);
      setPicked(null);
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
        {q.options.map((opt, i) => (
          <button
            key={i}
            onClick={() => setPicked(i)}
            className={`w-full text-left px-4 py-2.5 rounded-lg border text-sm transition ${
              picked === i
                ? 'border-ink-1000 dark:border-paper-0 bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0 font-semibold'
                : 'border-ink-150 dark:border-ink-700 text-ink-700 dark:text-ink-150 hover:border-ink-500'
            }`}
          >
            {opt}
          </button>
        ))}
      </div>
      <div className="flex justify-end">
        <button
          onClick={next}
          disabled={picked === null}
          className="px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-bold disabled:opacity-40 transition"
        >
          {index + 1 < questions.length ? 'Next' : 'Finish'}
        </button>
      </div>
    </div>
  );
}
export default QuizRunner;
