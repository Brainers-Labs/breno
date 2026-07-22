'use client';

import { useEffect, useState, type ComponentType } from 'react';
import {
  Check,
  ChevronLeft,
  ChevronRight,
  Columns2,
  MessageSquare,
  Network,
  Share2,
  Sparkles,
  Tag,
  Type,
  X,
  ClipboardCheck as QuizIcon,
  BookOpen,
  Link2,
} from 'lucide-react';
import { useAuth } from '@/contexts/auth-context';
import { computePlacement, type Placement } from '@/lib/coachmark';

interface Step {
  icon: ComponentType<{ size?: number; className?: string }>;
  title: string;
  body: string;
  target?: string;
}

// Order follows the card detail page's real left-to-right layout: the tab
// bar first (Notebook, Chat, Quiz, Connections, Graph), then the header
// controls (Font size, Split, Share, Copy link), then Tags.
const STEPS: Step[] = [
  {
    icon: Sparkles,
    title: "This item's workspace",
    body: "Every saved item gets its own workspace: an AI summary, a chat scoped to just this item, a quiz, and more. A quick tour of what's here.",
  },
  {
    icon: BookOpen,
    title: 'Notebook',
    body: 'The AI-written summary sits above the full content — the block editor for your own notes, or the extracted text for anything captured from the web.',
    target: '[data-tour="card-tab-notebook"]',
  },
  {
    icon: MessageSquare,
    title: 'Chat',
    body: 'Ask questions scoped to just this item — grounded and cited the same way as Ask Arvix, but only against this one document.',
    target: '[data-tour="card-tab-chat"]',
  },
  {
    icon: QuizIcon,
    title: 'Quiz',
    body: 'Auto-generated multiple-choice questions from this item’s own content — answer them here or schedule them into spaced-repetition review.',
    target: '[data-tour="card-tab-quiz"]',
  },
  {
    icon: Network,
    title: 'Connections',
    body: 'See which other items in your library this one relates to.',
    target: '[data-tour="card-tab-connections"]',
  },
  {
    icon: Network,
    title: 'Graph',
    body: "This item's own slice of the Knowledge Map — its people, topics, and links.",
    target: '[data-tour="card-tab-graph"]',
  },
  {
    icon: Type,
    title: 'Font size',
    body: 'Adjust text size across Notebook, Chat & Graph if the default is too small or too large.',
    target: '[data-tour="card-font-size"]',
  },
  {
    icon: Columns2,
    title: 'Split view',
    body: 'Dock a live Chat panel alongside whatever tab is open, so you can ask questions while reading.',
    target: '[data-tour="card-split-view"]',
  },
  {
    icon: Share2,
    title: 'Share',
    body: 'Create a public, no-login-required link to this item — separate from Copy link, which just copies this page’s own authenticated URL.',
    target: '[data-tour="card-share"]',
  },
  {
    icon: Link2,
    title: 'Copy link',
    body: "Copies this page's own URL — useful for sharing with someone who already has access to your library.",
    target: '[data-tour="card-copy-link"]',
  },
  {
    icon: Tag,
    title: 'Tags',
    body: 'Add tags to organize and filter this item from the Library grid.',
    target: '[data-tour="card-tags"]',
  },
];

export function CardTour() {
  const { user, updateUser } = useAuth();
  const [dismissedLocally, setDismissedLocally] = useState(false);
  const [step, setStep] = useState(0);
  const [placement, setPlacement] = useState<Placement | null>(null);

  const shouldShow = !!user && !user.card_tour_completed && !dismissedLocally;
  const current = STEPS[step];

  useEffect(() => {
    if (!shouldShow) return;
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
  const isLast = step === STEPS.length - 1;

  const finish = async () => {
    setDismissedLocally(true);
    updateUser({ card_tour_completed: true });
    try {
      await fetch('/api/profile/card-tour-complete', { method: 'POST' });
    } catch {
      // Best-effort — the stored profile already reflects "seen" locally.
    }
  };

  return (
    <div className="fixed inset-0 z-modal">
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
          transform: placement.highlight ? undefined : 'translate(-50%, -50%)',
        }}
      >
        <div className="flex items-center justify-between px-4 pt-4">
          <div className="flex items-center gap-1">
            {STEPS.map((_, i) => (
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
                <Check size={13} /> Got it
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
export default CardTour;
