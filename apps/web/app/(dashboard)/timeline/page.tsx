"use client";

import React from "react";
import { DashboardLayout } from "@/components/layout/dashboard-layout";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { EmptyState } from "@/components/ui/empty-state";
import { History } from "lucide-react";
import { Button } from "@/components/ui/button";

export default function TimelinePage() {
  return (
    <DashboardLayout title="Timeline">
      <div className="space-y-8 select-none">
        <div className="flex flex-col gap-2">
          <h2 className="text-heading">Organizational Timeline Ledger</h2>
          <p className="text-body max-w-2xl">
            Audit historic changes in software design patterns, architectural decisions, and repository dependencies chronologically.
          </p>
        </div>

        <Card className="h-[600px] flex flex-col justify-between">
          <CardHeader className="border-b border-slate-100 pb-4">
            <CardTitle>History List</CardTitle>
            <CardDescription>
              Chronological log stream of all extracted organizational memory items.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex-1 flex items-center justify-center bg-slate-50/50">
            <EmptyState
              title="No Timeline Entries Found"
              description="Upload files to begin mapping dates and extraction timestamps."
              icon={<History size={36} className="text-slate-300" />}
              action={
                <Button variant="primary" size="sm" disabled className="cursor-not-allowed opacity-50">
                  Refresh Logs
                </Button>
              }
            />
          </CardContent>
        </Card>
      </div>
    </DashboardLayout>
  );
}
