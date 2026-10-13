'use client';

import Link from 'next/link';
import React, { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { BarChart3, CreditCard, FolderLock, Scale, ScrollText, Settings, ShieldCheck, Users } from 'lucide-react';

const PRIMARY = [
  { label: 'Team', href: '/team', icon: Users },
  { label: 'Audit', href: '/audit', icon: ScrollText },
  { label: 'Usage', href: '/analytics', icon: BarChart3 },
  { label: 'Billing', href: '/billing', icon: CreditCard },
  { label: 'Settings', href: '/settings', icon: Settings },
];

// Who can see what, and where every answer came from.
const BRENO = [
  { label: 'Spaces', href: '/spaces', icon: FolderLock },
  { label: 'Permissions', href: '/governance', icon: Scale },
  { label: 'Provenance', href: '/trust', icon: ShieldCheck },
];

export const MORE_PATHS = [...PRIMARY, ...BRENO].map((i) => i.href).concat(['/profile', '/notifications']);

// Rendered in a portal: the sidebar's nav is a scroll container and would clip
// a menu that opens beside or below it.
export function MoreMenu({ onClose, anchor }: { onClose: () => void; anchor: React.RefObject<HTMLElement | null> }) {
  const ref = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState<{ left: number; top: number } | null>(null);

  useLayoutEffect(() => {
    const a = anchor.current?.getBoundingClientRect();
    const h = ref.current?.offsetHeight ?? 0;
    if (!a) return;
    const wide = window.innerWidth >= 768;
    const left = wide ? a.right + 8 : a.left;
    const top = wide ? a.bottom - h : a.bottom + 4;
    setPos({ left, top: Math.max(8, Math.min(top, window.innerHeight - h - 8)) });
  }, [anchor]);
  useEffect(() => {
    const onClick = (e: MouseEvent) => {
      const t = e.target as HTMLElement;
      if (ref.current && !ref.current.contains(t) && !t.closest('[aria-expanded]')) onClose();
    };
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && onClose();
    document.addEventListener('mousedown', onClick);
    window.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onClick);
      window.removeEventListener('keydown', onKey);
    };
  }, [onClose]);

  const item = (i: (typeof PRIMARY)[number]) => {
    const Icon = i.icon;
    return (
      <Link
        key={i.href}
        href={i.href}
        role="menuitem"
        onClick={onClose}
        className="flex items-center gap-2.5 rounded-lg px-2.5 py-2 text-[13px] font-medium text-primary hover:bg-surface-subtle"
      >
        <Icon size={15} strokeWidth={1.75} className="text-secondary" />
        {i.label}
      </Link>
    );
  };

  return createPortal(
    <div
      ref={ref}
      role="menu"
      style={{ position: 'fixed', left: pos?.left ?? 0, top: pos?.top ?? 0, visibility: pos ? 'visible' : 'hidden' }}
      className="z-modal w-52 rounded-xl border border-hairline bg-surface p-1.5 shadow-elevated animate-fade-in"
    >
      {PRIMARY.map(item)}
      <div className="my-1 border-t border-hairline" />
      {BRENO.map(item)}
    </div>,
    document.body,
  );
}
