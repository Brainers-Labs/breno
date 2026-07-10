'use client';

import React from 'react';
import Link from 'next/link';
import { Sparkles, Network } from 'lucide-react';
import { useAuth } from '@/contexts/auth-context';

function greeting(): string {
  const h = new Date().getHours();
  if (h < 12) return 'Good morning';
  if (h < 18) return 'Good afternoon';
  return 'Good evening';
}

// DashboardHeader is the dashboard's hero command bar: a brand-gradient band
// with a time-aware greeting and the two primary entry points.
export const DashboardHeader: React.FC = () => {
  const { user } = useAuth();
  const firstName = user?.name?.split(' ')[0];

  return (
    <div className="relative overflow-hidden rounded-lg bg-brand-gradient text-white shadow-primary-glow p-7 animate-fade-up">
      <div className="absolute -right-16 -top-20 h-60 w-60 rounded-full bg-white/10" aria-hidden="true" />
      <div className="absolute right-10 top-16 h-28 w-28 rounded-full bg-white/10" aria-hidden="true" />

      <div className="relative flex flex-col md:flex-row md:items-center md:justify-between gap-5">
        <div className="min-w-0">
          <p className="text-[11px] font-bold uppercase tracking-widest text-white/70">Command center</p>
          <h2 className="text-2xl font-extrabold tracking-tight mt-1">
            {greeting()}
            {firstName ? `, ${firstName}` : ''}
          </h2>
          <p className="text-sm text-white/80 mt-1.5 max-w-xl">
            Your organization&apos;s knowledge graph at a glance — health, activity, and grounded answers.
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-3 flex-shrink-0">
          <Link
            href="/assistant"
            className="inline-flex items-center gap-2 bg-white text-primary text-sm font-semibold px-4 py-2.5 rounded-btn shadow-sm hover:bg-white/90 transition-colors duration-150"
          >
            <Sparkles size={15} />
            Ask Brain
          </Link>
          <Link
            href="/graph"
            className="inline-flex items-center gap-2 bg-white/15 text-white text-sm font-semibold px-4 py-2.5 rounded-btn border border-white/25 hover:bg-white/25 transition-colors duration-150"
          >
            <Network size={15} />
            Explore graph
          </Link>
        </div>
      </div>
    </div>
  );
};
