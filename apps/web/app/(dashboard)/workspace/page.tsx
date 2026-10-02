'use client';

import React, { useEffect, useState } from 'react';
import Link from 'next/link';
import {
  Activity,
  BarChart3,
  Coins,
  Cpu,
  FolderKanban,
  Key,
  Landmark,
  Plug,
  Puzzle,
  RefreshCw,
  ScrollText,
  Settings,
  ShieldCheck,
  Users,
} from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { useAuth } from '@/contexts/auth-context';
import { isWorkspaceAdmin } from '@/lib/auth';

interface WorkspaceSummary {
  org_id: string;
  name: string;
  plan: string;
  member_count?: number;
  role: string;
  is_active: boolean;
}

// The Workspace hub: one place for the people who run a workspace — whether
// it's one person or a whole organization. Same product at every size; only
// the member's role decides whether this page is shown.
const SECTIONS = [
  { href: '/admin/users', label: 'Members', desc: 'Invite people and set their roles', icon: Users },
  { href: '/admin/integrations', label: 'Integrations', desc: 'Connect the tools this workspace works in', icon: Plug },
  { href: '/spaces', label: 'Spaces', desc: 'Department or project partitions with their own membership', icon: FolderKanban },
  { href: '/admin/connectors', label: 'Sync sources', desc: 'Sources Breno reads and indexes on a schedule', icon: RefreshCw },
  { href: '/admin/providers', label: 'AI providers', desc: 'Choose and configure the models Breno uses', icon: Cpu },
  { href: '/ai-access', label: 'AI access', desc: 'Let Claude, Cursor and other clients use this workspace over MCP', icon: Key },
  { href: '/governance', label: 'Governance', desc: 'Policies and sensitivity labels', icon: Landmark },
  { href: '/trust', label: 'Trust', desc: 'Provenance, conflicts and answer quality', icon: ShieldCheck },
  { href: '/admin/audit', label: 'Audit', desc: 'Who did what, and when', icon: ScrollText },
  { href: '/admin/usage', label: 'Usage', desc: 'Activity and consumption', icon: BarChart3 },
  { href: '/billing', label: 'Billing', desc: 'Coin balance, purchases and usage history', icon: Coins },
  { href: '/admin/events', label: 'Events', desc: 'Event stream, triggers and dead letters', icon: Activity },
  { href: '/admin/plugins', label: 'Plugins', desc: 'Sandboxed extensions', icon: Puzzle },
  { href: '/admin/settings', label: 'Settings', desc: 'Workspace name, security and data', icon: Settings },
];

const PLAN_LABEL: Record<string, string> = {
  solo: 'Solo',
  team: 'Team',
  organization: 'Organization',
  enterprise: 'Enterprise',
};

export default function WorkspacePage() {
  const { user, loading } = useAuth();
  const [active, setActive] = useState<WorkspaceSummary | null>(null);

  useEffect(() => {
    fetch('/api/organizations')
      .then((r) => r.json())
      .then((d) => {
        const list: WorkspaceSummary[] = d.data?.organizations ?? [];
        setActive(list.find((o) => o.is_active) ?? list[0] ?? null);
      })
      .catch(() => setActive(null));
  }, []);

  if (loading) {
    return (
      <DashboardLayout title="Workspace">
        <div className="h-40" />
      </DashboardLayout>
    );
  }

  if (!isWorkspaceAdmin(user)) {
    return (
      <DashboardLayout title="Workspace">
        <div className="max-w-xl mx-auto py-16 text-center">
          <h2 className="text-lg font-semibold text-primary">Only owners and admins manage this workspace</h2>
          <p className="mt-2 text-sm text-secondary">Ask the workspace owner if you need something changed.</p>
        </div>
      </DashboardLayout>
    );
  }

  const people = active?.member_count ?? 1;

  return (
    <DashboardLayout title="Workspace">
      <div className="max-w-5xl mx-auto space-y-8">
        <header className="flex flex-wrap items-end justify-between gap-4">
          <div>
            <h2 className="text-2xl font-bold tracking-tight text-primary">
              {active?.name ?? 'Workspace'}
            </h2>
            <p className="mt-1 text-sm text-secondary">
              {PLAN_LABEL[active?.plan ?? ''] ?? 'Solo'} plan · {people <= 1 ? 'Just you' : `${people} people`} · you&apos;re{' '}
              {user?.role === 'owner' ? 'the owner' : 'an admin'}
            </p>
          </div>
          {people <= 1 && (
            <Link
              href="/admin/users"
              className="inline-flex items-center gap-2 h-9 px-3.5 rounded-full bg-action-primary hover:bg-action-primary-hover text-action-primary-text text-sm font-semibold transition"
            >
              <Users size={15} /> Invite people
            </Link>
          )}
        </header>

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
          {SECTIONS.map(({ href, label, desc, icon: Icon }) => (
            <Link
              key={href}
              href={href}
              className="group flex items-start gap-3 rounded-2xl border border-hairline bg-surface p-4 hover:border-hairline-strong transition"
            >
              <span className="h-9 w-9 shrink-0 rounded-lg bg-surface-subtle text-secondary flex items-center justify-center">
                <Icon size={17} />
              </span>
              <span className="min-w-0">
                <span className="block text-sm font-semibold text-primary">{label}</span>
                <span className="block text-xs text-secondary mt-0.5">{desc}</span>
              </span>
            </Link>
          ))}
        </div>
      </div>
    </DashboardLayout>
  );
}
