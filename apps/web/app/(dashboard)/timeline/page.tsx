"use client";

import React, { useState, useEffect } from "react";
import { DashboardLayout } from "@/components/layout/dashboard-layout";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { EmptyState } from "@/components/ui/empty-state";
import { History, RefreshCw, Clock, FileText, Activity } from "lucide-react";
import { Button } from "@/components/ui/button";

interface TimelineEntry {
  id: string;
  type: string;
  description: string;
  entity_id?: string;
  entity_type?: string;
  created_at: string;
}

export default function TimelinePage() {
  const [entries, setEntries] = useState<TimelineEntry[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');

  const fetchTimeline = async () => {
    setLoading(true);
    setError('');
    try {
      const res = await fetch('/api/graph/timeline?limit=50');
      const data = await res.json();
      if (data.success) {
        setEntries(data.data || []);
      } else {
        // fallback: try events history
        const eventsRes = await fetch('/api/search/history?limit=20');
        const eventsData = await eventsRes.json();
        if (eventsData.success) {
          setEntries((eventsData.data || []).map((e: any) => ({
            id: e.id,
            type: 'search',
            description: e.question || e.query || 'Search query',
            created_at: e.created_at,
          })));
        } else {
          setError('Timeline data not available');
        }
      }
    } catch {
      setError('Failed to load timeline');
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    fetchTimeline();
  }, []);

  const getIcon = (type: string) => {
    switch (type) {
      case 'document': return <FileText size={14} />;
      case 'search': return <Activity size={14} />;
      default: return <Clock size={14} />;
    }
  };

  return (
    <DashboardLayout title="Timeline">
      <div className="space-y-8 select-none">
        <div className="flex items-center justify-between">
          <div className="flex flex-col gap-2">
            <h2 className="text-heading">Organizational Timeline Ledger</h2>
            <p className="text-body max-w-2xl">
              Audit historic changes in software design patterns, architectural decisions, and repository dependencies chronologically.
            </p>
          </div>
          <Button variant="outline" size="sm" onClick={fetchTimeline} loading={loading}>
            <RefreshCw size={14} />
            Refresh
          </Button>
        </div>

        <Card className="min-h-[400px]">
          <CardHeader className="border-b border-hairline pb-4">
            <CardTitle>History List</CardTitle>
            <CardDescription>
              Chronological log stream of all extracted organizational memory items.
            </CardDescription>
          </CardHeader>
          <CardContent className="p-0">
            {loading ? (
              <div className="flex items-center justify-center py-16">
                <div className="animate-spin h-6 w-6 border-2 border-action-primary border-t-transparent rounded-full" />
              </div>
            ) : error || entries.length === 0 ? (
              <div className="flex-1 flex items-center justify-center py-16 bg-surface-subtle">
                <EmptyState
                  title="No Timeline Entries Found"
                  description={error || "Upload files to begin mapping dates and extraction timestamps."}
                  icon={<History size={36} className="text-secondary" />}
                  action={
                    entries.length === 0 ? (
                      <Button variant="primary" size="sm" onClick={fetchTimeline} loading={loading}>
                        <RefreshCw size={14} />
                        Refresh Logs
                      </Button>
                    ) : undefined
                  }
                />
              </div>
            ) : (
              <div className="divide-y divide-hairline">
                {entries.map((entry) => (
                  <div key={entry.id} className="flex items-start gap-4 px-6 py-4 hover:bg-surface-subtle transition">
                    <div className="mt-0.5 text-secondary">
                      {getIcon(entry.type)}
                    </div>
                    <div className="flex-1 min-w-0">
                      <p className="text-sm font-medium text-secondary truncate">
                        {entry.description}
                      </p>
                      {entry.entity_type && (
                        <span className="text-[10px] text-secondary font-medium uppercase tracking-wider">
                          {entry.entity_type}
                        </span>
                      )}
                    </div>
                    <div className="text-xs text-secondary whitespace-nowrap">
                      {new Date(entry.created_at).toLocaleDateString('en-GB', {
                        day: 'numeric', month: 'short', year: 'numeric',
                      })}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </CardContent>
        </Card>
      </div>
    </DashboardLayout>
  );
}
