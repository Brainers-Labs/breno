'use client';

import Link from 'next/link';
import React, { useEffect, useState } from 'react';
import { Zap } from 'lucide-react';

/** 1 coin = US$0.01 (ADR-014). */
export function coinsToUSD(coins: number) {
  return (coins / 100).toLocaleString(undefined, { style: 'currency', currency: 'USD' });
}

// Sidebar Credits card: the workspace's real coin balance, its dollar value,
// and a link to choose a plan / buy coins. Refreshes when billing changes.
export function CreditsCard() {
  const [balance, setBalance] = useState<number | null>(null);

  useEffect(() => {
    const load = () =>
      fetch('/api/billing/wallet')
        .then((r) => r.json())
        .then((d) => {
          if (typeof d?.data?.balance === 'number') setBalance(d.data.balance);
        })
        .catch(() => {});
    load();
    const t = setInterval(load, 60_000);
    window.addEventListener('breno:wallet-changed', load);
    return () => {
      clearInterval(t);
      window.removeEventListener('breno:wallet-changed', load);
    };
  }, []);

  const coins = balance ?? 0;
  return (
    <div className="relative overflow-hidden rounded-xl border border-hairline bg-surface-subtle px-3 py-2.5">
      <div className="flex items-center justify-between">
        <span className="text-[11px] font-medium text-secondary">Credits</span>
        <Link href="/billing" className="relative z-10 flex items-center gap-1 text-[11px] font-semibold text-primary hover:underline">
          <Zap size={11} /> Choose plan
        </Link>
      </div>
      <div className="mt-1 flex items-baseline gap-1.5">
        <span className="text-lg font-bold leading-none text-action-primary" aria-label={`${coins} credits`}>
          {balance === null ? '–' : coins.toLocaleString()}
        </span>
        <span className="text-[11px] text-secondary">≈ {coinsToUSD(coins)}</span>
      </div>
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img src="/illustrations/credits-coins.svg" alt="" aria-hidden className="pointer-events-none absolute -bottom-1 right-1 h-9 w-[74px] opacity-90" />
    </div>
  );
}
