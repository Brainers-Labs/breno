"use client";

import React, { useState, useEffect } from "react";
import { DashboardLayout } from "@/components/layout/dashboard-layout";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { EmptyState } from "@/components/ui/empty-state";
import { Activity, Network, ShieldAlert, FileText, UploadCloud, Send, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import { useRouter } from "next/navigation";
import { useAsk } from "@/hooks/use-ask";

interface DashboardStats {
  knowledgeScore: number;
  extractedEntities: number;
  documentCount: number;
  riskCount: number;
}

export default function DashboardPage() {
  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [loading, setLoading] = useState(true);
  const [question, setQuestion] = useState("");
  const { ask, asking } = useAsk();
  const router = useRouter();

  useEffect(() => {
    Promise.all([
      fetch('/api/graph/statistics').then(r => r.json()).catch(() => ({ success: false })),
      fetch('/api/documents').then(r => r.json()).catch(() => ({ success: false })),
    ]).then(([graphData, docData]) => {
      // Field names must match the /graph/statistics contract
      // (domain/graph.Statistics): total_entities and processing_success_rate.
      // The old nodeCount/total_nodes/score keys never existed, so these two
      // tiles were permanently zero regardless of real graph state.
      const stat = graphData.success ? graphData.data : null;
      const entityCount = stat?.total_entities ?? 0;
      // processing_success_rate is a 0–1 ratio; present it as a 0–100 score.
      const knowledgeScore = (stat?.processing_success_rate ?? 0) * 100;
      const docCount = docData.success ? (docData.data?.length || 0) : 0;

      setStats({
        knowledgeScore,
        extractedEntities: entityCount,
        documentCount: docCount,
        riskCount: 0,
      });
      setLoading(false);
    }).catch(() => setLoading(false));
  }, []);

  const handleAsk = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!question.trim()) return;
    const result = await ask(question);
    if (result) {
      router.push(`/search?q=${encodeURIComponent(question)}`);
    }
  };

  const displayStats = [
    { label: "Knowledge Score", value: stats?.knowledgeScore?.toFixed(1) || "0.0", detail: "RAG quality rank", icon: Activity, variant: "primary" as const },
    { label: "Extracted Entities", value: String(stats?.extractedEntities || "0"), detail: "Entity nodes in graph", icon: Network, variant: "accent" as const },
    { label: "Document Registry", value: String(stats?.documentCount || "0"), detail: "Total uploads processed", icon: FileText, variant: "info" as const },
    { label: "Open Risks Found", value: String(stats?.riskCount || "0"), detail: "Alert conflicts mapped", icon: ShieldAlert, variant: "danger" as const },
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
          {loading ? (
            Array.from({ length: 4 }).map((_, i) => (
              <Card key={i}>
                <CardHeader className="flex-row justify-between items-center mb-1">
                  <div className="h-3 w-24 bg-slate-200 rounded animate-pulse" />
                  <div className="h-5 w-14 bg-slate-200 rounded-full animate-pulse" />
                </CardHeader>
                <CardContent className="flex items-end justify-between">
                  <div className="space-y-2">
                    <div className="h-8 w-16 bg-slate-200 rounded animate-pulse" />
                    <div className="h-3 w-28 bg-slate-200 rounded animate-pulse" />
                  </div>
                  <div className="h-10 w-10 rounded-full bg-slate-200 animate-pulse" />
                </CardContent>
              </Card>
            ))
          ) : (
            displayStats.map((stat, i) => {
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
            })
          )}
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
                    <button
                      key={idx}
                      onClick={() => { setQuestion(query); }}
                      className="block w-full text-left text-xs bg-slate-50 border border-slate-200 hover:bg-slate-100 hover:border-slate-300 text-slate-600 px-4 py-2.5 rounded-sm transition-all duration-150 font-medium"
                    >
                      "{query}"
                    </button>
                  ))}
                </div>
                <form onSubmit={handleAsk} className="flex gap-3">
                  <input
                    type="text"
                    value={question}
                    onChange={(e) => setQuestion(e.target.value)}
                    placeholder="Ask a question about decisions, people, or projects..."
                    className="flex-1 px-4 py-3 rounded-btn border border-neutral-border focus:outline-none focus:border-primary text-sm shadow-sm"
                  />
                  <Button
                    type="submit"
                    variant="primary"
                    loading={asking}
                    disabled={!question.trim() || asking}
                  >
                    <Send size={14} />
                    Submit
                  </Button>
                </form>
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
                  title={stats?.documentCount ? `${stats.documentCount} Documents Uploaded` : "No Documents Uploaded"}
                  description="Upload text logs, markdown files, or transcripts to seed graph entities."
                  icon={<UploadCloud size={32} className="text-slate-300" />}
                  action={
                    <Button variant="accent" size="sm" onClick={() => router.push('/documents')}>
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
