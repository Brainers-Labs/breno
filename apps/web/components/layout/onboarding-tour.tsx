'use client';

import { useState, type ComponentType } from 'react';
import {
  Bell,
  Bot,
  Check,
  ChevronLeft,
  ChevronRight,
  LayoutGrid,
  MessageSquare,
  Network,
  Plug,
  Sparkles,
  Users,
  Video,
  X,
} from 'lucide-react';
import { useAuth } from '@/contexts/auth-context';

interface Step {
  icon: ComponentType<{ size?: number; className?: string }>;
  title: string;
  body: string;
}

const PERSONAL_STEPS: Step[] = [
  {
    icon: Sparkles,
    title: 'Welcome to Arvix',
    body: "Arvix is your second brain — it captures, connects, and recalls what you save, and answers with real citations instead of guesses. This is a quick tour of what's here.",
  },
  {
    icon: LayoutGrid,
    title: 'Library',
    body: 'Save articles, videos, podcasts, PDFs, or your own notes. Each one is automatically summarized, made searchable, and chat-ready within moments.',
  },
  {
    icon: MessageSquare,
    title: 'Ask Arvix',
    body: 'Chat with your knowledge — every claim is cited back to the source. Ask Arvix can also search the live web when your own library doesn’t have the answer. Past conversations are saved in the expandable sidebar (the chevron at the bottom of the rail).',
  },
  {
    icon: Network,
    title: 'Knowledge Map',
    body: 'See how everything you’ve saved connects — people, topics, and documents linked automatically as your library grows.',
  },
  {
    icon: Bot,
    title: 'Agent Runtime',
    body: 'Hand off real work: research and write a downloadable report, quiz yourself on a topic, or set a reminder that pings you later. Give any agent a one-line goal on the Agents page and watch it run.',
  },
  {
    icon: Video,
    title: 'Meetings & Review',
    body: 'Turn a transcript or recording into minutes with action items on the Meetings page. On Review, spaced-repetition quizzes help what you’ve saved actually stick.',
  },
  {
    icon: Bell,
    title: 'Notifications',
    body: 'Reminders and alerts land in the bell icon up top, with a full history page behind it. Settings covers WhatsApp capture, text-to-speech, and your data — export or delete it anytime.',
  },
];

const ORG_STEPS: Step[] = [
  {
    icon: Sparkles,
    title: 'Welcome to Arvix',
    body: "Arvix is your organization's second brain — it captures, connects, and recalls what your team saves, and answers with real citations instead of guesses. This is a quick tour of what's here.",
  },
  {
    icon: LayoutGrid,
    title: 'Documents & Library',
    body: 'Your team’s knowledge base — documents, notes, and captures, automatically summarized and made searchable across the organization.',
  },
  {
    icon: MessageSquare,
    title: 'Ask Arvix',
    body: 'Chat grounded strictly in your organization’s saved knowledge, with every claim cited back to its source — or opt into a live web search when it doesn’t have the answer.',
  },
  {
    icon: Network,
    title: 'Knowledge Map',
    body: 'A live graph of how your organization’s people, documents, and topics connect — built automatically as the library grows.',
  },
  {
    icon: Bot,
    title: 'Agent Runtime',
    body: 'Hand off real work to registered agents: grounded search, cross-document summaries, policy/compliance checks, integration advice, and downloadable reports — give any agent a one-line goal and watch it run.',
  },
  {
    icon: Plug,
    title: 'Connectors',
    body: 'Bring in Slack, Notion, GitHub, Google Drive, Jira, and more from Admin → Connectors, so what your team already uses becomes part of the knowledge base.',
  },
  {
    icon: Users,
    title: 'Admin',
    body: 'Manage members and roles, audit activity, watch usage, and configure providers — all under Admin, permission-gated to the roles that need it.',
  },
];

export function OnboardingTour() {
  const { user, updateUser } = useAuth();
  // Dismissing sets user.onboarding_completed via updateUser (persisted to
  // the stored profile immediately), but that state update lands a tick
  // after this click — this local flag hides the modal instantly rather
  // than waiting on the re-render.
  const [dismissedLocally, setDismissedLocally] = useState(false);
  const [step, setStep] = useState(0);

  const shouldShow = !!user && !user.onboarding_completed && !dismissedLocally;
  if (!shouldShow) return null;

  const steps = user?.account_type === 'personal' ? PERSONAL_STEPS : ORG_STEPS;
  const current = steps[step];
  const Icon = current.icon;
  const isLast = step === steps.length - 1;

  const finish = async () => {
    setDismissedLocally(true);
    updateUser({ onboarding_completed: true });
    try {
      await fetch('/api/profile/onboarding-complete', { method: 'POST' });
    } catch {
      // Best-effort — the stored profile already reflects "seen" locally;
      // a future login re-derives the real server value regardless.
    }
  };

  return (
    <div className="fixed inset-0 z-modal bg-ink-1000/50 backdrop-blur-sm flex items-center justify-center px-4">
      <div className="w-full max-w-md bg-paper-0 dark:bg-ink-900 border border-ink-150 dark:border-ink-700 rounded-2xl shadow-2xl overflow-hidden">
        <div className="flex items-center justify-between px-5 pt-5">
          <div className="flex items-center gap-1.5">
            {steps.map((_, i) => (
              <span
                key={i}
                className={`h-1.5 rounded-full transition-all ${
                  i === step ? 'w-6 bg-violet' : i < step ? 'w-1.5 bg-violet/50' : 'w-1.5 bg-ink-150 dark:bg-ink-700'
                }`}
              />
            ))}
          </div>
          <button
            onClick={finish}
            aria-label="Skip tour"
            className="h-7 w-7 flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
          >
            <X size={14} />
          </button>
        </div>

        <div className="px-6 py-8 flex flex-col items-center text-center gap-4">
          <span className="h-14 w-14 flex items-center justify-center rounded-2xl bg-violet/10 text-violet">
            <Icon size={26} />
          </span>
          <div className="space-y-2">
            <h2 className="text-lg font-bold text-ink-1000 dark:text-paper-0">{current.title}</h2>
            <p className="text-sm text-ink-500 leading-relaxed">{current.body}</p>
          </div>
        </div>

        <div className="flex items-center justify-between gap-3 px-6 pb-6">
          <button
            onClick={() => setStep((s) => Math.max(0, s - 1))}
            disabled={step === 0}
            className="flex items-center gap-1 px-3 py-2 rounded-lg text-xs font-semibold text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 disabled:opacity-0 transition"
          >
            <ChevronLeft size={14} /> Back
          </button>
          <button
            onClick={finish}
            className="text-xs font-semibold text-ink-500 hover:text-ink-1000 dark:hover:text-paper-0 transition"
          >
            Skip
          </button>
          <button
            onClick={() => (isLast ? finish() : setStep((s) => s + 1))}
            className="flex items-center gap-1.5 px-4 py-2 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-xs font-bold hover:opacity-90 transition"
          >
            {isLast ? (
              <>
                <Check size={14} /> Get started
              </>
            ) : (
              <>
                Next <ChevronRight size={14} />
              </>
            )}
          </button>
        </div>
      </div>
    </div>
  );
}
export default OnboardingTour;
