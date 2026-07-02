"use client";

import React from "react";
import { DashboardLayout } from "@/components/layout/dashboard-layout";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { EmptyState } from "@/components/ui/empty-state";
import { Search } from "lucide-react";
import { Button } from "@/components/ui/button";

export default function SearchPage() {
  return (
    <DashboardLayout title="Search">
      <div className="space-y-8 select-none">
        <div className="flex flex-col gap-2">
          <h2 className="text-heading">Universal Entity Finder</h2>
          <p className="text-body max-w-2xl">
            Query and filter metadata tags, evidence records, and node properties across Postgres and Neo4j.
          </p>
        </div>

        <Card className="h-[600px] flex flex-col justify-between">
          <CardHeader className="border-b border-slate-100 pb-4">
            <CardTitle>Metadata Query Workspace</CardTitle>
            <CardDescription>
              Fuzzy keyword matching with filters support.
            </CardDescription>
          </CardHeader>
          <CardContent className="flex-1 flex items-center justify-center bg-slate-50/50">
            <EmptyState
              title="No Search Filter Applied"
              description="Type terms in the search bar below to begin querying."
              icon={<Search size={36} className="text-slate-300" />}
            />
          </CardContent>
          
          <div className="p-6 bg-white border-t border-slate-100 flex gap-3">
            <input
              type="text"
              placeholder="Search by entity name, tag key, or document source..."
              className="flex-1 px-4 py-3 rounded-btn border border-neutral-border focus:outline-none focus:border-primary text-sm shadow-sm"
              disabled
            />
            <Button variant="primary" disabled className="cursor-not-allowed opacity-50">
              Search
            </Button>
          </div>
        </Card>
      </div>
    </DashboardLayout>
  );
}
