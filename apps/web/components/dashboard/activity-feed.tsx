'use client';

import React, { useMemo, useState } from 'react';
import { FileText, GitMerge, AlertTriangle, Activity, LucideIcon } from 'lucide-react';
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from '@/components/ui/card';
import { EmptyState } from '@/components/ui/empty-state';
import { useActivityFeed, ActivityKind } from '@/hooks/use-activity-feed';
import { normalizeSeverity, SEVERITY_STYLES } from '@/components/ui/severity';
import { timeAgo, cn } from '@/lib/utils';

const KIND_META: Record<ActivityKind, { icon: LucideIcon; chip: string; label: string }> = {
  document: { icon: FileText, chip: 'bg-info-light text-info dark:bg-neon/15 dark:text-neon', label: 'Documents' },
  conflict: { icon: GitMerge, chip: 'bg-accent-light text-accent dark:bg-violet/15 dark:text-violet', label: 'Conflicts' },
  alert: { icon: AlertTriangle, chip: 'bg-warning-light text-warning dark:bg-av-amber/15 dark:text-av-amber', label: 'Alerts' },
};

const TABS: Array<{ key: 'all' | ActivityKind; label: string }> = [
  { key: 'all', label: 'All' },
  { key: 'document', label: 'Documents' },
  { key: 'conflict', label: 'Conflicts' },
  { key: 'alert', label: 'Alerts' },
];

// ActivityFeed shows the org's most recent knowledge events (documents,
// conflicts, alerts), newest first — every item traces to a real query, no
// synthesized content (see hooks/use-activity-feed.ts).
export const ActivityFeed: React.FC = () => {
  const { items, loading, error } = useActivityFeed();
  const [tab, setTab] = useState<'all' | ActivityKind>('all');

  const filtered = useMemo(
    () => (tab === 'all' ? items : items.filter((i) => i.kind === tab)),
    [items, tab]
  );

  return (
    <Card className="h-full flex flex-col">
      <CardHeader className="flex-row items-center justify-between gap-3">
        <div>
          <CardTitle>Recent activity</CardTitle>
          <CardDescription>Latest documents, conflicts, and trust alerts.</CardDescription>
        </div>
      </CardHeader>
      <div className="flex items-center gap-1 px-0 mb-4 -mt-2 overflow-x-auto">
        {TABS.map(({ key, label }) => (
          <button
            key={key}
            onClick={() => setTab(key)}
            className={cn(
              'shrink-0 px-2.5 py-1 rounded-full text-[11px] font-bold transition-colors',
              tab === key
                ? 'bg-electric/15 text-electric dark:bg-electric/20 dark:text-white'
                : 'text-slate-400 dark:text-av-faint hover:text-slate-700 dark:hover:text-av-mist'
            )}
          >
            {label}
          </button>
        ))}
      </div>
      <CardContent className="flex-1">
        {loading ? (
          <div className="space-y-4">
            {Array.from({ length: 4 }).map((_, i) => (
              <div key={i} className="flex gap-3 items-center">
                <div className="h-8 w-8 rounded-full bg-slate-100 dark:bg-white/[0.06] animate-pulse flex-shrink-0" />
                <div className="flex-1 space-y-1.5">
                  <div className="h-3 w-2/3 bg-slate-100 dark:bg-white/[0.06] rounded animate-pulse" />
                  <div className="h-2.5 w-1/3 bg-slate-100 dark:bg-white/[0.06] rounded animate-pulse" />
                </div>
              </div>
            ))}
          </div>
        ) : error || filtered.length === 0 ? (
          <EmptyState
            title={items.length === 0 ? 'No recent activity' : 'Nothing in this category yet'}
            description="Ingest documents or run queries to start populating the activity stream."
            icon={<Activity size={30} className="text-slate-300 dark:text-white/20" />}
          />
        ) : (
          <ul className="space-y-4">
            {filtered.map((item) => {
              const meta = KIND_META[item.kind];
              const Icon = meta.icon;
              const severityChip = item.kind === 'alert' ? SEVERITY_STYLES[normalizeSeverity(item.subtitle)] : null;
              return (
                <li key={item.id} className="flex gap-3 items-start">
                  <div className={cn('h-8 w-8 rounded-full flex items-center justify-center flex-shrink-0', meta.chip)}>
                    <Icon size={15} />
                  </div>
                  <div className="min-w-0 flex-1">
                    <p className="text-sm text-slate-800 dark:text-white font-medium truncate">{item.title}</p>
                    <p className="text-[11px] text-slate-400 dark:text-av-faint font-medium flex items-center gap-1.5">
                      {severityChip ? (
                        <span className={cn('px-1.5 py-0.5 rounded-full font-bold uppercase tracking-wide', severityChip.chip)}>
                          {item.subtitle}
                        </span>
                      ) : (
                        <span>{item.subtitle}</span>
                      )}
                      <span className="text-slate-300 dark:text-white/20">·</span>
                      {timeAgo(item.createdAt)}
                    </p>
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </CardContent>
    </Card>
  );
};
