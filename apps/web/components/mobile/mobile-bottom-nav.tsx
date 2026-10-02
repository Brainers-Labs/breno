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
// our own palette: the floating Ask Breno action uses the app's brand
// gradient (the same orange sweep used for hero numerals/primary CTAs
// elsewhere) rather than a one-off accent color.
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
        <nav className="pointer-events-auto flex items-center gap-1 h-14 px-2 rounded-full bg-surface border border-hairline shadow-lg">
          {PILL_ITEMS.map(({ label, href, icon: Icon }) => {
            const active = isActive(href);
            return (
              <Link
                key={href}
                href={href}
                aria-label={label}
                className={`relative h-10 w-10 flex items-center justify-center rounded-full transition ${
                  active ? 'bg-primary text-canvas' : 'text-secondary'
                }`}
              >
                <Icon size={19} />
              </Link>
            );
          })}
          <button
            onClick={() => setMoreOpen(true)}
            aria-label="More"
            className="relative h-10 w-10 flex items-center justify-center rounded-full text-secondary"
          >
            <MoreHorizontal size={19} />
          </button>
        </nav>

        {/* Floating add-content action */}
        <button
          onClick={() => window.dispatchEvent(new CustomEvent('open-add-content'))}
          aria-label="Add content"
          data-tour="add-content"
          className="pointer-events-auto h-14 w-14 shrink-0 flex items-center justify-center rounded-full bg-primary text-canvas shadow-lg active:scale-95 transition"
        >
          <Plus size={22} />
        </button>

        {/* Floating Ask Breno action — the app's brand gradient (the same
            orange sweep used for hero numerals/primary CTAs elsewhere),
            standing in for what used to be a one-off violet fill here. */}
        <Link
          href="/assistant"
          aria-label="Ask Breno"
          className="pointer-events-auto h-14 w-14 shrink-0 flex items-center justify-center rounded-full text-action-primary-text shadow-lg active:scale-95 transition bg-gradient-intelligence"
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
                isActive(href) ? 'bg-surface-subtle text-primary' : 'text-secondary hover:bg-surface-subtle'
              }`}
            >
              <Icon size={20} />
              <span className="text-[11px] font-semibold text-center">{label}</span>
            </Link>
          ))}
          <button
            onClick={() => { setMoreOpen(false); window.dispatchEvent(new Event('open-settings')); }}
            className="flex flex-col items-center gap-2 py-4 rounded-2xl text-secondary hover:bg-surface-subtle transition"
          >
            <Settings size={20} />
            <span className="text-[11px] font-semibold">Settings</span>
          </button>
          <div className="flex flex-col items-center gap-2 py-4">
            <NotificationBell />
            <span className="text-[11px] font-semibold text-secondary">Alerts</span>
          </div>
        </div>
      </BottomSheet>
    </>
  );
}
export default MobileBottomNav;
