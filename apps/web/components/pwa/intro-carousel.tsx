'use client';

import { useRef, useState, type ComponentType } from 'react';
import { BookOpenCheck, LayoutGrid, MessageSquare, Sparkles } from 'lucide-react';

const SLIDES: { icon: ComponentType<{ size?: number; className?: string }>; title: string; body: string }[] = [
  {
    icon: Sparkles,
    title: 'Your intelligence layer, with receipts',
    body: 'Breno captures, connects, and recalls what you save — and answers with real citations instead of guesses.',
  },
  {
    icon: LayoutGrid,
    title: 'Everything you save, in one place',
    body: 'Articles, videos, podcasts, PDFs, and notes — automatically summarized and made searchable within moments.',
  },
  {
    icon: MessageSquare,
    title: 'Ask Breno anything',
    body: 'Chat with your own knowledge, grounded and cited — or open it up to the live web when your library doesn’t have the answer.',
  },
  {
    icon: BookOpenCheck,
    title: 'Built to help it stick',
    body: 'Spaced-repetition review and quizzes turn what you saved into what you actually remember.',
  },
];

// First-launch, device-level "here's what Breno is" — distinct from the
// existing post-signup OnboardingTour (components/layout/onboarding-tour.tsx),
// which teaches feature locations inside the app. This is the pitch, shown
// once before login/register, gated by IntroGate.
export function IntroCarousel({ onDone }: { onDone: () => void }) {
  const [index, setIndex] = useState(0);
  const dragStartX = useRef<number | null>(null);
  const isLast = index === SLIDES.length - 1;
  const current = SLIDES[index];
  const Icon = current.icon;

  const goNext = () => (isLast ? onDone() : setIndex((i) => i + 1));
  const goBack = () => setIndex((i) => Math.max(0, i - 1));

  const onTouchStart = (e: React.TouchEvent) => { dragStartX.current = e.touches[0].clientX; };
  const onTouchEnd = (e: React.TouchEvent) => {
    if (dragStartX.current === null) return;
    const delta = e.changedTouches[0].clientX - dragStartX.current;
    dragStartX.current = null;
    if (delta < -50) goNext();
    else if (delta > 50) goBack();
  };

  return (
    <div className="fixed inset-0 z-[300] flex flex-col bg-paper-0 dark:bg-ink-1000 pt-[env(safe-area-inset-top)] pb-[env(safe-area-inset-bottom)]">
      <div className="flex justify-end px-5 pt-4">
        <button
          onClick={onDone}
          className="text-xs font-semibold text-ink-500 hover:text-ink-1000 dark:hover:text-paper-0 transition"
        >
          Skip
        </button>
      </div>

      <div
        className="flex-1 flex flex-col items-center justify-center px-8 text-center gap-6"
        onTouchStart={onTouchStart}
        onTouchEnd={onTouchEnd}
      >
        <span className="h-16 w-16 flex items-center justify-center rounded-3xl text-white" style={{ background: 'linear-gradient(135deg, #8A5CF6, #6C3CE9)' }}>
          <Icon size={28} />
        </span>
        <h1 className="text-xl font-bold text-ink-1000 dark:text-paper-0 leading-snug">{current.title}</h1>
        <p className="text-sm text-ink-500 leading-relaxed max-w-xs">{current.body}</p>
      </div>

      <div className="flex flex-col items-center gap-6 px-8 pb-8">
        <div className="flex items-center gap-1.5">
          {SLIDES.map((_, i) => (
            <span
              key={i}
              className={`h-1.5 rounded-full transition-all ${
                i === index ? 'w-6 bg-violet' : 'w-1.5 bg-ink-150 dark:bg-ink-700'
              }`}
            />
          ))}
        </div>
        <button
          onClick={goNext}
          className="w-full max-w-xs h-12 rounded-full bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 text-sm font-bold hover:opacity-90 transition"
        >
          {isLast ? 'Get started' : 'Next'}
        </button>
      </div>
    </div>
  );
}
export default IntroCarousel;
