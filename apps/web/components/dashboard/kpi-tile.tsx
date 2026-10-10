'use client';

import React from 'react';
import { AlertTriangle, CheckCircle2, LucideIcon, XCircle } from 'lucide-react';
import { Card } from '@/components/ui/card';
import { Sparkline } from '@/components/charts/sparkline';
import { cn } from '@/lib/utils';

type Tone = 'primary' | 'accent' | 'info' | 'success' | 'danger';

const toneChip: Record<Tone, string> = {
  primary: 'bg-action-primary/15 text-action-primary',
  accent: 'bg-intelligence-soft text-brand-lavender',
  info: 'bg-surface-subtle text-secondary',
  success: 'bg-surface-subtle text-secondary',
  danger: 'bg-surface-subtle text-secondary',
};

const toneStroke: Record<Tone, string> = {
  primary: 'var(--action-primary)',
  accent: '#C4B5FD',
  info: 'var(--text-secondary)',
  success: 'var(--text-secondary)',
  danger: 'var(--text-secondary)',
};

export interface KpiBadge {
  label: string;
  tone: 'success' | 'warning' | 'danger' | 'neutral';
}

// Status is conveyed by icon + label text, never by colour — every tone
// renders the same neutral chip and is distinguished only by its icon.
const badgeTone: Record<KpiBadge['tone'], string> = {
  success: 'bg-surface-subtle text-secondary',
  warning: 'bg-surface-subtle text-secondary',
  danger: 'bg-surface-subtle text-secondary',
  neutral: 'bg-surface-subtle text-secondary',
};

const badgeIcon: Record<KpiBadge['tone'], LucideIcon | null> = {
  success: CheckCircle2,
  warning: AlertTriangle,
  danger: XCircle,
  neutral: null,
};

interface Props {
  label: string;
  value: string;
  detail: string;
  icon: LucideIcon;
  tone: Tone;
  badge?: KpiBadge;
  trend?: number[];
  loading?: boolean;
}

// KpiTile is a single overview metric: label, large value, supporting detail, a
// tone-coloured icon chip, an optional status badge, and an optional real trend
// sparkline (never fabricated — omitted when there's no series).
export const KpiTile: React.FC<Props> = ({ label, value, detail, icon: Icon, tone, badge, trend, loading }) => {
  if (loading) {
    return (
      <Card className="p-5">
        <div className="flex items-center justify-between mb-4">
          <div className="h-3 w-24 bg-surface-subtle rounded animate-pulse" />
          <div className="h-10 w-10 rounded-xl bg-surface-subtle animate-pulse" />
        </div>
        <div className="h-8 w-20 bg-surface-subtle rounded animate-pulse mb-2" />
        <div className="h-3 w-28 bg-surface-subtle rounded animate-pulse" />
      </Card>
    );
  }

  const BadgeIcon = badge ? badgeIcon[badge.tone] : null;

  return (
    <Card className="p-5 group">
      <div className="flex items-start justify-between mb-3">
        <span className="eyebrow">{label}</span>
        <div
          className={cn(
            'h-10 w-10 rounded-xl flex items-center justify-center transition-transform duration-200 group-hover:scale-105',
            toneChip[tone]
          )}
        >
          <Icon size={18} />
        </div>
      </div>

      <div className="flex items-end justify-between gap-2">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span className="font-display text-[28px] leading-none font-extrabold tracking-tight text-primary tabular-nums">
              {value}
            </span>
            {badge && (
              <span className={cn('inline-flex items-center gap-1 text-[11px] font-semibold px-2 py-0.5 rounded-full', badgeTone[badge.tone])}>
                {BadgeIcon && <BadgeIcon size={11} />}
                {badge.label}
              </span>
            )}
          </div>
          <p className="text-[11px] text-secondary font-medium mt-2">{detail}</p>
        </div>
        {trend && trend.length >= 2 && (
          <Sparkline data={trend} color={toneStroke[tone]} className="flex-shrink-0 mb-0.5" />
        )}
      </div>
    </Card>
  );
};
