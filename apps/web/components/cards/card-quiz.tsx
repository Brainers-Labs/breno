'use client';

import { useCallback, useEffect, useState } from 'react';
import { AlertCircle, Check, ChevronDown, Loader2, Play, Plus, Share2, Sparkles, X } from 'lucide-react';
import { QuizRunner } from './quiz-runner';

interface Question {
  id: string;
  question: string;
  options: string[];
  correct_index: number;
  difficulty: string;
  status: string;
  source: string;
  due_at?: string;
}
interface Quiz {
  id: string;
  questions: Question[];
}

const DIFFICULTY_LABEL: Record<string, string> = { easy: 'Easy', medium: 'Medium', hard: 'Hard' };

// nextDueLabel renders a scheduled question's next review as "In N d" —
// the schedule at a glance, without a full date.
function nextDueLabel(dueAt?: string): string {
  if (!dueAt) return 'Scheduled';
  const days = Math.max(1, Math.round((new Date(dueAt).getTime() - Date.now()) / 86_400_000));
  return `In ${days} d`;
}

function CreateQuestionModal({ docId, onClose, onCreated }: { docId: string; onClose: () => void; onCreated: (q: Quiz) => void }) {
  const [question, setQuestion] = useState('');
  const [options, setOptions] = useState(['', '']);
  const [correctIndex, setCorrectIndex] = useState(0);
  const [difficulty, setDifficulty] = useState('medium');
  const [scheduleForReview, setScheduleForReview] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  const submit = async () => {
    const cleanOptions = options.map(o => o.trim()).filter(Boolean);
    if (!question.trim() || cleanOptions.length < 2) {
      setError('A question and at least two answer options are required.');
      return;
    }
    setSubmitting(true);
    setError('');
    try {
      const res = await fetch(`/api/documents/${docId}/quiz/questions`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          question: question.trim(),
          options: cleanOptions,
          correct_index: Math.min(correctIndex, cleanOptions.length - 1),
          difficulty,
          schedule_for_review: scheduleForReview,
        }),
      });
      const data = await res.json();
      if (res.ok) {
        onCreated(data.data);
        onClose();
      } else {
        setError(data.error?.message || 'Could not create the question.');
      }
    } catch {
      setError('Network error. Try again.');
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="fixed inset-0 z-modal bg-brand-deep/40 backdrop-blur-sm flex items-start justify-center pt-20 px-4" onClick={onClose}>
      <div className="w-full max-w-lg bg-surface border border-hairline rounded-2xl shadow-2xl overflow-hidden" onClick={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between px-6 pt-5 pb-3">
          <h2 className="text-lg font-bold text-primary">Create Question</h2>
          <button onClick={onClose} aria-label="Close" className="h-8 w-8 flex items-center justify-center rounded-full text-secondary hover:bg-surface-subtle transition">
            <X size={16} />
          </button>
        </div>

        <div className="px-6 space-y-4 max-h-[60vh] overflow-y-auto">
          <div>
            <label className="text-[10px] font-bold uppercase tracking-wider text-secondary">Question type</label>
            <div className="mt-1.5 flex items-center justify-between px-3 py-2 rounded-lg border border-hairline text-sm text-secondary">
              Multiple Choice <ChevronDown size={14} className="text-secondary" />
            </div>
          </div>

          <div>
            <label className="text-[10px] font-bold uppercase tracking-wider text-secondary">Question</label>
            <textarea
              value={question}
              onChange={(e) => setQuestion(e.target.value)}
              placeholder="What do you want to ask?"
              rows={2}
              className="mt-1.5 w-full px-3 py-2 rounded-lg border border-hairline bg-transparent text-sm outline-none text-primary placeholder:text-secondary resize-none focus:border-hairline-strong"
            />
          </div>

          <div>
            <label className="text-[10px] font-bold uppercase tracking-wider text-secondary">Answer options — select the correct one</label>
            <div className="mt-1.5 space-y-2">
              {options.map((opt, i) => (
                <div key={i} className="flex items-center gap-2">
                  <button
                    onClick={() => setCorrectIndex(i)}
                    aria-label={`Mark option ${i + 1} correct`}
                    className={`h-4 w-4 shrink-0 rounded-full border-2 flex items-center justify-center ${
                      correctIndex === i ? 'border-action-primary' : 'border-hairline-strong'
                    }`}
                  >
                    {correctIndex === i && <Check size={10} className="text-action-primary" />}
                  </button>
                  <input
                    value={opt}
                    onChange={(e) => setOptions(prev => prev.map((o, idx) => (idx === i ? e.target.value : o)))}
                    placeholder={`Option ${i + 1}`}
                    className="flex-1 px-3 py-1.5 rounded-lg border border-hairline bg-transparent text-sm outline-none text-primary placeholder:text-secondary focus:border-hairline-strong"
                  />
                  {options.length > 2 && (
                    <button
                      onClick={() => { setOptions(prev => prev.filter((_, idx) => idx !== i)); if (correctIndex >= i && correctIndex > 0) setCorrectIndex(c => c - 1); }}
                      aria-label="Remove option"
                      className="text-secondary hover:text-primary transition"
                    >
                      <X size={14} />
                    </button>
                  )}
                </div>
              ))}
              {options.length < 6 && (
                <button
                  onClick={() => setOptions(prev => [...prev, ''])}
                  className="flex items-center gap-1.5 text-xs font-semibold text-secondary hover:text-primary transition"
                >
                  <Plus size={13} /> Add option
                </button>
              )}
            </div>
          </div>

          <div className="flex items-center gap-4">
            <div className="flex-1">
              <label className="text-[10px] font-bold uppercase tracking-wider text-secondary">Difficulty</label>
              <select
                value={difficulty}
                onChange={(e) => setDifficulty(e.target.value)}
                className="mt-1.5 w-full px-3 py-2 rounded-lg border border-hairline bg-transparent text-sm outline-none text-primary"
              >
                <option value="easy">Easy</option>
                <option value="medium">Medium</option>
                <option value="hard">Hard</option>
              </select>
            </div>
          </div>

          <label className="flex items-center justify-between py-2 border-t border-hairline cursor-pointer">
            <span className="text-sm text-secondary">Schedule for review</span>
            <button
              onClick={() => setScheduleForReview(v => !v)}
              className={`h-5 w-9 rounded-full transition relative ${scheduleForReview ? 'bg-action-primary' : 'bg-surface-subtle'}`}
            >
              <span className={`absolute top-0.5 h-4 w-4 rounded-full bg-surface transition-transform ${scheduleForReview ? 'translate-x-4' : 'translate-x-0.5'}`} />
            </button>
          </label>

          {error && (
            <p className="text-xs text-secondary flex items-center gap-1.5">
              <AlertCircle size={13} className="shrink-0" /> {error}
            </p>
          )}
        </div>

        <div className="flex items-center justify-end gap-2 px-6 py-4 mt-2 border-t border-hairline">
          <button onClick={onClose} className="px-4 py-2 rounded-lg text-sm font-semibold text-secondary hover:bg-surface-subtle transition">Cancel</button>
          <button
            onClick={submit}
            disabled={submitting}
            className="flex items-center gap-1.5 px-4 py-2 rounded-lg bg-action-primary text-action-primary-text text-sm font-bold disabled:opacity-40 hover:bg-action-primary-hover transition"
          >
            {submitting ? <Loader2 size={14} className="animate-spin" /> : <Plus size={14} />} Create
          </button>
        </div>
      </div>
    </div>
  );
}

export function CardQuiz({ docId }: { docId: string }) {
  const [quiz, setQuiz] = useState<Quiz | null>(null);
  const [state, setState] = useState<'loading' | 'empty' | 'ready' | 'no-content'>('loading');
  const [generating, setGenerating] = useState(false);
  const [showCreate, setShowCreate] = useState(false);
  const [running, setRunning] = useState(false);
  const [shareMsg, setShareMsg] = useState('');

  const load = useCallback(() => {
    fetch(`/api/documents/${docId}/quiz`)
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setState(d.error?.code === 'NO_CONTENT' ? 'no-content' : 'empty');
          return;
        }
        setQuiz(d.data);
        setState('ready');
      })
      .catch(() => setState('empty'));
  }, [docId]);

  useEffect(() => { load(); }, [load]);

  const generate = async (count: number) => {
    setGenerating(true);
    try {
      const res = await fetch(`/api/documents/${docId}/quiz/generate`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ count }),
      });
      const data = await res.json();
      if (res.ok) {
        setQuiz(data.data);
        setState('ready');
      } else if (data.error?.code === 'NO_CONTENT') {
        setState('no-content');
      }
    } finally {
      setGenerating(false);
    }
  };

  const shareChallenge = async () => {
    setShareMsg('');
    const res = await fetch(`/api/documents/${docId}/quiz/share`, { method: 'POST' });
    const data = await res.json();
    if (res.ok && data.data?.url) {
      try {
        await navigator.clipboard.writeText(data.data.url);
        setShareMsg('Link copied to clipboard');
      } catch {
        setShareMsg(data.data.url);
      }
      setTimeout(() => setShareMsg(''), 3000);
    }
  };

  if (state === 'loading') {
    return (
      <div className="py-16 flex flex-col items-center gap-3 text-secondary">
        <Loader2 size={24} className="animate-spin" />
        <p className="text-sm">Loading quiz…</p>
      </div>
    );
  }

  if (state === 'no-content') {
    return (
      <div className="py-16 flex flex-col items-center gap-2 text-center text-secondary">
        <p className="text-sm font-semibold text-primary">This item is still being read</p>
        <p className="text-xs max-w-xs">A quiz generates from the item's summary — check back once processing finishes.</p>
      </div>
    );
  }

  if (state === 'empty') {
    return (
      <div className="rounded-xl border border-hairline bg-surface py-16 flex flex-col items-center gap-3 text-center">
        <Sparkles size={22} className="text-brand-lavender" />
        <p className="text-sm font-semibold text-primary">No quiz yet</p>
        <p className="text-xs text-secondary max-w-xs">Generate multiple-choice questions from this item's summary.</p>
        <button
          onClick={() => generate(5)}
          disabled={generating}
          className="mt-1 flex items-center gap-1.5 px-4 py-2 rounded-lg bg-action-primary text-action-primary-text text-sm font-bold disabled:opacity-40 hover:bg-action-primary-hover transition"
        >
          {generating ? <Loader2 size={14} className="animate-spin" /> : <Sparkles size={14} />} Generate Quiz
        </button>
      </div>
    );
  }

  if (!quiz) return null;

  if (running) {
    return (
      <QuizRunner
        questions={quiz.questions}
        onDone={() => { setRunning(false); load(); }}
        onAnswer={(questionId, correct) => {
          // Fire-and-forget: every answer feeds the spaced-repetition
          // schedule; a lost request just means one uncounted review.
          void fetch(`/api/quiz/questions/${questionId}/review`, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ correct }),
          });
        }}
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
    );
  }

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-hairline bg-surface p-5">
        <p className="text-sm font-bold text-primary">Quiz Ready</p>
        <p className="text-xs text-secondary mt-0.5">{quiz.questions.length} question{quiz.questions.length === 1 ? '' : 's'}</p>
        <div className="mt-3 flex items-center gap-2">
          <button onClick={shareChallenge} className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg border border-hairline text-xs font-semibold text-secondary hover:border-hairline-strong transition">
            <Share2 size={13} /> Share Challenge
          </button>
          <button onClick={() => setRunning(true)} className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg bg-action-primary text-action-primary-text text-xs font-bold hover:bg-action-primary-hover transition">
            <Play size={13} /> Start Quiz
          </button>
        </div>
        {shareMsg && <p className="mt-2 text-xs font-medium text-secondary flex items-center gap-1"><Check size={12} /> {shareMsg}</p>}
      </div>

      {generating && (
        <div className="rounded-xl border border-hairline bg-surface p-4">
          <p className="text-xs font-semibold text-primary">Generating New Questions</p>
          <p className="text-xs text-secondary mt-0.5">AI is creating additional questions for your quiz…</p>
          <div className="mt-2.5 h-1 rounded-full bg-surface-subtle overflow-hidden">
            <div className="h-full w-2/5 rounded-full bg-gradient-intelligence animate-pulse" />
          </div>
        </div>
      )}

      <div className="rounded-xl border border-hairline bg-surface overflow-hidden">
        <div className="flex items-center gap-2 px-4 py-2.5 border-b border-hairline">
          <button onClick={() => generate(3)} disabled={generating} className="flex items-center gap-1.5 text-xs font-semibold text-secondary hover:text-primary disabled:opacity-40 transition">
            <Sparkles size={12} /> Generate
          </button>
          <button onClick={() => setShowCreate(true)} className="flex items-center gap-1.5 text-xs font-semibold text-secondary hover:text-primary transition">
            <Plus size={12} /> Create
          </button>
        </div>
        <table className="w-full text-sm">
          <thead>
            <tr className="text-[10px] uppercase tracking-wider text-secondary border-b border-hairline">
              <th className="text-left font-bold px-4 py-2">Question</th>
              <th className="text-left font-bold px-4 py-2 w-24">Type</th>
              <th className="text-left font-bold px-4 py-2 w-24">Difficulty</th>
              <th className="text-left font-bold px-4 py-2 w-20">Status</th>
            </tr>
          </thead>
          <tbody>
            {quiz.questions.map(q => (
              <tr key={q.id} className="border-b border-hairline last:border-0">
                <td className="px-4 py-2.5 text-primary">{q.question}</td>
                <td className="px-4 py-2.5 text-secondary">MC</td>
                <td className="px-4 py-2.5">
                  <span className="px-2 py-0.5 rounded-md border border-hairline text-[11px] font-semibold text-secondary">
                    {DIFFICULTY_LABEL[q.difficulty] || q.difficulty}
                  </span>
                </td>
                <td className="px-4 py-2.5">
                  <span className="px-2 py-0.5 rounded-md text-[11px] font-semibold bg-surface-subtle text-secondary inline-flex items-center gap-1">
                    {q.status === 'due' && <AlertCircle size={11} className="shrink-0" />}
                    {q.status === 'scheduled' ? nextDueLabel(q.due_at) : q.status === 'due' ? 'Due' : 'New'}
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      {showCreate && (
        <CreateQuestionModal
          docId={docId}
          onClose={() => setShowCreate(false)}
          onCreated={(q) => setQuiz(q)}
        />
      )}
    </div>
  );
}
export default CardQuiz;
