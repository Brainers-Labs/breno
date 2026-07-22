'use client';

import { useCallback, useEffect, useMemo, useState } from 'react';
import { Bell, Check, CheckCheck, Loader2, Search } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';

interface Notification {
  id: string;
  title: string;
  message: string;
  read_at?: string | null;
  created_at: string;
}

type Filter = 'all' | 'unread';

function timeAgo(iso: string): string {
  const seconds = Math.floor((Date.now() - new Date(iso).getTime()) / 1000);
  if (seconds < 60) return 'just now';
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  return `${days}d ago`;
}

// The topbar bell only ever shows the most recent handful in a popover —
// this is the full history behind it: every notification the account has
// received (up to the backend's 100 cap), with search and a read/unread
// filter, reusing the exact same endpoints the bell already calls.
export default function NotificationsPage() {
  const [notifications, setNotifications] = useState<Notification[]>([]);
  const [loading, setLoading] = useState(true);
  const [filter, setFilter] = useState<Filter>('all');
  const [query, setQuery] = useState('');

  const load = useCallback(async () => {
    try {
      const res = await fetch('/api/notifications?limit=100');
      if (!res.ok) return;
      const data = await res.json();
      setNotifications(data.data?.notifications || []);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => { load(); }, [load]);

  const markRead = async (id: string) => {
    setNotifications(prev => prev.map(n => (n.id === id ? { ...n, read_at: new Date().toISOString() } : n)));
    try {
      await fetch(`/api/notifications/${id}/read`, { method: 'POST' });
    } catch {
      // Best-effort — a subsequent load() reconciles state either way.
    }
  };

  const markAllRead = async () => {
    setNotifications(prev => prev.map(n => ({ ...n, read_at: n.read_at || new Date().toISOString() })));
    try {
      await fetch('/api/notifications/read-all', { method: 'POST' });
    } catch {
      // Best-effort.
    }
  };

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return notifications.filter(n => {
      if (filter === 'unread' && n.read_at) return false;
      if (!q) return true;
      return n.title.toLowerCase().includes(q) || n.message.toLowerCase().includes(q);
    });
  }, [notifications, filter, query]);

  const unreadCount = notifications.filter(n => !n.read_at).length;

  return (
    <DashboardLayout title="Notifications">
      <div className="space-y-6 max-w-3xl mx-auto font-sans">
        <div className="flex items-center justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight flex items-center gap-2">
              <Bell size={22} /> Notifications
            </h2>
            <p className="text-sm text-slate-500 mt-1">Everything that's been delivered to your inbox, most recent first.</p>
          </div>
          {unreadCount > 0 && (
            <button
              onClick={markAllRead}
              className="flex items-center gap-1.5 px-3.5 py-2 rounded-lg border border-slate-200 dark:border-slate-800 text-xs font-bold text-slate-700 dark:text-slate-300 hover:border-slate-400 dark:hover:border-slate-700 transition shrink-0"
            >
              <CheckCheck size={14} /> Mark all read
            </button>
          )}
        </div>

        <div className="flex flex-col sm:flex-row items-stretch sm:items-center gap-2.5">
          <div className="flex items-center gap-2 h-10 px-3.5 rounded-lg border border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-950 flex-1">
            <Search size={14} className="text-slate-400 shrink-0" />
            <input
              value={query}
              onChange={e => setQuery(e.target.value)}
              placeholder="Search notifications"
              className="flex-1 bg-transparent text-sm outline-none text-slate-700 dark:text-slate-300 placeholder:text-slate-400"
            />
          </div>
          <div className="flex items-center gap-1 p-1 rounded-lg bg-slate-100 dark:bg-slate-900 border border-slate-200 dark:border-slate-800 shrink-0">
            {(['all', 'unread'] as const).map(f => (
              <button
                key={f}
                onClick={() => setFilter(f)}
                className={`px-3 py-1.5 rounded-md text-xs font-bold capitalize transition ${
                  filter === f
                    ? 'bg-white dark:bg-slate-800 text-indigo-500 shadow-sm'
                    : 'text-slate-500 hover:text-slate-700 dark:hover:text-slate-300'
                }`}
              >
                {f}{f === 'unread' && unreadCount > 0 ? ` (${unreadCount})` : ''}
              </button>
            ))}
          </div>
        </div>

        {loading ? (
          <div className="py-16 flex flex-col items-center gap-3 text-slate-400">
            <Loader2 size={22} className="animate-spin" />
            <p className="text-sm">Loading notifications…</p>
          </div>
        ) : filtered.length === 0 ? (
          <div className="py-16 flex flex-col items-center gap-2 text-center text-slate-400">
            <Bell size={22} />
            <p className="text-sm font-semibold text-slate-600 dark:text-slate-300">
              {query || filter === 'unread' ? 'Nothing matches' : 'Nothing yet'}
            </p>
            <p className="text-xs max-w-xs">
              {query || filter === 'unread'
                ? 'Try a different search or switch back to All.'
                : "Reminders you schedule with NotificationAgent will show up here when they're due."}
            </p>
          </div>
        ) : (
          <div className="divide-y divide-slate-100 dark:divide-slate-800 border border-slate-200 dark:border-slate-800 rounded-2xl overflow-hidden bg-white/90 dark:bg-slate-900/40">
            {filtered.map(n => (
              <div
                key={n.id}
                className={`flex items-start gap-3 px-4 py-3.5 transition ${n.read_at ? 'opacity-60' : 'bg-indigo-500/[0.03]'}`}
              >
                {!n.read_at && <span className="mt-1.5 h-1.5 w-1.5 rounded-full bg-indigo-500 shrink-0" />}
                <div className={`min-w-0 flex-1 ${n.read_at ? 'pl-3.5' : ''}`}>
                  <p className="text-sm font-semibold text-slate-800 dark:text-slate-200">{n.title}</p>
                  <p className="text-xs text-slate-500 dark:text-slate-400 mt-0.5">{n.message}</p>
                  <p className="text-[10px] text-slate-400 dark:text-slate-500 mt-1">{timeAgo(n.created_at)}</p>
                </div>
                {!n.read_at && (
                  <button
                    onClick={() => markRead(n.id)}
                    aria-label="Mark read"
                    title="Mark read"
                    className="shrink-0 h-7 w-7 flex items-center justify-center rounded-full text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800 hover:text-slate-700 dark:hover:text-slate-200 transition"
                  >
                    <Check size={14} />
                  </button>
                )}
              </div>
            ))}
          </div>
        )}
      </div>
    </DashboardLayout>
  );
}
