"use client";

import React from "react";
import { DashboardLayout } from "@/components/layout/dashboard-layout";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { EmptyState } from "@/components/ui/empty-state";
import { MessageSquare } from "lucide-react";
import { Button } from "@/components/ui/button";

export default function AssistantPage() {
  return (
    <DashboardLayout title="AI Assistant">
      <div className="space-y-8 select-none">
        <div className="flex flex-col gap-2">
          <h2 className="text-heading">AI Knowledge Assistant</h2>
          <p className="text-body max-w-2xl">
            Query Company Brain in natural language to compile contextual dossiers, explain decision roots, and draft evidence-backed timelines.
          </p>
        </div>

        <Card className="h-[600px] flex flex-col justify-between">
          <CardHeader className="border-b border-slate-100 pb-4">
            <CardTitle>Ask Brain Workspace</CardTitle>
            <CardDescription>
              Conversational dossier generation panel.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex-1 flex items-center justify-center bg-slate-50/50">
            <EmptyState
              title="No Conversation History"
              description="Ask questions using the input below to trigger LLM RAG evaluations."
              icon={<MessageSquare size={36} className="text-slate-300" />}
            />
          </CardContent>
          
          {/* Chat input wrapper footer */}
          <div className="p-6 bg-white border-t border-slate-100 flex gap-3">
            <input
              type="text"
              placeholder="Ask the AI about people, decisions, or software architectures..."
              className="flex-1 px-4 py-3 rounded-btn border border-neutral-border focus:outline-none focus:border-primary text-sm shadow-sm"
              disabled
            />
            <Button variant="primary" disabled className="cursor-not-allowed opacity-50">
              Send
            </Button>
          </div>
        </Card>
      </div>
    </DashboardLayout>
  );
}
