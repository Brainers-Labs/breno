"use client";

import React from "react";
import { DashboardLayout } from "@/components/layout/dashboard-layout";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { EmptyState } from "@/components/ui/empty-state";
import { UploadCloud } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useRouter } from "next/navigation";
import { useDashboardData } from "@/hooks/use-dashboard-data";
import { KpiRow } from "@/components/dashboard/kpi-row";
import { DashboardHeader } from "@/components/dashboard/dashboard-header";
import { GraphHealthPanel } from "@/components/dashboard/graph-health-panel";
import { DecisionQueue } from "@/components/dashboard/decision-queue";
import { AnalyticsRow } from "@/components/dashboard/analytics-row";
import { ActivityFeed } from "@/components/dashboard/activity-feed";
import { AskBrainPanel } from "@/components/dashboard/ask-brain-panel";

export default function DashboardPage() {
  const { data, loading } = useDashboardData();
  const router = useRouter();

  return (
    <DashboardLayout title="dashboard">
      <div className="space-y-8 select-none">
        {/* Hero command bar */}
        <DashboardHeader />

        {/* Ask Brain — the product's headline surface sits front and center,
            directly under the hero, so asking a grounded question is the first
            thing a returning user can do rather than the last. */}
        <AskBrainPanel />

        {/* KPI overview */}
        <KpiRow data={data} loading={loading} />

        {/* Graph health + recent activity */}
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-8">
          {/* h-full + flex: grid rows stretch to the tallest column, so the
              shorter panel must fill its cell or the row shows dead space. */}
          <div className="lg:col-span-8 h-full">
            <GraphHealthPanel health={data?.health ?? null} loading={loading} />
          </div>
          <div className="lg:col-span-4 flex flex-col gap-8">
            <DecisionQueue />
            <div className="flex-1 min-h-0">
              <ActivityFeed />
            </div>
          </div>
        </div>

        {/* Analytics: knowledge health trend + entity distribution */}
        <AnalyticsRow />

        {/* Source ingestion — its own row now that Ask Brain leads the page */}
        <Card>
          <CardHeader className="flex-row items-start justify-between gap-4">
            <div className="flex flex-col gap-1.5">
              <CardTitle>Source Ingestion Hub</CardTitle>
              <CardDescription>Drag and drop raw text files to load into databases.</CardDescription>
            </div>
            <Button variant="accent" size="sm" onClick={() => router.push("/documents")}>
              Go to Documents
            </Button>
          </CardHeader>
          <CardContent>
            <EmptyState
              title={data?.documents ? `${data.documents} Documents Uploaded` : "No Documents Uploaded"}
              description="Upload text logs, markdown files, or transcripts to seed graph entities."
              icon={<UploadCloud size={32} className="text-slate-300" />}
            />
          </CardContent>
        </Card>
      </div>
    </DashboardLayout>
  );
}
