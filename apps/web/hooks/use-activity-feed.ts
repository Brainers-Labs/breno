'use client';

import { useEffect, useState } from 'react';

export type ActivityKind = 'document' | 'conflict' | 'alert';

export interface ActivityItem {
  id: string;
  kind: ActivityKind;
  title: string;
  subtitle: string;
  createdAt: string;
}

interface FeedState {
  items: ActivityItem[];
  loading: boolean;
  error: boolean;
}

async function fetchData<T>(url: string): Promise<T | null> {
  try {
    const res = await fetch(url);
    const body = await res.json();
    if (res.ok && body?.success) return body.data as T;
    return null;
  } catch {
    return null;
  }
}

interface DocumentRow {
  id: string;
  title: string;
  status: string;
  created_at: string;
}
interface ConflictRow {
  id: string;
  entity_type?: string;
  property_name: string;
  created_at: string;
}
interface AlertRow {
  id: string;
  alert_type: string;
  severity: string;
  message: string;
  created_at: string;
}

// useActivityFeed merges recent documents, knowledge conflicts, and trust
// alerts into one time-sorted stream. Every item is real; endpoints that fail
// are simply skipped, and an empty result yields an honest empty state.
export function useActivityFeed(limit = 20): FeedState {
  const [state, setState] = useState<FeedState>({ items: [], loading: true, error: false });

  useEffect(() => {
    let active = true;

    Promise.all([
      fetchData<DocumentRow[]>('/api/documents'),
      fetchData<ConflictRow[]>('/api/trust/conflicts'),
      fetchData<AlertRow[]>('/api/trust/alerts'),
    ])
      .then(([docs, conflicts, alerts]) => {
        if (!active) return;

        const items: ActivityItem[] = [];

        (docs ?? []).forEach((d) =>
          items.push({
            id: `doc-${d.id}`,
            kind: 'document',
            title: d.title || 'Untitled document',
            subtitle: `Document ${d.status ?? 'added'}`,
            createdAt: d.created_at,
          })
        );
        (conflicts ?? []).forEach((c) =>
          items.push({
            id: `conflict-${c.id}`,
            kind: 'conflict',
            title: `Conflict on ${c.property_name || 'a property'}`,
            subtitle: c.entity_type ? `${c.entity_type} · needs review` : 'Needs review',
            createdAt: c.created_at,
          })
        );
        (alerts ?? []).forEach((a) =>
          items.push({
            id: `alert-${a.id}`,
            kind: 'alert',
            title: a.message || `${a.alert_type} alert`,
            subtitle: `${a.severity ?? 'info'} severity`,
            createdAt: a.created_at,
          })
        );

        items.sort((a, b) => new Date(b.createdAt).getTime() - new Date(a.createdAt).getTime());

        const anySource = docs != null || conflicts != null || alerts != null;
        setState({ items: items.slice(0, limit), loading: false, error: !anySource });
      })
      .catch(() => {
        if (active) setState({ items: [], loading: false, error: true });
      });

    return () => {
      active = false;
    };
  }, [limit]);

  return state;
}
