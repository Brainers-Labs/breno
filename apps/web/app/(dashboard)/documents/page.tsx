"use client";

import React from "react";
import { DashboardLayout } from "@/components/layout/dashboard-layout";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { EmptyState } from "@/components/ui/empty-state";
import { FileText } from "lucide-react";
import { Button } from "@/components/ui/button";

export default function DocumentsPage() {
  return (
    <DashboardLayout title="Documents">
      <div className="space-y-8 select-none">
        <div className="flex flex-col gap-2">
          <h2 className="text-heading">Document Registry</h2>
          <p className="text-body max-w-2xl">
            Manage files loaded into Company Brain, audit extraction logs, and review metadata indexes.
          </p>
        </div>

        <Card className="h-[600px] flex flex-col justify-between">
          <CardHeader className="border-b border-slate-100 pb-4">
            <CardTitle>Sources Register</CardTitle>
            <CardDescription>
              Table index mapping processed files, hash values, and database status signals.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex-1 flex items-center justify-center bg-slate-50/50">
            <EmptyState
              title="Registry is Empty"
              description="No documents have been loaded into PostgreSQL."
              icon={<FileText size={36} className="text-slate-300" />}
              action={
                <Button variant="primary" size="sm" disabled className="cursor-not-allowed opacity-50">
                  Register Document
                </Button>
              }
            />
          </CardContent>
        </Card>
      </div>
    </DashboardLayout>
  );
}
