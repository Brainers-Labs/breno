'use client';

import React, { useEffect } from 'react';
import Link from 'next/link';
import { usePathname, useRouter } from 'next/navigation';
import {
  House,
  Library,
  Hash,
  Sparkles,
  Plus,
  Grip,
} from 'lucide-react';
import { useIsStandalone } from '@/hooks/use-is-standalone';
import { cn } from '@/lib/utils';

interface FloatingNavProps {
  onOpenSidebar?: () => void;
}

export function FloatingBottomNav({ onOpenSidebar }: FloatingNavProps) {
  const pathname = usePathname() || '';
  const router = useRouter();
  const isPWA = useIsStandalone();

  // Primary navigation items on the floating pill
  const isHome = pathname === '/home';
  const isKnowledge = pathname.startsWith('/knowledge');
  const isIntegrations = pathname.startsWith('/integrations');

  // Tell the page the nav is on screen, so the Ask Breno button can sit above it instead of
  // underneath (see globals.css). Only while it is actually shown: an installed PWA.
  useEffect(() => {
    if (!isPWA) return;
    const root = document.documentElement;
    root.setAttribute('data-floating-nav', '');
    return () => root.removeAttribute('data-floating-nav');
  }, [isPWA]);

  // Quick Action: Add Content
  const handleAddContent = () => {
    window.dispatchEvent(new CustomEvent('open-add-content'));
  };

  // Quick Action: Ask Breno / Chat
  const handleAskBreno = () => {
    router.push('/chat');
  };

  return (
    <nav
      aria-label="Mobile Navigation"
      className={cn(
        'pointer-events-none fixed inset-x-0 bottom-0 z-sidebar flex items-center justify-between px-4 pb-[max(1rem,env(safe-area-inset-bottom))] pt-2 md:hidden',
        // Visible on mobile PWA mode or small screens
        !isPWA && 'hidden' // Only render in standalone PWA as requested
      )}
    >
      {/* Left Pill: Core Navigation */}
      <div className="pointer-events-auto flex items-center gap-1 rounded-full border border-hairline bg-surface/90 p-1.5 shadow-elevated backdrop-blur-md">
        <Link
          href="/home"
          aria-label="Home"
          className={cn(
            'flex h-11 w-11 items-center justify-center rounded-full transition-all',
            isHome
              ? 'border border-hairline-strong bg-surface text-primary shadow-sm'
              : 'text-secondary hover:bg-surface-subtle hover:text-primary'
          )}
        >
          <House size={19} strokeWidth={isHome ? 2.2 : 1.8} />
        </Link>

        <Link
          href="/knowledge"
          aria-label="Knowledge"
          className={cn(
            'flex h-11 w-11 items-center justify-center rounded-full transition-all',
            isKnowledge
              ? 'border border-hairline-strong bg-surface text-primary shadow-sm'
              : 'text-secondary hover:bg-surface-subtle hover:text-primary'
          )}
        >
          <Library size={19} strokeWidth={isKnowledge ? 2.2 : 1.8} />
        </Link>

        <Link
          href="/integrations"
          aria-label="Sources"
          className={cn(
            'flex h-11 w-11 items-center justify-center rounded-full transition-all',
            isIntegrations
              ? 'border border-hairline-strong bg-surface text-primary shadow-sm'
              : 'text-secondary hover:bg-surface-subtle hover:text-primary'
          )}
        >
          <Hash size={19} strokeWidth={isIntegrations ? 2.2 : 1.8} />
        </Link>

        {onOpenSidebar && (
          <button
            type="button"
            onClick={onOpenSidebar}
            aria-label="More navigation"
            className="flex h-11 w-11 items-center justify-center rounded-full text-secondary transition-all hover:bg-surface-subtle hover:text-primary"
          >
            <Grip size={18} strokeWidth={1.8} />
          </button>
        )}
      </div>

      {/* Right Actions: Floating + and Ask Breno (Sparkles) */}
      <div className="pointer-events-auto flex items-center gap-2.5">
        {/* + Add Content Circular Button */}
        <button
          type="button"
          onClick={handleAddContent}
          aria-label="Add Content"
          className="flex h-12 w-12 items-center justify-center rounded-full border border-hairline bg-surface/95 text-primary shadow-elevated backdrop-blur-md transition-all active:scale-95 hover:bg-surface-subtle"
        >
          <Plus size={22} strokeWidth={2.2} />
        </button>

        {/* Sparkles / Ask Breno Circular Floating Action Button */}
        <button
          type="button"
          onClick={handleAskBreno}
          aria-label="Ask Breno"
          className="flex h-12 w-12 items-center justify-center rounded-full border border-hairline-strong bg-action-primary text-action-primary-text shadow-elevated transition-all active:scale-95 hover:bg-action-primary-hover"
        >
          <Sparkles size={21} strokeWidth={2.2} />
        </button>
      </div>
    </nav>
  );
}
