'use client';

import Link from 'next/link';
import { usePathname } from 'next/navigation';
import { useEffect, useState } from 'react';
import {
  Bot,
  BookOpenCheck,
  Brain,
  Building2,
  Download,
  LayoutGrid,
  MoreHorizontal,
  Network,
  Plus,
  Settings,
  Sparkles,
  User,
  Video,
  Workflow,
  ShieldCheck,
} from 'lucide-react';
import { getStoredUser, isWorkspaceAdmin } from '@/lib/auth';
import { NotificationBell } from '@/components/layout/notification-bell';
import { BottomSheet } from './bottom-sheet';

// Mobile nav for every workspace — replaces PersonalRail below the `md`
// breakpoint. Same *shape* as the reference video's pattern (a grouped pill
// of primary destinations + separate floating action buttons), expressed in
// our own palette: the reference's floating accent was an orange "AI chat"
// circle, ours is Ask Breno in violet — the app's own established AI accent
// color (already used for the sparkle/AI language in Write-with-Breno, the
// card tour, etc.) rather than copying their orange.
const PILL_ITEMS = [
  { label: 'Library', href: '/library', icon: LayoutGrid },
  { label: 'Review', href: '/review', icon: BookOpenCheck },
];

const MORE_ITEMS = [
  { label: 'Memory', href: '/memory', icon: Brain },
  { label: 'Approvals', href: '/approvals', icon: ShieldCheck },
  { label: 'Meetings', href: '/meetings', icon: Video },
  { label: 'Agents', href: '/agents', icon: Bot },
  { label: 'Workflows', href: '/workflows', icon: Workflow },
  { label: 'Knowledge Map', href: '/graph', icon: Network },
  { label: 'Portability', href: '/knowledge', icon: Download },
  { label: 'Profile', href: '/profile', icon: User },
];

export function MobileBottomNav() {
  const pathname = usePathname();
  const [moreOpen, setMoreOpen] = useState(false);
  const [canManage, setCanManage] = useState(false);
  useEffect(() => setCanManage(isWorkspaceAdmin(getStoredUser())), []);
  const moreItems = canManage
    ? [...MORE_ITEMS, { label: 'Workspace', href: '/workspace', icon: Building2 }]
    : MORE_ITEMS;
  const isActive = (href: string) => pathname === href || pathname.startsWith(href + '/');

  return (
    <>
      <div className="fixed bottom-0 left-0 right-0 z-sidebar pb-[calc(env(safe-area-inset-bottom)+12px)] pt-2 flex items-end justify-center gap-3 px-4 pointer-events-none">
        {/* Grouped pill: primary destinations */}
        <nav className="pointer-events-auto flex items-center gap-1 h-14 px-2 rounded-full bg-paper-0 dark:bg-ink-900 border border-ink-150 dark:border-ink-700 shadow-lg">
          {PILL_ITEMS.map(({ label, href, icon: Icon }) => {
            const active = isActive(href);
            return (
              <Link
                key={href}
                href={href}
                aria-label={label}
                className={`relative h-10 w-10 flex items-center justify-center rounded-full transition ${
                  active ? 'bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000' : 'text-ink-500'
                }`}
              >
                <Icon size={19} />
              </Link>
            );
          })}
          <button
            onClick={() => setMoreOpen(true)}
            aria-label="More"
            className="relative h-10 w-10 flex items-center justify-center rounded-full text-ink-500"
          >
            <MoreHorizontal size={19} />
          </button>
        </nav>

        {/* Floating add-content action */}
        <button
          onClick={() => window.dispatchEvent(new CustomEvent('open-add-content'))}
          aria-label="Add content"
          data-tour="add-content"
          className="pointer-events-auto h-14 w-14 shrink-0 flex items-center justify-center rounded-full bg-ink-1000 dark:bg-paper-0 text-paper-0 dark:text-ink-1000 shadow-lg active:scale-95 transition"
        >
          <Plus size={22} />
        </button>

        {/* Floating Ask Breno action — the app's own violet AI accent,
            standing in for the reference's orange AI-chat circle. */}
        <Link
          href="/assistant"
          aria-label="Ask Breno"
          className="pointer-events-auto h-14 w-14 shrink-0 flex items-center justify-center rounded-full text-white shadow-lg active:scale-95 transition"
          style={{ background: 'linear-gradient(135deg, #8A5CF6, #6C3CE9)' }}
        >
          <Sparkles size={22} />
        </Link>
      </div>

      <BottomSheet open={moreOpen} onClose={() => setMoreOpen(false)} title="More">
        <div className="grid grid-cols-3 gap-2 px-3">
          {moreItems.map(({ label, href, icon: Icon }) => (
            <Link
              key={href}
              href={href}
              onClick={() => setMoreOpen(false)}
              className={`flex flex-col items-center gap-2 py-4 rounded-2xl transition ${
                isActive(href) ? 'bg-ink-075 dark:bg-ink-700 text-ink-1000 dark:text-paper-0' : 'text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700'
              }`}
            >
              <Icon size={20} />
              <span className="text-[11px] font-semibold text-center">{label}</span>
            </Link>
          ))}
          <button
            onClick={() => { setMoreOpen(false); window.dispatchEvent(new Event('open-settings')); }}
            className="flex flex-col items-center gap-2 py-4 rounded-2xl text-ink-500 hover:bg-ink-075 dark:hover:bg-ink-700 transition"
          >
            <Settings size={20} />
            <span className="text-[11px] font-semibold">Settings</span>
          </button>
          <div className="flex flex-col items-center gap-2 py-4">
            <NotificationBell />
            <span className="text-[11px] font-semibold text-ink-500">Alerts</span>
          </div>
        </div>
      </BottomSheet>
    </>
  );
}
export default MobileBottomNav;
