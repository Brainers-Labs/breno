'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { getStoredUser } from '@/lib/auth';
import { Landmark, Plus, ShieldOff } from 'lucide-react';

interface Policy {
  id: string;
  name: string;
  version: string;
  status: string; // Published | Deprecated
  policy_type: string; // GDPR | NDPA | HIPAA | AI
  risk_threshold: number;
  created_at: string;
}

const POLICY_TYPES = ['GDPR', 'NDPA', 'HIPAA', 'AI'];

export default function GovernancePage() {
  const [isAdmin, setIsAdmin] = useState<boolean | null>(null);
  const [policies, setPolicies] = useState<Policy[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [name, setName] = useState('');
  const [policyType, setPolicyType] = useState('GDPR');
  const [riskThreshold, setRiskThreshold] = useState(50);
  const [creating, setCreating] = useState(false);

  useEffect(() => {
    // UI gate mirroring the backend's system:manage requirement — the API
    // still enforces it server-side for anyone hitting the route directly.
    const user = getStoredUser();
    React.startTransition(() => {
      setIsAdmin(!!user && /admin/i.test(user.role || ''));
    });
  }, []);

  const load = useCallback(() => {
    setLoading(true);
    setError(null);
    fetch('/api/governance/policies')
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setError(d.error?.message || 'Failed to load policies.');
          return;
        }
        setPolicies(Array.isArray(d.data) ? d.data : []);
      })
      .catch(() => setError('Failed to reach the governance service.'))
      .finally(() => setLoading(false));
  }, []);

  useEffect(() => {
    if (isAdmin) load();
  }, [isAdmin, load]);

  const create = () => {
    if (name.trim().length === 0) return;
    setCreating(true);
    fetch('/api/governance/policies', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        name,
        version: 'v1',
        policy_type: policyType,
        risk_threshold: riskThreshold,
      }),
    })
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setError(d.error?.message || 'Policy creation failed.');
          return;
        }
        setName('');
        load();
      })
      .catch(() => setError('Failed to create the policy.'))
      .finally(() => setCreating(false));
  };

  if (isAdmin === false) {
    return (
      <DashboardLayout title="Governance">
        <div className="max-w-2xl mx-auto py-16 text-center space-y-3 text-slate-500 dark:text-slate-400">
          <ShieldOff size={32} className="mx-auto text-slate-600 dark:text-slate-400" />
          <h2 className="text-lg font-bold text-slate-700 dark:text-slate-300">Administrator access required</h2>
          <p className="text-sm text-slate-500">
            Governance policies can only be managed by organization administrators.
          </p>
        </div>
      </DashboardLayout>
    );
  }

  return (
    <DashboardLayout title="Governance">
      <div className="space-y-8 max-w-5xl mx-auto font-sans text-slate-700 dark:text-slate-300">

        <div className="flex flex-col gap-2">
          <h2 className="text-2xl font-bold text-slate-800 dark:text-slate-200 tracking-tight">Governance Policies</h2>
          <p className="text-sm text-slate-500 max-w-xl">
            Organization-wide AI governance and compliance policies enforced by the policy decision point.
          </p>
        </div>

        {error && (
          <div className="p-4 border border-rose-500/30 bg-rose-500/10 rounded-xl text-sm text-rose-300">{error}</div>
        )}

        {/* Create form */}
        <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
            <Plus size={16} className="text-indigo-400" /> New policy
          </h3>
          <div className="grid md:grid-cols-4 gap-3">
            <input
              value={name}
              onChange={e => setName(e.target.value)}
              placeholder="Policy name"
              className="md:col-span-2 px-3 py-2.5 rounded-lg bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-700 dark:text-slate-300 placeholder:text-slate-400 dark:placeholder:text-slate-600 focus:border-indigo-500/50 focus:outline-none"
            />
            <select
              value={policyType}
              onChange={e => setPolicyType(e.target.value)}
              className="px-3 py-2.5 rounded-lg bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-700 dark:text-slate-300 focus:border-indigo-500/50 focus:outline-none"
            >
              {POLICY_TYPES.map(t => <option key={t} value={t}>{t}</option>)}
            </select>
            <div className="flex items-center gap-2">
              <input
                type="number"
                min={0}
                max={100}
                value={riskThreshold}
                onChange={e => setRiskThreshold(Number(e.target.value))}
                className="w-20 px-3 py-2.5 rounded-lg bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-xs text-slate-700 dark:text-slate-300 focus:border-indigo-500/50 focus:outline-none"
              />
              <span className="text-[10px] text-slate-500 uppercase font-bold tracking-wider">Risk ≤</span>
            </div>
          </div>
          <button
            onClick={create}
            disabled={name.trim().length === 0 || creating}
            className="px-4 py-2.5 rounded-lg bg-indigo-600 hover:bg-indigo-500 disabled:opacity-40 text-xs font-bold text-white transition"
          >
            Create policy
          </button>
        </div>

        {/* Policy list */}
        <div className="p-6 bg-white/90 dark:bg-slate-900/40 border border-slate-200 dark:border-slate-800 rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-slate-800 dark:text-slate-200 text-sm flex items-center gap-2">
            <Landmark size={16} className="text-indigo-400" /> Active policies
          </h3>
          {loading && <div className="h-20 rounded-xl bg-slate-200 dark:bg-slate-800/60 animate-pulse" />}
          {!loading && policies.length === 0 && (
            <p className="py-8 text-center text-sm text-slate-600 dark:text-slate-400">No policies defined for this organization yet.</p>
          )}
          {policies.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-slate-200 dark:border-slate-800 text-[10px] uppercase font-bold tracking-wider text-slate-500">
                    <th className="pb-3">Name</th>
                    <th className="pb-3">Type</th>
                    <th className="pb-3">Version</th>
                    <th className="pb-3 text-center">Risk threshold</th>
                    <th className="pb-3 text-right">Status</th>
                  </tr>
                </thead>
                <tbody>
                  {policies.map(p => (
                    <tr key={p.id} className="border-b border-slate-200 dark:border-slate-900 hover:bg-slate-100 dark:hover:bg-slate-950/20 transition">
                      <td className="py-3.5 text-slate-800 dark:text-slate-200 font-semibold">{p.name}</td>
                      <td className="py-3.5">
                        <span className="px-2 py-0.5 rounded bg-white dark:bg-slate-950 border border-slate-200 dark:border-slate-800 text-[10px] font-mono text-indigo-400">
                          {p.policy_type}
                        </span>
                      </td>
                      <td className="py-3.5 font-mono text-[10px] text-slate-500">{p.version}</td>
                      <td className="py-3.5 text-center font-mono">{p.risk_threshold}</td>
                      <td className="py-3.5 text-right">
                        <span className={`text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${p.status === 'Published' ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-400' : 'border-slate-300 dark:border-slate-500/30 bg-slate-100 dark:bg-slate-500/10 text-slate-500 dark:text-slate-400'}`}>
                          {p.status}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>

      </div>
    </DashboardLayout>
  );
}
