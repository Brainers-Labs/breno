'use client';

// Page-level building blocks shared by every app screen. They reproduce the
// structure of the reference product's screens (page header, centered column,
// hairline cards, pill buttons, pill/underline tabs, chips, empty-state cards,
// modals) using only Breno's DESIGN.md tokens.

import React, { useEffect, useRef } from 'react';
import Link from 'next/link';
import { ChevronDown, HelpCircle, Loader2, X } from 'lucide-react';
import { cn } from '@/lib/utils';

/* ------------------------------------------------------------------ layout */

const WIDTHS = {
  narrow: 'max-w-[900px]',
  default: 'max-w-[1024px]',
  wide: 'max-w-[1080px]',
  form: 'max-w-[780px]',
} as const;

export type PageWidth = keyof typeof WIDTHS;

/** Centered content column with the reference's generous top padding. */
export function PageContainer({
  width = 'wide',
  className,
  children,
}: {
  width?: PageWidth;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div className={cn('mx-auto w-full px-5 pb-16 pt-8 md:px-8 md:pt-9', WIDTHS[width], className)}>{children}</div>
  );
}

/** H1 + one-line description on the left, actions on the right. */
export function PageHeader({
  title,
  description,
  actions,
  className,
}: {
  title: React.ReactNode;
  description?: React.ReactNode;
  actions?: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn('mb-6 flex flex-col gap-4 sm:flex-row sm:items-start sm:justify-between', className)}>
      <div className="min-w-0">
        <h1 className="text-[26px] font-semibold leading-tight tracking-tight text-primary">{title}</h1>
        {description && <p className="mt-2 max-w-[680px] text-sm leading-relaxed text-secondary">{description}</p>}
      </div>
      {actions && <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div>}
    </div>
  );
}

/** The small "?" that reopens a page's onboarding modal. */
export function HelpButton({ onClick, label = 'How this works' }: { onClick: () => void; label?: string }) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={label}
      title={label}
      className="flex h-8 w-8 items-center justify-center rounded-full text-secondary transition hover:bg-surface-subtle hover:text-primary"
    >
      <HelpCircle size={17} strokeWidth={1.75} />
    </button>
  );
}

/* ----------------------------------------------------------------- buttons */

type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'inverted' | 'danger';
type ButtonSize = 'sm' | 'md' | 'lg';

const BUTTON_VARIANTS: Record<ButtonVariant, string> = {
  primary: 'bg-action-primary text-action-primary-text hover:bg-action-primary-hover',
  secondary: 'border border-hairline bg-surface text-primary hover:bg-surface-subtle',
  ghost: 'text-primary hover:bg-surface-subtle',
  inverted: 'bg-primary text-canvas hover:opacity-90',
  danger: 'border border-hairline bg-surface text-action-primary hover:bg-surface-subtle',
};

const BUTTON_SIZES: Record<ButtonSize, string> = {
  sm: 'h-8 px-3 text-xs gap-1.5',
  md: 'h-9 px-4 text-[13px] gap-1.5',
  lg: 'h-11 px-5 text-sm gap-2',
};

export interface ButtonProps extends React.ButtonHTMLAttributes<HTMLButtonElement> {
  variant?: ButtonVariant;
  size?: ButtonSize;
  loading?: boolean;
  icon?: React.ReactNode;
}

export function Button({
  variant = 'primary',
  size = 'md',
  loading,
  icon,
  className,
  children,
  disabled,
  type = 'button',
  ...rest
}: ButtonProps) {
  return (
    <button
      type={type}
      disabled={disabled || loading}
      className={cn(
        'inline-flex shrink-0 items-center justify-center whitespace-nowrap rounded-full font-semibold transition disabled:cursor-not-allowed disabled:opacity-50',
        BUTTON_VARIANTS[variant],
        BUTTON_SIZES[size],
        className,
      )}
      {...rest}
    >
      {loading ? <Loader2 size={14} className="animate-spin" /> : icon}
      {children}
    </button>
  );
}

/** A pill button that navigates. */
export function LinkButton({
  href,
  variant = 'primary',
  size = 'md',
  icon,
  className,
  children,
}: {
  href: string;
  variant?: ButtonVariant;
  size?: ButtonSize;
  icon?: React.ReactNode;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <Link
      href={href}
      className={cn(
        'inline-flex shrink-0 items-center justify-center whitespace-nowrap rounded-full font-semibold transition',
        BUTTON_VARIANTS[variant],
        BUTTON_SIZES[size],
        className,
      )}
    >
      {icon}
      {children}
    </Link>
  );
}

/* ------------------------------------------------------------------- cards */

export function Card({
  className,
  children,
  as: Tag = 'div',
}: {
  className?: string;
  children: React.ReactNode;
  as?: 'div' | 'section';
}) {
  return <Tag className={cn('rounded-[14px] border border-hairline bg-surface', className)}>{children}</Tag>;
}

/** Card with a title row separated from its body by a hairline. */
export function SectionCard({
  title,
  description,
  icon,
  actions,
  children,
  className,
  bodyClassName,
}: {
  title: React.ReactNode;
  description?: React.ReactNode;
  icon?: React.ReactNode;
  actions?: React.ReactNode;
  children?: React.ReactNode;
  className?: string;
  bodyClassName?: string;
}) {
  return (
    <Card className={className}>
      <div className="flex items-start justify-between gap-4 border-b border-hairline px-5 py-4">
        <div className="min-w-0">
          <div className="flex items-center gap-2 text-sm font-semibold text-primary">
            {icon}
            {title}
          </div>
          {description && <p className="mt-0.5 text-xs text-secondary">{description}</p>}
        </div>
        {actions && <div className="flex shrink-0 items-center gap-2">{actions}</div>}
      </div>
      {children !== undefined && <div className={cn('px-5 py-4', bodyClassName)}>{children}</div>}
    </Card>
  );
}

/** Centered empty state inside a large hairline card. */
export function EmptyCard({
  icon,
  title,
  description,
  actions,
  footnote,
  className,
  illustration,
  large,
}: {
  icon?: React.ReactNode;
  title: React.ReactNode;
  description?: React.ReactNode;
  actions?: React.ReactNode;
  footnote?: React.ReactNode;
  className?: string;
  illustration?: React.ReactNode;
  large?: boolean;
}) {
  return (
    <Card className={cn('flex flex-col items-center justify-center px-6 py-16 text-center', className)}>
      {illustration}
      {icon && (
        <span className="mb-4 flex h-11 w-11 items-center justify-center rounded-full border border-hairline bg-surface-subtle text-primary">
          {icon}
        </span>
      )}
      <p className={cn('font-semibold text-primary', large ? 'text-xl' : 'text-sm')}>{title}</p>
      {description && (
        <p className={cn('mt-1.5 max-w-[440px] leading-relaxed text-secondary', large ? 'text-[15px]' : 'text-[13px]')}>
          {description}
        </p>
      )}
      {actions && <div className="mt-5 flex flex-wrap items-center justify-center gap-2">{actions}</div>}
      {footnote && <p className="mt-4 text-xs text-secondary">{footnote}</p>}
    </Card>
  );
}

/** Small icon-in-a-circle used in list rows and empty states. */
export function IconBubble({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <span
      className={cn(
        'flex h-9 w-9 shrink-0 items-center justify-center rounded-full border border-hairline bg-surface-subtle text-primary',
        className,
      )}
    >
      {children}
    </span>
  );
}

/** Skeleton blocks in the reference's loading style. */
export function SkeletonRows({ rows = 3, className }: { rows?: number; className?: string }) {
  return (
    <div className={cn('space-y-3', className)} aria-busy="true" aria-label="Loading">
      {Array.from({ length: rows }).map((_, i) => (
        <div key={i} className="h-[92px] animate-pulse rounded-[14px] bg-surface-subtle" />
      ))}
    </div>
  );
}

/* -------------------------------------------------------------------- tabs */

export interface TabItem<T extends string> {
  value: T;
  label: React.ReactNode;
  icon?: React.ReactNode;
  count?: number;
}

/** Pill tab group: the selected tab is the inverted pill. */
export function PillTabs<T extends string>({
  items,
  value,
  onChange,
  className,
  framed,
}: {
  items: TabItem<T>[];
  value: T;
  onChange: (v: T) => void;
  className?: string;
  framed?: boolean;
}) {
  return (
    <div
      role="tablist"
      className={cn(
        'flex flex-wrap items-center gap-1',
        framed && 'rounded-full border border-hairline bg-surface p-1',
        className,
      )}
    >
      {items.map((it) => {
        const active = it.value === value;
        return (
          <button
            key={it.value}
            role="tab"
            type="button"
            aria-selected={active}
            onClick={() => onChange(it.value)}
            className={cn(
              'inline-flex h-8 items-center gap-1.5 rounded-full px-3.5 text-[13px] font-medium transition',
              active ? 'bg-primary text-canvas' : 'text-primary hover:bg-surface-subtle',
            )}
          >
            {it.icon}
            {it.label}
            {typeof it.count === 'number' && (
              <span className={cn('text-[11px]', active ? 'opacity-70' : 'text-secondary')}>{it.count}</span>
            )}
          </button>
        );
      })}
    </div>
  );
}

/** Underline tab bar (Workflows / Approvals, Settings, Skill library). */
export function UnderlineTabs<T extends string>({
  items,
  value,
  onChange,
  className,
  trailing,
}: {
  items: TabItem<T>[];
  value: T;
  onChange: (v: T) => void;
  className?: string;
  trailing?: React.ReactNode;
}) {
  return (
    <div className={cn('flex items-end justify-between gap-4 border-b border-hairline', className)}>
      <div role="tablist" className="-mb-px flex flex-wrap items-end gap-1 overflow-x-auto">
        {items.map((it) => {
          const active = it.value === value;
          return (
            <button
              key={it.value}
              role="tab"
              type="button"
              aria-selected={active}
              onClick={() => onChange(it.value)}
              className={cn(
                'inline-flex items-center gap-1.5 whitespace-nowrap border-b-2 px-3 pb-2.5 pt-1 text-[13px] font-medium transition',
                active ? 'border-primary text-primary' : 'border-transparent text-secondary hover:text-primary',
              )}
            >
              {it.icon}
              {it.label}
              {typeof it.count === 'number' && (
                <span className="rounded-full bg-surface-subtle px-1.5 text-[11px] text-secondary">{it.count}</span>
              )}
            </button>
          );
        })}
      </div>
      {trailing && <div className="pb-2">{trailing}</div>}
    </div>
  );
}

/** Filter chip; the selected chip is the inverted pill. */
export function Chip({
  active,
  onClick,
  children,
  count,
  className,
}: {
  active?: boolean;
  onClick?: () => void;
  children: React.ReactNode;
  count?: number;
  className?: string;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-pressed={!!active}
      className={cn(
        'inline-flex h-7 items-center gap-1.5 whitespace-nowrap rounded-full px-3 text-xs font-medium transition',
        active ? 'bg-primary text-canvas' : 'bg-surface-subtle text-primary hover:bg-hairline',
        className,
      )}
    >
      {children}
      {typeof count === 'number' && (
        <span className={cn('rounded-full px-1.5 text-[10px]', active ? 'opacity-70' : 'bg-surface text-secondary')}>
          {count}
        </span>
      )}
    </button>
  );
}

/** "New" badge used in the sidebar and lists. */
export function NewBadge({ className }: { className?: string }) {
  return (
    <span
      className={cn(
        'rounded-full border border-hairline bg-brand-soft-mint px-2 py-px text-[10px] font-semibold text-brand-graphite',
        className,
      )}
    >
      New
    </span>
  );
}

/** Neutral pill (roles, categories). */
export function Pill({ children, className }: { children: React.ReactNode; className?: string }) {
  return (
    <span
      className={cn(
        'inline-flex items-center gap-1 rounded-full border border-hairline bg-surface-subtle px-2 py-0.5 text-[11px] font-medium text-primary',
        className,
      )}
    >
      {children}
    </span>
  );
}

/* ------------------------------------------------------------------ inputs */

export const inputClass =
  'w-full rounded-[10px] border border-hairline bg-surface px-3 py-2 text-sm text-primary placeholder:text-muted outline-none transition focus:border-action-primary';

export function Field({
  label,
  hint,
  counter,
  children,
  className,
  htmlFor,
}: {
  label?: React.ReactNode;
  hint?: React.ReactNode;
  counter?: React.ReactNode;
  children: React.ReactNode;
  className?: string;
  htmlFor?: string;
}) {
  return (
    <div className={cn('space-y-1.5', className)}>
      {(label || counter) && (
        <div className="flex items-center justify-between gap-2">
          {label && (
            <label htmlFor={htmlFor} className="text-[13px] font-semibold text-primary">
              {label}
            </label>
          )}
          {counter && <span className="text-[11px] text-secondary">{counter}</span>}
        </div>
      )}
      {children}
      {hint && <p className="text-xs leading-relaxed text-secondary">{hint}</p>}
    </div>
  );
}

/** Native select styled as the reference's rounded dropdown. */
export function Select({
  value,
  onChange,
  options,
  className,
  ariaLabel,
}: {
  value: string;
  onChange: (v: string) => void;
  options: { value: string; label: string }[];
  className?: string;
  ariaLabel?: string;
}) {
  return (
    <div className={cn('relative', className)}>
      <select
        aria-label={ariaLabel}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="h-9 w-full appearance-none rounded-[10px] border border-hairline bg-surface pl-3 pr-8 text-[13px] text-primary outline-none transition focus:border-hairline-strong"
      >
        {options.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
      <ChevronDown size={14} className="pointer-events-none absolute right-2.5 top-1/2 -translate-y-1/2 text-secondary" />
    </div>
  );
}

export function Toggle({
  checked,
  onChange,
  label,
  disabled,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  label?: string;
  disabled?: boolean;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={cn(
        'relative inline-flex h-5 w-9 shrink-0 items-center rounded-full transition disabled:opacity-50',
        checked ? 'bg-action-primary' : 'bg-hairline-strong',
      )}
    >
      <span
        className={cn(
          'inline-block h-4 w-4 rounded-full bg-brand-white shadow transition',
          checked ? 'translate-x-[18px]' : 'translate-x-0.5',
        )}
      />
    </button>
  );
}

/* ------------------------------------------------------------------- modal */

export function Modal({
  open,
  onClose,
  title,
  description,
  icon,
  children,
  footer,
  width = 'max-w-[560px]',
  className,
}: {
  open: boolean;
  onClose: () => void;
  title?: React.ReactNode;
  description?: React.ReactNode;
  icon?: React.ReactNode;
  children: React.ReactNode;
  footer?: React.ReactNode;
  width?: string;
  className?: string;
}) {
  const panel = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, onClose]);

  if (!open) return null;
  return (
    <div
      className="fixed inset-0 z-modal flex items-center justify-center bg-brand-deep/30 p-4 backdrop-blur-[2px] animate-fade-in"
      onMouseDown={(e) => {
        if (panel.current && !panel.current.contains(e.target as Node)) onClose();
      }}
    >
      <div
        ref={panel}
        role="dialog"
        aria-modal="true"
        className={cn(
          'relative flex max-h-[92vh] w-full flex-col overflow-hidden rounded-[16px] border border-hairline bg-surface shadow-elevated animate-fade-up',
          width,
          className,
        )}
      >
        {(title || description) && (
          <div className="flex items-start gap-3 border-b border-hairline px-6 py-4">
            {icon && <IconBubble className="h-8 w-8">{icon}</IconBubble>}
            <div className="min-w-0 flex-1">
              {title && <h2 className="text-[17px] font-semibold text-primary">{title}</h2>}
              {description && <p className="mt-0.5 text-[13px] text-secondary">{description}</p>}
            </div>
            <button
              type="button"
              onClick={onClose}
              aria-label="Close"
              className="flex h-7 w-7 items-center justify-center rounded-full text-secondary hover:bg-surface-subtle hover:text-primary"
            >
              <X size={16} />
            </button>
          </div>
        )}
        <div className="flex-1 overflow-y-auto px-6 py-5">{children}</div>
        {footer && (
          <div className="flex items-center justify-end gap-2 border-t border-hairline px-6 py-3.5">{footer}</div>
        )}
      </div>
    </div>
  );
}

/** Inline error/success line conveyed by icon + label, never by hue. */
export function Notice({
  kind,
  children,
  className,
}: {
  kind: 'error' | 'success' | 'info';
  children: React.ReactNode;
  className?: string;
}) {
  const mark = kind === 'error' ? '!' : kind === 'success' ? '✓' : 'i';
  return (
    <div
      role={kind === 'error' ? 'alert' : 'status'}
      className={cn(
        'flex items-start gap-2 rounded-[10px] border border-hairline bg-surface-subtle px-3 py-2 text-[13px] text-primary',
        className,
      )}
    >
      <span className="mt-px flex h-4 w-4 shrink-0 items-center justify-center rounded-full border border-hairline-strong text-[10px] font-bold">
        {mark}
      </span>
      <span className="min-w-0">
        <span className="font-semibold">{kind === 'error' ? 'Error: ' : kind === 'success' ? 'Done: ' : ''}</span>
        {children}
      </span>
    </div>
  );
}

/** Reads a JSON API envelope ({success, data, error}) and throws on failure. */
export async function api<T>(input: string, init?: RequestInit): Promise<T> {
  const res = await fetch(input, {
    ...init,
    headers: { 'Content-Type': 'application/json', ...(init?.headers || {}) },
  });
  const body = await res.json().catch(() => ({}));
  if (!res.ok || body?.success === false) {
    const msg = body?.error?.message || body?.message || `Request failed (${res.status})`;
    throw new Error(msg);
  }
  return (body?.data ?? body) as T;
}
