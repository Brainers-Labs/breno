'use client';

// "How X works" onboarding modal: opens on a page's first visit, shows a
// multi-step explainer (illustration panel, title, body, dot pager,
// Back / Next, last step "Got it"), and remembers dismissal per page in this
// browser. The page's "?" button reopens it.

import React, { useCallback, useEffect, useState } from 'react';
import { X } from 'lucide-react';
import { cn } from '@/lib/utils';

export interface HowStep {
  title: string;
  body: React.ReactNode;
  art: React.ReactNode;
}

const KEY = (page: string) => `breno-howto-${page}`;

/** Open state for a page's onboarding modal; auto-opens on first visit. */
export function useHowItWorks(page: string, autoOpen = true) {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    if (!autoOpen) return;
    try {
      if (localStorage.getItem(KEY(page)) !== 'seen') setOpen(true);
    } catch {
      /* storage unavailable: never auto-open */
    }
  }, [page, autoOpen]);
  const close = useCallback(() => {
    setOpen(false);
    try {
      localStorage.setItem(KEY(page), 'seen');
    } catch {
      /* ignore */
    }
  }, [page]);
  return { open, show: () => setOpen(true), close };
}

export function HowItWorksModal({
  open,
  onClose,
  title,
  subtitle,
  steps,
  finalLabel = 'Got it',
}: {
  open: boolean;
  onClose: () => void;
  title: string;
  subtitle: string;
  steps: HowStep[];
  finalLabel?: string;
}) {
  const [i, setI] = useState(0);
  useEffect(() => {
    if (open) setI(0);
  }, [open]);
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
      if (e.key === 'ArrowRight') setI((v) => Math.min(v + 1, steps.length - 1));
      if (e.key === 'ArrowLeft') setI((v) => Math.max(v - 1, 0));
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose, steps.length]);

  if (!open || steps.length === 0) return null;
  const step = steps[i];
  const last = i === steps.length - 1;

  return (
    <div className="fixed inset-0 z-modal flex items-center justify-center bg-brand-deep/30 p-4 backdrop-blur-[3px] animate-fade-in">
      <div
        role="dialog"
        aria-modal="true"
        aria-label={title}
        className="relative w-full max-w-[672px] rounded-[16px] border border-hairline bg-surface px-6 pb-5 pt-6 shadow-elevated animate-fade-up"
      >
        <button
          type="button"
          onClick={onClose}
          aria-label="Close"
          className="absolute right-5 top-5 flex h-7 w-7 items-center justify-center rounded-full text-secondary hover:bg-surface-subtle hover:text-primary"
        >
          <X size={16} />
        </button>
        <h2 className="pr-10 text-xl font-semibold tracking-tight text-primary">{title}</h2>
        <p className="mt-1 text-[13px] text-secondary">{subtitle}</p>

        <div className="mt-4 flex h-[min(390px,42vh)] items-center justify-center overflow-hidden rounded-[12px] border border-hairline bg-canvas">
          <div key={i} className="animate-fade-in">
            {step.art}
          </div>
        </div>

        <h3 className="mt-5 text-lg font-semibold text-primary">{step.title}</h3>
        <div className="mt-2 min-h-[72px] text-[15px] leading-relaxed text-secondary">{step.body}</div>

        <div className="mt-4 flex items-center justify-between">
          <div className="flex items-center gap-3 pl-1" aria-label={`Step ${i + 1} of ${steps.length}`}>
            {steps.map((_, d) => (
              <button
                key={d}
                type="button"
                aria-label={`Go to step ${d + 1}`}
                onClick={() => setI(d)}
                className={cn(
                  'h-2 w-2 rounded-full transition',
                  d === i ? 'bg-primary' : 'bg-hairline-strong hover:bg-secondary',
                )}
              />
            ))}
          </div>
          <div className="flex items-center gap-2">
            {i > 0 && (
              <button
                type="button"
                onClick={() => setI(i - 1)}
                className="h-9 rounded-full border border-hairline bg-surface px-4 text-[13px] font-semibold text-primary hover:bg-surface-subtle"
              >
                Back
              </button>
            )}
            <button
              type="button"
              onClick={() => (last ? onClose() : setI(i + 1))}
              className="h-9 rounded-full bg-action-primary px-5 text-[13px] font-semibold text-action-primary-text hover:bg-action-primary-hover"
            >
              {last ? finalLabel : 'Next'}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

/* ----------------------------------------------------------------------
 * Illustration kit for the explainer panels: small product-UI mockups
 * (window chrome, cards, connectors) drawn with Breno tokens.
 * -------------------------------------------------------------------- */

export function MockWindow({
  label,
  children,
  className,
}: {
  label: string;
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn('w-[230px] rounded-[10px] border border-hairline bg-surface shadow-card', className)}>
      <div className="flex items-center gap-2 border-b border-hairline px-3 py-2">
        <span className="flex gap-1">
          <span className="h-1.5 w-1.5 rounded-full bg-hairline-strong" />
          <span className="h-1.5 w-1.5 rounded-full bg-hairline-strong" />
          <span className="h-1.5 w-1.5 rounded-full bg-hairline-strong" />
        </span>
        <span className="text-[10px] font-medium text-secondary">{label}</span>
      </div>
      <div className="p-3">{children}</div>
    </div>
  );
}

/** Two mock windows joined by an elbow connector. */
export function MockFlow({ left, right }: { left: React.ReactNode; right: React.ReactNode }) {
  return (
    <div className="flex items-center gap-0 px-6">
      <div className="relative z-10">{left}</div>
      <svg width="64" height="60" viewBox="0 0 64 60" className="shrink-0 text-hairline-strong" aria-hidden>
        <path d="M0 14 H28 V46 H58" fill="none" stroke="currentColor" strokeWidth="1.5" />
        <path d="M54 42 L60 46 L54 50" fill="none" stroke="currentColor" strokeWidth="1.5" />
      </svg>
      <div className="relative z-10 mt-10">{right}</div>
    </div>
  );
}

export function MockLine({ w = 'w-full', strong }: { w?: string; strong?: boolean }) {
  return <div className={cn('h-1.5 rounded-full', strong ? 'bg-hairline-strong' : 'bg-surface-subtle', w)} />;
}

export function MockPill({ children, dark }: { children: React.ReactNode; dark?: boolean }) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-[10px] font-semibold',
        dark ? 'bg-action-primary text-action-primary-text' : 'border border-hairline bg-surface text-primary',
      )}
    >
      {children}
    </span>
  );
}
