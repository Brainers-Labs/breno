'use client';

import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { PageContainer, PageHeader } from '@/components/page/primitives';
import { ApprovalsPanel } from '@/components/workflows/approvals';

export default function ApprovalsPage() {
  return (
    <DashboardLayout title="Inbox" bare>
      <PageContainer width="narrow">
        <PageHeader
          title="Inbox"
          description="Decisions that need a person: agent actions, workflow gates and knowledge an AI proposed. Approving resumes the run; rejecting stops it cleanly."
        />
        <ApprovalsPanel />
      </PageContainer>
    </DashboardLayout>
  );
}
