'use client';

// The app's left sidebar: workspace header (switcher + collapse), Chats
// (New Chat + history), the main nav, the Credits card wired to the real coin
// wallet, and the footer row (bell, theme toggle, avatar menu).

import Link from 'next/link';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import React, { useCallback, useEffect, useRef, useState } from 'react';
import {
  Brain,
  Cable,
  Check,
  ChevronDown,
  ChevronsUpDown,
  Grip,
  Hash,
  House,
  Library,
  Loader2,
  LogOut,
  Moon,
  PackageOpen,
  PanelLeft,
  PencilLine,
  Plus,
  Sparkles,
  Sun,
  User as UserIcon,
  Bell as BellIcon,
} from 'lucide-react';
import { useAuth } from '@/contexts/auth-context';
import { useTheme } from '@/components/providers/theme-provider';
import { NotificationBell } from '@/components/layout/notification-bell';
import { NewBadge } from '@/components/page/primitives';
import { MoreMenu, MORE_PATHS } from './more-menu';
import { CreditsCard } from './credits-card';
import { Logo } from '@/components/brand/Logo';
import { cn } from '@/lib/utils';

interface Conversation {
  id: string;
  title: string;
  last_activity: string;
}

interface Org {
  org_id: string;
  name: string;
  role: string;
  member_count?: number;
  is_active: boolean;
}

// MVP navigation (knowledge preservation & portability). Agents, routines,
// workflows, skills, Teach, artifacts and brands still exist in code but are
// hidden: next.config.ts redirects their routes to /knowledge.
export const NAV = [
  { label: 'Home', href: '/home', icon: House },
  { label: 'Knowledge', href: '/knowledge', icon: Library },
  { label: 'Sources', href: '/integrations', icon: Hash },
  { label: 'Memory', href: '/memory', icon: Brain },
  { label: 'Connect AI', href: '/connect-ai', icon: Cable, badge: true },
  { label: 'Export', href: '/export', icon: PackageOpen },
] as const;

const COLLAPSED_KEY = 'breno-sidebar-collapsed';

function isActive(pathname: string, href: string) {
  return pathname === href || pathname.startsWith(href + '/');
}

export function Sidebar({ mobileOpen, onMobileClose }: { mobileOpen: boolean; onMobileClose: () => void }) {
  const pathname = usePathname() || '';
  const search = useSearchParams();
  const router = useRouter();
  const [collapsed, setCollapsed] = useState(false);
  const [chatsOpen, setChatsOpen] = useState(true);
  const [conversations, setConversations] = useState<Conversation[]>([]);
  const [moreOpen, setMoreOpen] = useState(false);
  const moreRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    try {
      setCollapsed(localStorage.getItem(COLLAPSED_KEY) === '1');
    } catch {
      /* ignore */
    }
  }, []);

  const toggleCollapsed = () => {
    setCollapsed((c) => {
      try {
        localStorage.setItem(COLLAPSED_KEY, c ? '0' : '1');
      } catch {
        /* ignore */
      }
      return !c;
    });
  };

  const loadConversations = useCallback(() => {
    fetch('/api/search/conversations?limit=20')
      .then((r) => r.json())
      .then((d) => setConversations(Array.isArray(d.data) ? d.data : []))
      .catch(() => {});
  }, []);

  useEffect(() => {
    loadConversations();
    const onFocus = () => loadConversations();
    window.addEventListener('focus', onFocus);
    window.addEventListener('breno:conversations-changed', onFocus);
    return () => {
      window.removeEventListener('focus', onFocus);
      window.removeEventListener('breno:conversations-changed', onFocus);
    };
  }, [loadConversations]);

  // ⌘⇧O / Ctrl+Shift+O starts a new chat.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.shiftKey && e.key.toLowerCase() === 'o') {
        e.preventDefault();
        router.push('/chat');
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [router]);

  useEffect(() => {
    onMobileClose();
    setMoreOpen(false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [pathname]);

  const activeConversation = pathname === '/chat' ? search?.get('c') : null;
  const moreActive = MORE_PATHS.some((p) => isActive(pathname, p));
  const wide = !collapsed || mobileOpen;

  return (
    <>
      {mobileOpen && (
        <div className="fixed inset-0 z-header bg-brand-deep/30 md:hidden" onClick={onMobileClose} aria-hidden />
      )}
      <aside
        className={cn(
          'fixed inset-y-0 left-0 z-sidebar flex h-[100dvh] flex-col p-3 transition-[width,transform] duration-200 md:static md:translate-x-0',
          wide ? 'w-[264px]' : 'w-[92px]',
          mobileOpen ? 'translate-x-0' : '-translate-x-full',
        )}
        aria-label="Main navigation"
      >
        <div className="shell-panel shell-panel--aurora-top flex min-h-0 flex-1 flex-col">
        <WorkspaceHeader wide={wide} onCollapse={toggleCollapsed} />

        <div className="flex min-h-0 flex-1 flex-col overflow-y-auto px-2.5 pb-2 custom-scrollbar">
          {/* Chats */}
          {wide ? (
            <button
              type="button"
              onClick={() => setChatsOpen((v) => !v)}
              className="mt-3 flex h-8 items-center justify-between rounded-lg px-2.5 text-[13px] font-semibold text-secondary hover:text-primary"
              aria-expanded={chatsOpen}
            >
              Chats
              <ChevronDown size={14} className={cn('transition', !chatsOpen && '-rotate-90')} />
            </button>
          ) : (
            <div className="mt-3" />
          )}
          <Link
            href="/chat"
            title="New Chat"
            className={cn(
              'group flex h-9 items-center gap-2.5 rounded-lg px-2.5 text-sm font-semibold text-primary transition hover:bg-surface-subtle',
              !wide && 'justify-center px-0',
              pathname === '/chat' && !activeConversation && 'bg-surface-subtle',
            )}
          >
            <PencilLine size={16} className="shrink-0" />
            {wide && (
              <>
                <span className="flex-1">New Chat</span>
                <kbd className="font-sans text-[10px] font-medium text-muted opacity-0 transition group-hover:opacity-100">
                  ⌘⇧O
                </kbd>
              </>
            )}
          </Link>
          {wide && chatsOpen && conversations.length > 0 && (
            <div className="mb-1 mt-0.5 space-y-px">
              {conversations.slice(0, 8).map((c) => (
                <Link
                  key={c.id}
                  href={`/chat?c=${c.id}`}
                  title={c.title}
                  className={cn(
                    'block truncate rounded-lg py-1.5 pl-9 pr-2.5 text-[13px] transition',
                    activeConversation === c.id
                      ? 'bg-surface-subtle font-medium text-primary'
                      : 'text-secondary hover:bg-surface-subtle hover:text-primary',
                  )}
                >
                  {c.title || 'Untitled chat'}
                </Link>
              ))}
            </div>
          )}

          <nav className="mt-1.5 space-y-0.5">
            {NAV.map((item) => {
              const Icon = item.icon;
              const active = isActive(pathname, item.href);
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  title={item.label}
                  aria-current={active ? 'page' : undefined}
                  className={cn(
                    'flex h-9 items-center gap-2.5 rounded-lg px-2.5 text-sm font-medium transition',
                    !wide && 'justify-center px-0',
                    active
                      ? 'bg-action-primary text-action-primary-text'
                      : 'text-primary hover:bg-surface-subtle',
                  )}
                >
                  <Icon size={16} strokeWidth={1.75} className="shrink-0" />
                  {wide && <span className="flex-1 truncate">{item.label}</span>}
                  {wide && 'badge' in item && item.badge && !active && <NewBadge />}
                </Link>
              );
            })}
            <div className="relative" ref={moreRef}>
              <button
                type="button"
                onClick={() => setMoreOpen((v) => !v)}
                aria-expanded={moreOpen}
                title="More"
                className={cn(
                  'flex h-9 w-full items-center gap-2.5 rounded-lg px-2.5 text-sm font-medium transition',
                  !wide && 'justify-center px-0',
                  moreActive ? 'bg-action-primary text-action-primary-text' : 'text-primary hover:bg-surface-subtle',
                )}
              >
                <Grip size={16} strokeWidth={1.75} className="shrink-0" />
                {wide && <span className="flex-1 text-left">More</span>}
              </button>
              {moreOpen && <MoreMenu anchor={moreRef} onClose={() => setMoreOpen(false)} />}
            </div>
          </nav>
        </div>

        <div className="space-y-2 px-2.5 pb-3">
          {wide && <CreditsCard />}
          <FooterRow wide={wide} />
        </div>
        </div>
      </aside>
    </>
  );
}

function WorkspaceHeader({ wide, onCollapse }: { wide: boolean; onCollapse: () => void }) {
  const { user, switchOrg } = useAuth();
  const [orgs, setOrgs] = useState<Org[]>([]);
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    fetch('/api/organizations')
      .then((r) => r.json())
      .then((d) => setOrgs(d?.data?.organizations ?? []))
      .catch(() => {});
  }, []);

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onClick);
    return () => document.removeEventListener('mousedown', onClick);
  }, []);

  const active = orgs.find((o) => o.is_active) || orgs[0];
  const name = active?.name || 'Breno';

  const pick = async (id: string) => {
    if (busy || id === active?.org_id) return setOpen(false);
    setBusy(true);
    const res = await switchOrg(id);
    if (res.success && res.home) {
      window.location.assign(res.home);
      return;
    }
    setBusy(false);
    setOpen(false);
  };

  return (
    <div ref={ref} className="relative px-3 pb-1 pt-4">
      <Link href="/knowledge" aria-label="Breno home" className={cn('mb-3 flex items-center px-1', !wide && 'justify-center')}>
        <Logo final size={30} showWordmark={wide} wordmarkClassName="text-[1.35rem]" />
      </Link>
      <div className="relative flex items-center gap-1 rounded-xl bg-surface-subtle p-1">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className={cn('flex min-w-0 flex-1 items-center gap-2.5 rounded-lg p-1 text-left hover:bg-surface', !wide && 'justify-center')}
        aria-haspopup="menu"
        aria-expanded={open}
        title={name}
      >
        <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-[9px] bg-primary text-[15px] font-bold text-inverted">
          {busy ? <Loader2 size={14} className="animate-spin" /> : name.slice(0, 1).toUpperCase()}
        </span>
        {wide && (
          <>
            <span className="min-w-0 flex-1">
              <span className="block truncate text-sm font-semibold leading-tight text-primary">{name}</span>
              <span className="block truncate text-[11px] leading-tight text-secondary">{user?.name || user?.email || ''}</span>
            </span>
            <ChevronsUpDown size={14} className="shrink-0 text-secondary" />
          </>
        )}
      </button>
      {wide && (
        <button
          type="button"
          onClick={onCollapse}
          aria-label="Collapse sidebar"
          title="Collapse sidebar"
          className="hidden h-8 w-8 shrink-0 items-center justify-center rounded-lg text-secondary hover:bg-surface-subtle hover:text-primary md:flex"
        >
          <PanelLeft size={16} />
        </button>
      )}
      {!wide && (
        <button
          type="button"
          onClick={onCollapse}
          aria-label="Expand sidebar"
          className="absolute -right-3 top-5 hidden h-6 w-6 items-center justify-center rounded-full border border-hairline bg-surface text-secondary shadow-card hover:text-primary md:flex"
        >
          <PanelLeft size={12} />
        </button>
      )}
      </div>
      {open && (
        <div className="absolute left-3 right-3 top-[104px] z-modal rounded-xl border border-hairline bg-surface p-1.5 shadow-elevated">
          <p className="px-2.5 py-1 text-[10px] font-bold uppercase tracking-widest text-secondary">Workspaces</p>
          <div className="max-h-64 overflow-y-auto">
            {orgs.map((o) => (
              <button
                key={o.org_id}
                type="button"
                onClick={() => pick(o.org_id)}
                className="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-left text-xs hover:bg-surface-subtle"
              >
                <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md bg-surface-subtle text-[10px] font-bold text-primary">
                  {o.name.slice(0, 1).toUpperCase()}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate font-semibold text-primary">{o.name}</span>
                  <span className="block truncate text-[10px] capitalize text-secondary">
                    {o.role} · {!o.member_count || o.member_count <= 1 ? 'Just you' : `${o.member_count} people`}
                  </span>
                </span>
                {o.is_active && <Check size={13} className="shrink-0 text-primary" />}
              </button>
            ))}
          </div>
          <Link
            href="/organizations/new"
            onClick={() => setOpen(false)}
            className="mt-1 flex w-full items-center gap-2 rounded-lg border-t border-hairline px-2.5 py-2 text-xs font-semibold text-primary hover:bg-surface-subtle"
          >
            <Plus size={13} /> New workspace
          </Link>
        </div>
      )}
    </div>
  );
}

function FooterRow({ wide }: { wide: boolean }) {
  const { theme, toggleTheme } = useTheme();
  const { user, logout } = useAuth();
  const [open, setOpen] = useState(false);
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', onClick);
    return () => document.removeEventListener('mousedown', onClick);
  }, []);

  const initials = (user?.name || user?.email || '?')
    .split(/\s+/)
    .map((p) => p[0])
    .join('')
    .slice(0, 2)
    .toUpperCase();

  return (
    <div ref={ref} className={cn('relative flex items-center gap-1 px-1', wide ? 'justify-between' : 'flex-col')}>
      {wide && <span className="flex-1 text-xs text-secondary">Signed in</span>}
      <NotificationBell placement="up" />
      <button
        type="button"
        onClick={toggleTheme}
        aria-label={theme === 'dark' ? 'Switch to light mode' : 'Switch to dark mode'}
        title={theme === 'dark' ? 'Light mode' : 'Dark mode'}
        className="flex h-8 w-8 items-center justify-center rounded-full text-secondary transition hover:bg-surface-subtle hover:text-primary"
      >
        {theme === 'dark' ? <Sun size={15} /> : <Moon size={15} />}
      </button>
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-label="Account menu"
        aria-haspopup="menu"
        aria-expanded={open}
        className="flex h-8 w-8 items-center justify-center rounded-full bg-gradient-intelligence text-[11px] font-bold text-action-primary-text"
      >
        {initials}
      </button>
      {open && (
        <div className="absolute bottom-10 left-0 right-0 z-modal min-w-[200px] rounded-xl border border-hairline bg-surface p-1.5 shadow-elevated">
          <div className="border-b border-hairline px-2.5 pb-2 pt-1">
            <p className="truncate text-xs font-semibold text-primary">{user?.name}</p>
            <p className="truncate text-[11px] text-secondary">{user?.email}</p>
          </div>
          <Link href="/profile" className="mt-1 flex items-center gap-2 rounded-lg px-2.5 py-2 text-xs text-primary hover:bg-surface-subtle">
            <UserIcon size={13} /> Profile
          </Link>
          <Link href="/notifications" className="flex items-center gap-2 rounded-lg px-2.5 py-2 text-xs text-primary hover:bg-surface-subtle">
            <BellIcon size={13} /> All notifications
          </Link>
          <Link href="/connect-ai" className="flex items-center gap-2 rounded-lg px-2.5 py-2 text-xs text-primary hover:bg-surface-subtle">
            <Sparkles size={13} /> Connect your AI tools
          </Link>
          <button
            type="button"
            onClick={() => logout()}
            className="flex w-full items-center gap-2 rounded-lg px-2.5 py-2 text-xs text-primary hover:bg-surface-subtle"
          >
            <LogOut size={13} /> Sign out
          </button>
        </div>
      )}
    </div>
  );
}
