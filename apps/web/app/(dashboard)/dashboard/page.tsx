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
import { GraphHealthPanel } from "@/components/dashboard/graph-health-panel";
import { AnalyticsRow } from "@/components/dashboard/analytics-row";
import { ActivityFeed } from "@/components/dashboard/activity-feed";
import { AskBrainPanel } from "@/components/dashboard/ask-brain-panel";

export default function DashboardPage() {
  const { data, loading } = useDashboardData();
  const router = useRouter();

  return (
    <DashboardLayout title="dashboard">
      <div className="space-y-8 select-none">
        {/* Header banner */}
        <div className="flex flex-col gap-2">
          <h2 className="text-heading">Organizational Context Map</h2>
          <p className="text-body max-w-2xl">
            Company Brain converts your team&apos;s unstructured Slack logs, meeting transcripts, and Git
            commits into an explainable knowledge graph.
          </p>
        </div>

        {/* KPI overview */}
        <KpiRow data={data} loading={loading} />

        {/* Graph health + recent activity */}
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-8">
          <div className="lg:col-span-8">
            <GraphHealthPanel health={data?.health ?? null} loading={loading} />
          </div>
          <div className="lg:col-span-4">
            <ActivityFeed />
          </div>
        </div>

        {/* Analytics: knowledge health trend + entity distribution */}
        <AnalyticsRow />

        {/* Ask Brain + ingestion */}
        <div className="grid grid-cols-1 lg:grid-cols-12 gap-8">
          <div className="lg:col-span-8">
            <AskBrainPanel />
          </div>
          <div className="lg:col-span-4">
            <Card className="h-full flex flex-col justify-between">
              <CardHeader>
                <CardTitle>Source Ingestion Hub</CardTitle>
                <CardDescription>Drag and drop raw text files to load into databases.</CardDescription>
              </CardHeader>
              <CardContent>
                <EmptyState
                  title={data?.documents ? `${data.documents} Documents Uploaded` : "No Documents Uploaded"}
                  description="Upload text logs, markdown files, or transcripts to seed graph entities."
                  icon={<UploadCloud size={32} className="text-slate-300" />}
                  action={
                    <Button variant="accent" size="sm" onClick={() => router.push("/documents")}>
                      Go to Documents
                    </Button>
                  }
                />
              </CardContent>
            </Card>
          </div>
        </div>
      </div>
    </DashboardLayout>
  );
}
