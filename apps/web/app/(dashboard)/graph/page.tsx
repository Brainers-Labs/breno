"use client";

import React from "react";
import { DashboardLayout } from "@/components/layout/dashboard-layout";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { GraphCanvas } from "@/components/graph/graph-canvas";

export default function GraphPage() {
  return (
    <DashboardLayout title="Knowledge Map">
      <div className="space-y-8 select-none">
        <div className="flex flex-col gap-2">
          <h2 className="text-heading">Interactive Knowledge Canvas</h2>
          <p className="text-body max-w-2xl">
            Visualize multi-hop connections between Slack messages, repository commits, and project owners.
          </p>
        </div>

        <Card className="h-[600px] flex flex-col justify-between">
          <CardHeader className="border-b border-slate-100 pb-4">
            <CardTitle>Entity Graph View</CardTitle>
            <CardDescription>
              Drag canvas to pan, scroll to zoom. Select nodes to trace evidence paths.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex-1 p-0 overflow-hidden relative">
            {/* Mounted knowledge graph canvas stub */}
            <GraphCanvas />
          </CardContent>
        </Card>
      </div>
    </DashboardLayout>
  );
}
