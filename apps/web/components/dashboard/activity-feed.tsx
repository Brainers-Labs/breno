'use client';

import React from 'react';
import { FileText, GitMerge, AlertTriangle, Activity, LucideIcon } from 'lucide-react';
import { Card, CardHeader, CardTitle, CardDescription, CardContent } from '@/components/ui/card';
import { EmptyState } from '@/components/ui/empty-state';
import { useActivityFeed, ActivityKind } from '@/hooks/use-activity-feed';
import { timeAgo, cn } from '@/lib/utils';

const KIND_META: Record<ActivityKind, { icon: LucideIcon; chip: string }> = {
  document: { icon: FileText, chip: 'bg-info-light text-info dark:bg-sky-500/15 dark:text-sky-300' },
  conflict: { icon: GitMerge, chip: 'bg-accent-light text-accent dark:bg-violet-500/15 dark:text-violet-300' },
  alert: { icon: AlertTriangle, chip: 'bg-warning-light text-warning dark:bg-amber-500/15 dark:text-amber-300' },
};

// ActivityFeed shows the org's most recent knowledge events (documents,
// conflicts, alerts), newest first.
export const ActivityFeed: React.FC = () => {
  const { items, loading, error } = useActivityFeed();

  return (
    <Card className="h-full flex flex-col">
      <CardHeader>
        <CardTitle>Recent activity</CardTitle>
        <CardDescription>Latest documents, conflicts, and trust alerts.</CardDescription>
      </CardHeader>
      <CardContent className="flex-1">
        {loading ? (
          <div className="space-y-4">
            {Array.from({ length: 4 }).map((_, i) => (
              <div key={i} className="flex gap-3 items-center">
                <div className="h-8 w-8 rounded-full bg-slate-100 dark:bg-slate-800 animate-pulse flex-shrink-0" />
                <div className="flex-1 space-y-1.5">
                  <div className="h-3 w-2/3 bg-slate-100 dark:bg-slate-800 rounded animate-pulse" />
                  <div className="h-2.5 w-1/3 bg-slate-100 dark:bg-slate-800 rounded animate-pulse" />
                </div>
              </div>
            ))}
          </div>
        ) : error || items.length === 0 ? (
          <EmptyState
            title="No recent activity"
            description="Ingest documents or run queries to start populating the activity stream."
            icon={<Activity size={30} className="text-slate-300" />}
          />
        ) : (
          <ul className="space-y-4">
            {items.map((item) => {
              const meta = KIND_META[item.kind];
              const Icon = meta.icon;
              return (
                <li key={item.id} className="flex gap-3 items-start">
                  <div className={cn('h-8 w-8 rounded-full flex items-center justify-center flex-shrink-0', meta.chip)}>
                    <Icon size={15} />
                  </div>
                  <div className="min-w-0 flex-1">
                    <p className="text-sm text-slate-800 dark:text-slate-200 font-medium truncate">{item.title}</p>
                    <p className="text-[11px] text-slate-400 dark:text-slate-500 font-medium">
                      {item.subtitle}
                      <span className="mx-1.5 text-slate-300 dark:text-slate-600">·</span>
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
