"use client";

import React from "react";
import { DashboardLayout } from "@/components/layout/dashboard-layout";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { EmptyState } from "@/components/ui/empty-state";
import { Activity, Network, ShieldAlert, FileText, UploadCloud } from "lucide-react";
import { Button } from "@/components/ui/button";

export default function DashboardPage() {
  const stats = [
    { label: "Knowledge Score", value: "0.0", detail: "RAG quality rank", icon: Activity, variant: "primary" as const },
    { label: "Extracted Entities", value: "0", detail: "Entity nodes in graph", icon: Network, variant: "accent" as const },
    { label: "Document Registry", value: "0", detail: "Total uploads processed", icon: FileText, variant: "info" as const },
    { label: "Open Risks Found", value: "0", detail: "Alert conflicts mapped", icon: ShieldAlert, variant: "danger" as const },
  ];

  return (
    <DashboardLayout title="dashboard">
      <div className="space-y-8 select-none">
        {/* 1. Header Banner */}
        <div className="flex flex-col gap-2">
          <h2 className="text-heading">Organizational Context Map</h2>
          <p className="text-body max-w-2xl">
            Company Brain converts your team's unstructured Slack logs, meeting transcripts, and Git commits into an explainable knowledge graph.
          </p>
        </div>

        {/* 2. Stats Grid */}
        <div className="grid grid-cols-1 md:grid-cols-4 gap-6">
          {stats.map((stat, i) => {
            const Icon = stat.icon;
            return (
              <Card key={i}>
                <CardHeader className="flex-row justify-between items-center mb-1">
                  <span className="text-xs font-semibold text-slate-400 uppercase tracking-wide">
                    {stat.label}
                  </span>
                  <Badge variant={stat.variant}>Active</Badge>
                </CardHeader>
                <CardContent className="flex items-end justify-between">
                  <div>
                    <span className="text-3xl font-extrabold tracking-tight text-slate-900 block mb-0.5">
                      {stat.value}
                    </span>
                    <span className="text-[10px] text-slate-400 font-medium">
                      {stat.detail}
                    </span>
                  </div>
                  <div className="h-10 w-10 rounded-full bg-slate-50 border border-slate-200 flex items-center justify-center text-slate-400">
                    <Icon size={18} />
                  </div>
                </CardContent>
              </Card>
            );
          })}
        </div>

        {/* 3. Ingestion & Graph playground splits */}
        <div className="grid grid-cols-1 md:grid-cols-12 gap-8">
          <div className="col-span-7">
            <Card className="h-full flex flex-col justify-between">
              <CardHeader>
                <CardTitle>Ask Brain interrogator</CardTitle>
                <CardDescription>
                  Natural language traversals searching for company details.
                </CardDescription>
              </CardHeader>
              <CardContent className="space-y-4">
                <div className="space-y-2">
                  {[
                    "Why was the authentication method updated?",
                    "What risks are currently blocking the roadmap?",
                    "Which repositories are owned by Alice?"
                  ].map((query, idx) => (
                    <button key={idx} className="block w-full text-left text-xs bg-slate-50 border border-slate-200 hover:bg-slate-100 hover:border-slate-300 text-slate-600 px-4 py-2.5 rounded-sm transition-all duration-150 font-medium">
                      "{query}"
                    </button>
                  ))}
                </div>
                <div className="flex gap-3">
                  <input 
                    type="text" 
                    placeholder="Ask a question about decisions, people, or projects..." 
                    className="flex-1 px-4 py-3 rounded-btn border border-neutral-border focus:outline-none focus:border-primary text-sm shadow-sm"
                    disabled
                  />
                  <Button variant="primary" disabled className="cursor-not-allowed opacity-50">
                    Submit
                  </Button>
                </div>
              </CardContent>
            </Card>
          </div>

          <div className="col-span-5">
            <Card className="h-full flex flex-col justify-between">
              <CardHeader>
                <CardTitle>Source Ingestion Hub</CardTitle>
                <CardDescription>
                  Drag and drop raw text files to load into databases.
                </CardDescription>
              </CardHeader>
              <CardContent>
                <EmptyState
                  title="No Documents Uploaded"
                  description="Upload text logs, markdown files, or transcripts to seed graph entities."
                  icon={<UploadCloud size={32} className="text-slate-300" />}
                  action={
                    <Button variant="accent" size="sm" disabled className="cursor-not-allowed opacity-50">
                      Upload Files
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
