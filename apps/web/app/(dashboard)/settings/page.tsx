'use client';

import React, { Suspense, useCallback, useEffect, useMemo } from 'react';
import { usePathname, useRouter, useSearchParams } from 'next/navigation';
import { Bell, Building2, FileCheck2, ShieldCheck, Sparkles } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { PageContainer, PageHeader, SkeletonRows, TabItem, UnderlineTabs } from '@/components/page/primitives';
import { useAuth } from '@/contexts/auth-context';
import { isWorkspaceAdmin } from '@/lib/auth';
import { WorkspaceTab } from './_components/workspace-tab';
import { SecurityTab } from './_components/security-tab';
import { NotificationsTab } from './_components/notifications-tab';
import { AIAccountsTab } from './_components/ai-accounts-tab';
import { ComplianceTab } from './_components/compliance-tab';

type Tab = 'workspace' | 'security' | 'notifications' | 'ai' | 'compliance';

const ADMIN_ONLY: Tab[] = ['ai', 'compliance'];

function SettingsInner() {
  const params = useSearchParams();
  const router = useRouter();
  const pathname = usePathname();
  const { user } = useAuth();
  const admin = isWorkspaceAdmin(user);
  const requested = params?.get('tab') ?? '';

  // Developer tools (API keys, MCP tokens) live on Connect AI now.
  useEffect(() => {
    if (requested === 'developers') router.replace('/connect-ai');
  }, [requested, router]);

  const items = useMemo<TabItem<Tab>[]>(() => {
    const all: TabItem<Tab>[] = [
      { value: 'workspace', label: 'Workspace', icon: <Building2 size={14} /> },
      { value: 'security', label: 'Security', icon: <ShieldCheck size={14} /> },
      { value: 'notifications', label: 'Notifications', icon: <Bell size={14} /> },
      { value: 'ai', label: 'Your AI accounts', icon: <Sparkles size={14} /> },
      { value: 'compliance', label: 'Compliance', icon: <FileCheck2 size={14} /> },
    ];
    return all.filter((t) => admin || !ADMIN_ONLY.includes(t.value));
  }, [admin]);

  const tab: Tab = items.some((t) => t.value === requested) ? (requested as Tab) : 'workspace';

  const select = useCallback(
    (next: Tab) => {
      router.replace(next === 'workspace' ? pathname : `${pathname}?tab=${next}`, { scroll: false });
    },
    [pathname, router],
  );

  if (requested === 'developers') return <SkeletonRows rows={2} />;

  return (
    <>
      <UnderlineTabs items={items} value={tab} onChange={select} className="mb-6" />
      {tab === 'workspace' && <WorkspaceTab canEdit={admin} />}
      {tab === 'security' && <SecurityTab />}
      {tab === 'notifications' && <NotificationsTab />}
      {tab === 'ai' && admin && <AIAccountsTab />}
      {tab === 'compliance' && admin && <ComplianceTab />}
    </>
  );
}

export default function SettingsPage() {
  return (
    <DashboardLayout title="Settings" bare>
      <PageContainer width="narrow">
        <PageHeader title="Settings" description="Manage your workspace" />
        <Suspense fallback={<SkeletonRows rows={3} />}>
          <SettingsInner />
        </Suspense>
      </PageContainer>
    </DashboardLayout>
  );
}
