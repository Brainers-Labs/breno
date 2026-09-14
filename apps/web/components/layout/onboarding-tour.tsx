'use client';

import { useEffect, useState, type ComponentType } from 'react';
import {
  Bell,
  Bot,
  BrainCircuit,
  Check,
  ChevronLeft,
  ChevronRight,
  LayoutGrid,
  MessageSquare,
  Network,
  Plug,
  Plus,
  Settings as SettingsIcon,
  Sparkles,
  Users,
  Video,
  BookOpenCheck,
  X,
} from 'lucide-react';
import { useAuth } from '@/contexts/auth-context';
import { computePlacement, type Placement } from '@/lib/coachmark';

interface Step {
  icon: ComponentType<{ size?: number; className?: string }>;
  title: string;
  body: string;
  // CSS selector for the nav item this step is about — undefined means no
  // single item to point at (just the intro), so the card centers instead.
  target?: string;
}

// Every target below is a data-tour attribute, not an href selector — a
// duplicate href (the rail's logo also links to /library) previously made
// the wrong element highlight. Order follows each item's real top-to-bottom
// DOM position (rail: logo, add-content, Library…Review, Portability,
// Settings, Profile; topbar: notification bell) instead of jumping around.
const PERSONAL_STEPS: Step[] = [
  {
    icon: Sparkles,
    title: 'Welcome to Breno',
    body: "Breno is your second brain — it captures, connects, and recalls what you save, and answers with real citations instead of guesses. This is a quick tour of what's here.",
  },
  {
    icon: BrainCircuit,
    title: 'Always learning in the background',
    body: 'Breno keeps working after you close the tab — consolidating what you\'ve saved, surfacing patterns across items, and strengthening the connections between them, so your library gets smarter the more you use it, not just bigger.',
  },
  {
    icon: Plus,
    title: 'Add content',
    body: 'Save a link, video, podcast, PDF, or write a note — this is the one place to start, from anywhere in the app.',
    target: '[data-tour="add-content"]',
  },
  {
    icon: LayoutGrid,
    title: 'Library',
    body: 'Everything you save lands here, automatically summarized, made searchable, and chat-ready within moments.',
    target: '[data-tour="library"]',
  },
  {
    icon: MessageSquare,
    title: 'Ask Breno',
    body: 'Chat with your knowledge, cited back to the source — or search the live web when your library doesn’t have the answer. Past conversations are saved in the expandable sidebar.',
    target: '[data-tour="assistant"]',
  },
  {
    icon: Video,
    title: 'Meetings',
    body: 'Turn a transcript or a recording into a summary, decisions, and action items with owners — and get notified ahead of upcoming meetings pulled from your schedule, not just after they happen.',
    target: '[data-tour="meetings"]',
  },
  {
    icon: Bot,
    title: 'Agent Runtime',
    body: 'Hand off real work: write a downloadable report, quiz yourself, or set a reminder. Give any agent a one-line goal — one-off or on a recurring schedule — and watch it run on its own.',
    target: '[data-tour="agents"]',
  },
  {
    icon: Network,
    title: 'Knowledge Map',
    body: 'See how everything you’ve saved connects — people, topics, and documents linked automatically as your library grows.',
    target: '[data-tour="graph"]',
  },
  {
    icon: BookOpenCheck,
    title: 'Review',
    body: 'Spaced-repetition quizzes on what you’ve saved, so it actually sticks instead of just sitting in the library.',
    target: '[data-tour="review"]',
  },
  {
    icon: SettingsIcon,
    title: 'Settings',
    body: 'WhatsApp capture, text-to-speech, and your data — download or delete it anytime — all live here.',
    target: '[data-tour="settings"]',
  },
  {
    icon: Bell,
    title: 'Notifications',
    body: 'Proactive alerts land here — upcoming meetings, finished agent tasks, and anything else scheduled — with a full history page behind it.',
    target: '[data-tour="notifications"]',
  },
];

const ORG_STEPS: Step[] = [
  {
    icon: Sparkles,
    title: 'Welcome to Breno',
    body: "Breno is your organization's second brain — it captures, connects, and recalls what your team saves, and answers with real citations instead of guesses. This is a quick tour of what's here.",
  },
  {
    icon: BrainCircuit,
    title: 'Always learning in the background',
    body: 'Breno keeps working between sessions — consolidating what the team has saved, surfacing patterns across documents and conversations, and strengthening the connections between them, so the organization\'s knowledge compounds instead of just piling up.',
  },
  {
    icon: Network,
    title: 'Knowledge Map',
    body: 'A live graph of how your organization’s people, documents, and topics connect — built automatically as the library grows.',
    target: '[data-tour="graph"]',
  },
  {
    icon: LayoutGrid,
    title: 'Documents',
    body: 'Your team’s knowledge base — documents, notes, and captures, automatically summarized and made searchable across the organization.',
    target: '[data-tour="documents"]',
  },
  {
    icon: MessageSquare,
    title: 'Ask Breno',
    body: 'Chat grounded strictly in your organization’s saved knowledge, every claim cited back to its source — or opt into a live web search when it doesn’t have the answer.',
    target: '[data-tour="assistant"]',
  },
  {
    icon: Bot,
    title: 'Agent Runtime',
    body: 'Hand off real work to registered agents: grounded search, cross-document summaries, policy checks, integration advice, and downloadable reports — one-off or scheduled to run on a recurring basis.',
    target: '[data-tour="agents"]',
  },
  {
    icon: Users,
    title: 'Admin',
    body: 'Manage members and roles, audit activity, watch usage, and configure providers — permission-gated to the roles that need it.',
    target: '[data-tour="admin-users"]',
  },
  {
    icon: Plug,
    title: 'Connectors',
    body: 'Bring in Slack, Notion, GitHub, Google Drive, Jira, and more, so what your team already uses becomes part of the knowledge base.',
    target: '[data-tour="connectors"]',
  },
  {
    icon: SettingsIcon,
    title: 'Settings',
    body: 'Organization profile, members & access, and SSO configuration all live here.',
    target: '[data-tour="settings"]',
  },
  {
    icon: Bell,
    title: 'Notifications',
    body: 'Proactive alerts land here — upcoming meetings, finished agent tasks, and anything else scheduled — with a full history page behind it.',
    target: '[data-tour="notifications"]',
  },
];

export function OnboardingTour() {
  const { user, updateUser } = useAuth();
  const [dismissedLocally, setDismissedLocally] = useState(false);
  const [shouldShow, setShouldShow] = useState(false);
  const [step, setStep] = useState(0);
  const [placement, setPlacement] = useState<Placement | null>(null);

  useEffect(() => {
    if (!user || user.onboarding_completed || dismissedLocally) {
      setShouldShow(false);
      return;
    }

    try {
      const alreadyCompletedLocal = localStorage.getItem('breno_onboarding_completed') === '1';
      const alreadyShownThisSession = sessionStorage.getItem('breno_onboarding_shown') === '1';
      const firstLoginPending = sessionStorage.getItem('breno_first_login_pending') === '1';

      if (!alreadyCompletedLocal && !alreadyShownThisSession && firstLoginPending) {
        setShouldShow(true);
        // Mark as shown immediately so navigating to another page won't re-trigger it
        sessionStorage.setItem('breno_onboarding_shown', '1');
        sessionStorage.removeItem('breno_first_login_pending');
      } else {
        setShouldShow(false);
      }
    } catch {
      setShouldShow(false);
    }
  }, [user, dismissedLocally]);

  // Voluntary replay listener (e.g. from Settings)
  useEffect(() => {
    const handleReplay = () => {
      setDismissedLocally(false);
      setStep(0);
      setShouldShow(true);
    };
    window.addEventListener('replay-onboarding', handleReplay);
    return () => window.removeEventListener('replay-onboarding', handleReplay);
  }, []);

  const steps = user?.account_type === 'personal' ? PERSONAL_STEPS : ORG_STEPS;
  const current = steps[step];

  // Reposition on step change, and on resize/scroll so a coachmark stays
  // glued to its target rather than pointing at empty space.
  useEffect(() => {
    if (!shouldShow || !current) return;
    const reposition = () => {
      const target = current.target ? document.querySelector(current.target) : null;
      setPlacement(computePlacement(target));
    };
    reposition();
    window.addEventListener('resize', reposition);
    window.addEventListener('scroll', reposition, true);
    return () => {
      window.removeEventListener('resize', reposition);
      window.removeEventListener('scroll', reposition, true);
    };
  }, [shouldShow, current, step]);

  if (!shouldShow || !placement) return null;

  const Icon = current.icon;
  const isLast = step === steps.length - 1;

  const finish = async () => {
    setDismissedLocally(true);
    setShouldShow(false);
    try {
      localStorage.setItem('breno_onboarding_completed', '1');
      sessionStorage.setItem('breno_onboarding_shown', '1');
      sessionStorage.removeItem('breno_first_login_pending');
    } catch {
      /* ignore */
    }
    updateUser({ onboarding_completed: true });
    try {
      await fetch('/api/profile/onboarding-complete', { method: 'POST' });
    } catch {
      // Best-effort — the stored profile already reflects "seen" locally;
      // a future login re-derives the real server value regardless.
    }
  };

  return (
    <div className="fixed inset-0 z-modal">
      {/* Click-catcher: blocks interaction with the page underneath so the
          highlighted nav item can't be clicked away from mid-tour, without a
          full dim overlay hiding it — the highlight box's own shadow (below)
          handles the dimming everywhere except the target itself. */}
      <div className={`absolute inset-0 ${placement.highlight ? '' : 'bg-ink-1000/50 backdrop-blur-sm'}`} />

      {placement.highlight && (
        <div
          className="absolute rounded-xl border-2 border-violet transition-all duration-300 pointer-events-none"
          style={{
            top: placement.highlight.top,
            left: placement.highlight.left,
            width: placement.highlight.width,
            height: placement.highlight.height,
            boxShadow: '0 0 0 9999px rgba(17,17,17,0.55)',
          }}
        />
      )}

      <div
        className="absolute w-fit max-w-[320px] min-w-[240px] bg-paper-0 dark:bg-ink-900 border border-ink-150 dark:border-ink-700 rounded-2xl shadow-2xl overflow-hidden transition-all duration-300"
        style={{
          top: placement.top,
          left: placement.left,
          // No target (the intro step) centers the card on its own middle,
          // not its top-left corner — everything else is already anchored to
          // a measured rect, so no transform there.
          transform: placement.highlight ? undefined : 'translate(-50%, -50%)',
        }}
      >
        <div className="flex items-center justify-between px-4 pt-4">
          <div className="flex items-center gap-1">
            {steps.map((_, i) => (
              <span
                key={i}
                className={`h-1.5 rounded-full transition-all ${
                  i === step ? 'w-5 bg-violet' : i < step ? 'w-1.5 bg-violet/50' : 'w-1.5 bg-ink-150 dark:bg-ink-700'
                }`}
              />
            ))}
          </div>
          <button
            onClick={finish}
            aria-label="Skip tour"
            className="h-6 w-6 flex items-center justify-center rounded-full text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition shrink-0"
          >
            <X size={13} />
          </button>
        </div>

        <div className="px-5 py-5 flex items-start gap-3">
          <span className="h-9 w-9 shrink-0 flex items-center justify-center rounded-xl bg-violet/10 text-violet">
            <Icon size={18} />
          </span>
          <div className="space-y-1 min-w-0">
            <h2 className="text-sm font-bold text-ink-1000 dark:text-paper-0">{current.title}</h2>
            <p className="text-xs text-ink-500 leading-relaxed">{current.body}</p>
          </div>
        </div>

        <div className="flex items-center justify-between gap-2 px-4 pb-4">
          <button
            onClick={() => setStep((s) => Math.max(0, s - 1))}
            disabled={step === 0}
            className="flex items-center gap-1 px-2 py-1.5 rounded-lg text-xs font-semibold text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 disabled:opacity-0 transition"
          >
            <ChevronLeft size={13} /> Back
          </button>
          <button
            onClick={finish}
            className="text-xs font-semibold text-ink-500 hover:text-ink-1000 dark:hover:text-paper-0 transition"
          >
            Skip
          </button>
          <button
            onClick={() => (isLast ? finish() : setStep((s) => s + 1))}
            className="flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-xs font-bold hover:opacity-90 transition"
          >
            {isLast ? (
              <>
                <Check size={13} /> Get started
              </>
            ) : (
              <>
                Next <ChevronRight size={13} />
              </>
            )}
          </button>
        </div>
      </div>
    </div>
  );
}
export default OnboardingTour;
