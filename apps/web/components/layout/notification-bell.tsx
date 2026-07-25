'use client';

import React, { useEffect, useRef, useState, useCallback } from 'react';
import Link from 'next/link';
import { Bell } from 'lucide-react';

interface Notification {
  id: string;
  title: string;
  message: string;
  read_at?: string | null;
  created_at: string;
}

const POLL_MS = 20000;
const MAX_BACKOFF_MS = 300000; // 5 minute cap
const BASE_BACKOFF_MS = 30000; // start at 30s on errors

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

// NotificationBell is shared by both the personal topbar and the org header
// — a notification (e.g. a NotificationAgent reminder firing) isn't specific
// to either edition, so this renders identically in both rather than having
// two near-duplicate implementations.
export function NotificationBell() {
  const [notifications, setNotifications] = useState<Notification[]>([]);
  const [unreadCount, setUnreadCount] = useState(0);
  const [open, setOpen] = useState(false);
  const menuRef = useRef<HTMLDivElement>(null);
  const backoffRef = useRef(0);
  const timerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const visibleRef = useRef(true);

  // Recursive setTimeout (not setInterval) so each tick can read the latest
  // backoff value — a fixed-period setInterval would keep firing at the
  // original cadence forever since its delay is locked in when created,
  // which silently defeated the backoff below in an earlier version of this.
  const scheduleRef = useRef<() => void>(() => {});

  const load = useCallback(async () => {
    // Skip polling when the tab / Window is backgrounded (battery / CPU friendly).
    if (!visibleRef.current) return;
    try {
      const res = await fetch('/api/notifications');
      if (!res.ok) throw new Error(`HTTP ${res.status}`);
      const data = await res.json();
      setNotifications(data.data?.notifications || []);
      setUnreadCount(data.data?.unread_count || 0);
      // Reset backoff on success
      backoffRef.current = 0;
    } catch {
      // Exponential backoff: after N consecutive failures wait longer.
      const current = backoffRef.current;
      const next = current === 0 ? BASE_BACKOFF_MS : Math.min(current * 2, MAX_BACKOFF_MS);
      backoffRef.current = next;
    }
  }, []);

  // Polling with visibility-aware scheduling and error backoff.
  useEffect(() => {
    scheduleRef.current = () => {
      const delay = backoffRef.current > 0 ? backoffRef.current : POLL_MS;
      timerRef.current = setTimeout(async () => {
        await load();
        scheduleRef.current();
      }, delay);
    };

    load();
    scheduleRef.current();

    // Pause / resume on tab visibility change.
    const onVisibility = () => {
      const hidden = document.hidden;
      visibleRef.current = !hidden;
      if (hidden) {
        // Tab hidden — stop polling.
        if (timerRef.current) {
          clearTimeout(timerRef.current);
          timerRef.current = null;
        }
      } else {
        // Tab visible again — reload immediately and restart the timer chain.
        load();
        if (!timerRef.current) scheduleRef.current();
      }
    };

    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      if (timerRef.current) clearTimeout(timerRef.current);
      document.removeEventListener('visibilitychange', onVisibility);
    };
  }, [load]);

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (menuRef.current && !menuRef.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onClick);
    return () => document.removeEventListener('mousedown', onClick);
  }, []);

  const markRead = async (id: string) => {
    setNotifications((prev) => prev.map((n) => (n.id === id ? { ...n, read_at: new Date().toISOString() } : n)));
    setUnreadCount((c) => Math.max(0, c - 1));
    try {
      await fetch(`/api/notifications/${id}/read`, { method: 'POST' });
    } catch {
      // Best-effort — the next poll reconciles state either way.
    }
  };

  const markAllRead = async () => {
    setNotifications((prev) => prev.map((n) => ({ ...n, read_at: n.read_at || new Date().toISOString() })));
    setUnreadCount(0);
    try {
      await fetch('/api/notifications/read-all', { method: 'POST' });
    } catch {
      // Best-effort — the next poll reconciles state either way.
    }
  };

  return (
    <div className="relative" ref={menuRef}>
      <button
        onClick={() => setOpen((v) => !v)}
        aria-label={unreadCount > 0 ? `Notifications (${unreadCount} unread)` : 'Notifications'}
        title="Notifications"
        data-tour="notifications"
        className="relative h-9 w-9 flex items-center justify-center rounded-full text-slate-500 dark:text-av-mist hover:bg-slate-100 dark:hover:bg-white/[0.08] transition-colors duration-150"
      >
        <Bell size={16} />
        {unreadCount > 0 && (
          <span className="absolute top-1 right-1 h-4 min-w-[16px] px-0.5 flex items-center justify-center rounded-full bg-rose-500 text-white text-[9px] font-bold leading-none">
            {unreadCount > 9 ? '9+' : unreadCount}
          </span>
        )}
      </button>

      {open && (
        <div className="absolute right-0 top-11 w-80 max-w-[90vw] bg-white dark:bg-av-surface border border-slate-200 dark:border-white/[0.08] rounded-xl shadow-lg z-modal overflow-hidden">
          <div className="flex items-center justify-between px-4 py-2.5 border-b border-slate-100 dark:border-white/[0.08]">
            <span className="text-xs font-bold text-slate-700 dark:text-white">Notifications</span>
            {unreadCount > 0 && (
              <button
                onClick={markAllRead}
                className="text-[11px] font-semibold text-indigo-500 hover:text-indigo-400 transition"
              >
                Mark all read
              </button>
            )}
          </div>
          <div className="max-h-80 overflow-y-auto custom-scrollbar">
            {notifications.length === 0 ? (
              <p className="px-4 py-6 text-xs text-center text-slate-400 dark:text-av-faint">
                Nothing yet — reminders you schedule will show up here when they're due.
              </p>
            ) : (
              notifications.map((n) => (
                <button
                  key={n.id}
                  onClick={() => !n.read_at && markRead(n.id)}
                  className={`block w-full text-left px-4 py-2.5 border-b border-slate-50 dark:border-white/[0.05] last:border-0 transition ${
                    n.read_at ? 'opacity-60' : 'hover:bg-slate-50 dark:hover:bg-white/[0.05]'
                  }`}
                >
                  <div className="flex items-start gap-2">
                    {!n.read_at && <span className="mt-1.5 h-1.5 w-1.5 rounded-full bg-indigo-500 shrink-0" />}
                    <div className="min-w-0 flex-1">
                      <p className="text-xs font-semibold text-slate-800 dark:text-white truncate">{n.title}</p>
                      <p className="text-[11px] text-slate-500 dark:text-av-faint line-clamp-2">{n.message}</p>
                      <p className="text-[10px] text-slate-400 dark:text-av-faint mt-0.5">{timeAgo(n.created_at)}</p>
                    </div>
                  </div>
                </button>
              ))
            )}
          </div>
          <Link
            href="/notifications"
            onClick={() => setOpen(false)}
            className="block px-4 py-2.5 text-center text-[11px] font-semibold text-indigo-500 hover:text-indigo-400 border-t border-slate-100 dark:border-white/[0.08] transition"
          >
            View all
          </Link>
        </div>
      )}
    </div>
  );
}
export default NotificationBell;
