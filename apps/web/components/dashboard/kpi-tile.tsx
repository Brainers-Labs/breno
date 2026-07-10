'use client';

import React from 'react';
import { LucideIcon } from 'lucide-react';
import { Card } from '@/components/ui/card';
import { Sparkline } from '@/components/charts/sparkline';
import { cn } from '@/lib/utils';

type Tone = 'primary' | 'accent' | 'info' | 'success' | 'danger';

const toneChip: Record<Tone, string> = {
  primary: 'bg-primary-light text-primary dark:bg-blue-500/15 dark:text-blue-300',
  accent: 'bg-accent-light text-accent dark:bg-violet-500/15 dark:text-violet-300',
  info: 'bg-info-light text-info dark:bg-sky-500/15 dark:text-sky-300',
  success: 'bg-success-light text-success dark:bg-emerald-500/15 dark:text-emerald-300',
  danger: 'bg-error-light text-error dark:bg-red-500/15 dark:text-red-300',
};

const toneStroke: Record<Tone, string> = {
  primary: '#2563EB',
  accent: '#7C3AED',
  info: '#0EA5E9',
  success: '#10B981',
  danger: '#EF4444',
};

export interface KpiBadge {
  label: string;
  tone: 'success' | 'warning' | 'danger' | 'neutral';
}

const badgeTone: Record<KpiBadge['tone'], string> = {
  success: 'bg-success-light text-success dark:bg-emerald-500/15 dark:text-emerald-300',
  warning: 'bg-warning-light text-warning dark:bg-amber-500/15 dark:text-amber-300',
  danger: 'bg-error-light text-error dark:bg-red-500/15 dark:text-red-300',
  neutral: 'bg-slate-100 text-slate-500 dark:bg-slate-800 dark:text-slate-400',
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
          <div className="h-3 w-24 bg-slate-200 dark:bg-slate-800 rounded animate-pulse" />
          <div className="h-10 w-10 rounded-xl bg-slate-200 dark:bg-slate-800 animate-pulse" />
        </div>
        <div className="h-8 w-20 bg-slate-200 dark:bg-slate-800 rounded animate-pulse mb-2" />
        <div className="h-3 w-28 bg-slate-200 dark:bg-slate-800 rounded animate-pulse" />
      </Card>
    );
  }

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
            <span className="text-[28px] leading-none font-extrabold tracking-tight text-slate-900 dark:text-slate-100 tabular-nums">
              {value}
            </span>
            {badge && (
              <span className={cn('text-[10px] font-semibold px-2 py-0.5 rounded-full', badgeTone[badge.tone])}>
                {badge.label}
              </span>
            )}
          </div>
          <p className="text-[11px] text-slate-400 dark:text-slate-500 font-medium mt-2">{detail}</p>
        </div>
        {trend && trend.length >= 2 && (
          <Sparkline data={trend} color={toneStroke[tone]} className="flex-shrink-0 mb-0.5" />
        )}
      </div>
    </Card>
  );
};
