'use client';

import React from 'react';
import { LucideIcon } from 'lucide-react';
import { Card } from '@/components/ui/card';
import { cn } from '@/lib/utils';

type Tone = 'primary' | 'accent' | 'info' | 'success' | 'danger';

const toneChip: Record<Tone, string> = {
  primary: 'bg-primary-light text-primary',
  accent: 'bg-accent-light text-accent',
  info: 'bg-info-light text-info',
  success: 'bg-success-light text-success',
  danger: 'bg-error-light text-error',
};

export interface KpiBadge {
  label: string;
  tone: 'success' | 'warning' | 'danger' | 'neutral';
}

const badgeTone: Record<KpiBadge['tone'], string> = {
  success: 'bg-success-light text-success',
  warning: 'bg-warning-light text-warning',
  danger: 'bg-error-light text-error',
  neutral: 'bg-slate-100 text-slate-500',
};

interface Props {
  label: string;
  value: string;
  detail: string;
  icon: LucideIcon;
  tone: Tone;
  badge?: KpiBadge;
  loading?: boolean;
}

// KpiTile is a single overview metric: label, large value, supporting detail,
// a tone-coloured icon chip, and an optional status badge derived from the real
// value (not a fabricated trend).
export const KpiTile: React.FC<Props> = ({ label, value, detail, icon: Icon, tone, badge, loading }) => {
  if (loading) {
    return (
      <Card className="p-5">
        <div className="flex items-center justify-between mb-3">
          <div className="h-3 w-24 bg-slate-200 rounded animate-pulse" />
          <div className="h-9 w-9 rounded-full bg-slate-200 animate-pulse" />
        </div>
        <div className="h-8 w-20 bg-slate-200 rounded animate-pulse mb-2" />
        <div className="h-3 w-28 bg-slate-200 rounded animate-pulse" />
      </Card>
    );
  }

  return (
    <Card className="p-5">
      <div className="flex items-start justify-between mb-3">
        <span className="text-xs font-semibold text-slate-400 uppercase tracking-wide">{label}</span>
        <div className={cn('h-9 w-9 rounded-full flex items-center justify-center', toneChip[tone])}>
          <Icon size={17} />
        </div>
      </div>
      <div className="flex items-end justify-between gap-2">
        <span className="text-3xl font-extrabold tracking-tight text-slate-900 tabular-nums leading-none">
          {value}
        </span>
        {badge && (
          <span className={cn('text-[11px] font-semibold px-2 py-0.5 rounded-full', badgeTone[badge.tone])}>
            {badge.label}
          </span>
        )}
      </div>
      <p className="text-[11px] text-slate-400 font-medium mt-2">{detail}</p>
    </Card>
  );
};
