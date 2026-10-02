'use client';

import Link from 'next/link';
import React, { useEffect, useRef } from 'react';
import { BarChart3, CreditCard, FolderLock, Scale, ScrollText, Settings, ShieldCheck, Users } from 'lucide-react';

const PRIMARY = [
  { label: 'Team', href: '/team', icon: Users },
  { label: 'Audit', href: '/audit', icon: ScrollText },
  { label: 'Analytics', href: '/analytics', icon: BarChart3 },
  { label: 'Billing', href: '/billing', icon: CreditCard },
  { label: 'Settings', href: '/settings', icon: Settings },
];

// Breno's governance surfaces live under More, after the reference's items.
const BRENO = [
  { label: 'Spaces', href: '/spaces', icon: FolderLock },
  { label: 'Governance', href: '/governance', icon: Scale },
  { label: 'Trust', href: '/trust', icon: ShieldCheck },
];

export const MORE_PATHS = [...PRIMARY, ...BRENO].map((i) => i.href).concat(['/profile', '/notifications']);

export function MoreMenu({ onClose }: { onClose: () => void }) {
  const ref = useRef<HTMLDivElement>(null);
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

  return (
    <div
      ref={ref}
      role="menu"
      className="absolute bottom-0 left-full z-modal ml-2 w-52 rounded-xl border border-hairline bg-surface p-1.5 shadow-elevated animate-fade-in max-md:bottom-auto max-md:left-0 max-md:top-10 max-md:ml-0"
    >
      {PRIMARY.map(item)}
      <div className="my-1 border-t border-hairline" />
      {BRENO.map(item)}
    </div>
  );
}
