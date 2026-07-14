'use client';

import React, { useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { ShieldAlert } from 'lucide-react';

interface AuditLog {
  id: string;
  actor_name: string;
  action: string;
  resource_type: string;
  resource_id: string;
  endpoint: string;
  http_method: string;
  duration_ms: number;
  ip_address: string;
  outcome: string;
  created_at: string;
}

export default function AdminAuditPage() {
  const [logs, setLogs] = useState<AuditLog[]>([]);

  useEffect(() => {
    fetch('/api/audit?limit=50')
      .then(res => res.json())
      .then(data => {
        if (Array.isArray(data)) setLogs(data);
      })
      .catch(() => {});
  }, []);

  return (
    <DashboardLayout title="Immutable Audit Trails">
      <div className="space-y-8 max-w-6xl mx-auto select-none font-sans text-slate-700 dark:text-slate-300">
        
        <div className="flex flex-col gap-2">
          <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight">Audit Logging Registry</h2>
          <p className="text-sm text-slate-500 max-w-xl">
            Immutable forensic logs capturing actors, endpoints, latencies, and transaction outcomes.
          </p>
        </div>

        <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
            <ShieldAlert size={16} className="text-indigo-400" />
            Audit Action Trails (Top 50)
          </h3>

          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase font-bold tracking-wider text-slate-500">
                  <th className="pb-3">Timestamp</th>
                  <th className="pb-3">Actor</th>
                  <th className="pb-3">Action</th>
                  <th className="pb-3">Resource Target</th>
                  <th className="pb-3">Endpoint / Method</th>
                  <th className="pb-3 text-center">Latency</th>
                  <th className="pb-3 text-right">Outcome</th>
                </tr>
              </thead>
              <tbody>
                {logs.length === 0 && (
                  <tr>
                    <td colSpan={7} className="py-8 text-center text-slate-600 dark:text-slate-400">No logs captured yet in this tenant.</td>
                  </tr>
                )}
                {logs.map(l => (
                  <tr key={l.id} className="border-b border-slate-200 dark:border-slate-900 hover:bg-slate-100 dark:hover:bg-slate-950/20 transition">
                    <td className="py-3.5 pr-4 text-slate-500 font-mono text-[10px]">
                      {new Date(l.created_at).toLocaleString()}
                    </td>
                    <td className="py-3.5 text-slate-800 dark:text-slate-200 font-semibold">{l.actor_name}</td>
                    <td className="py-3.5">
                      <span className="px-2 py-0.5 rounded bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-[10px] font-mono text-indigo-400">
                        {l.action}
                      </span>
                    </td>
                    <td className="py-3.5 font-mono text-[10px] text-slate-500">
                      {l.resource_type} ({l.resource_id ? l.resource_id.slice(0, 8) : ''})
                    </td>
                    <td className="py-3.5">
                      <span className="text-slate-500 dark:text-slate-400 font-bold font-mono mr-1.5">{l.http_method}</span>
                      <span className="text-slate-500 font-mono text-[10px]">{l.endpoint}</span>
                    </td>
                    <td className="py-3.5 text-center font-mono">{l.duration_ms}ms</td>
                    <td className="py-3.5 text-right">
                      <span className={`text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${l.outcome === 'success' ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-400' : 'border-rose-500/30 bg-rose-500/10 text-rose-400'}`}>
                        {l.outcome}
                      </span>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>

      </div>
    </DashboardLayout>
  );
}
