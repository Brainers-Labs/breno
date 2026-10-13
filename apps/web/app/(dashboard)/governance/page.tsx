'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { getStoredUser, isWorkspaceAdmin } from '@/lib/auth';
import { Landmark, Lock, Plus, ShieldOff, Trash2, UserPlus } from 'lucide-react';

interface Policy {
  id: string;
  name: string;
  version: string;
  status: string; // Published | Deprecated
  policy_type: string; // GDPR | NDPA | HIPAA | AI
  risk_threshold: number;
  created_at: string;
}

interface Label {
  id: string;
  name: string;
  sensitivity: string;
  description: string;
}

interface Grant {
  id: string;
  label_id: string;
  role_id?: string;
  user_id?: string;
}

interface Member {
  id: string;
  name: string;
  email: string;
}

const POLICY_TYPES = ['GDPR', 'NDPA', 'HIPAA', 'AI'];

// Every workspace has exactly these four sensitivity tiers (the backend
// enforces one label row per tier, per workspace) — this isn't a free-form
// tagging system, it's naming and describing each tier and who may read it.
const SENSITIVITY_TIERS = ['public', 'internal', 'confidential', 'restricted'] as const;
// Sensitivity is conveyed by the tier name text alone now — no per-tier
// color-coding.
const TIER_COLOR: Record<string, string> = {
  public: 'border-hairline bg-surface-subtle text-secondary',
  internal: 'border-hairline bg-surface-subtle text-secondary',
  confidential: 'border-hairline-strong bg-surface-subtle text-primary',
  restricted: 'border-hairline-strong bg-surface-subtle text-primary',
};

export default function GovernancePage() {
  const [isAdmin, setIsAdmin] = useState<boolean | null>(null);
  const [policies, setPolicies] = useState<Policy[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [name, setName] = useState('');
  const [policyType, setPolicyType] = useState('GDPR');
  const [riskThreshold, setRiskThreshold] = useState(50);
  const [creating, setCreating] = useState(false);

  const [labels, setLabels] = useState<Label[]>([]);
  const [grants, setGrants] = useState<Grant[]>([]);
  const [members, setMembers] = useState<Member[]>([]);
  const [labelsLoading, setLabelsLoading] = useState(true);
  const [labelsError, setLabelsError] = useState<string | null>(null);
  const [newLabelName, setNewLabelName] = useState<Record<string, string>>({});
  const [newLabelDesc, setNewLabelDesc] = useState<Record<string, string>>({});
  const [labelBusy, setLabelBusy] = useState<string | null>(null);
  const [grantLabelId, setGrantLabelId] = useState('');
  const [grantUserId, setGrantUserId] = useState('');
  const [grantBusy, setGrantBusy] = useState(false);

  useEffect(() => {
    // UI gate mirroring the backend's governance:manage requirement (owners
    // and admins) — the API still enforces it server-side.
    const user = getStoredUser();
    React.startTransition(() => {
      setIsAdmin(isWorkspaceAdmin(user));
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

  const loadLabels = useCallback(() => {
    setLabelsLoading(true);
    setLabelsError(null);
    Promise.all([
      fetch('/api/labels').then(r => r.json()),
      fetch('/api/labels/grants').then(r => r.json()),
      fetch('/api/users').then(r => r.json()),
    ])
      .then(([l, g, u]) => {
        if (l.success === false) {
          setLabelsError(l.error?.message || 'Failed to load sensitivity labels.');
          return;
        }
        setLabels(Array.isArray(l.data) ? l.data : []);
        setGrants(Array.isArray(g.data) ? g.data : []);
        setMembers(Array.isArray(u.data) ? u.data : []);
      })
      .catch(() => setLabelsError('Failed to reach the governance service.'))
      .finally(() => setLabelsLoading(false));
  }, []);

  useEffect(() => {
    if (isAdmin) { load(); loadLabels(); }
  }, [isAdmin, load, loadLabels]);

  const createLabel = (sensitivity: string) => {
    const labelName = (newLabelName[sensitivity] || '').trim();
    if (!labelName) return;
    setLabelBusy(sensitivity);
    fetch('/api/labels', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name: labelName, sensitivity, description: newLabelDesc[sensitivity] || '' }),
    })
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setLabelsError(d.error?.message || 'Failed to create the label.');
          return;
        }
        setNewLabelName(v => ({ ...v, [sensitivity]: '' }));
        setNewLabelDesc(v => ({ ...v, [sensitivity]: '' }));
        loadLabels();
      })
      .catch(() => setLabelsError('Failed to create the label.'))
      .finally(() => setLabelBusy(null));
  };

  const deleteLabel = (id: string) => {
    setLabelBusy(id);
    fetch(`/api/labels/${id}`, { method: 'DELETE' })
      .then(() => loadLabels())
      .catch(() => setLabelsError('Failed to delete the label.'))
      .finally(() => setLabelBusy(null));
  };

  const createGrant = () => {
    if (!grantLabelId || !grantUserId) return;
    setGrantBusy(true);
    fetch('/api/labels/grants', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ label_id: grantLabelId, user_id: grantUserId }),
    })
      .then(r => r.json())
      .then(d => {
        if (d.success === false) {
          setLabelsError(d.error?.message || 'Failed to grant access.');
          return;
        }
        setGrantUserId('');
        loadLabels();
      })
      .catch(() => setLabelsError('Failed to grant access.'))
      .finally(() => setGrantBusy(false));
  };

  const revokeGrant = (id: string) => {
    setLabelBusy(id);
    fetch(`/api/labels/grants/${id}`, { method: 'DELETE' })
      .then(() => loadLabels())
      .catch(() => setLabelsError('Failed to revoke the grant.'))
      .finally(() => setLabelBusy(null));
  };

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
        <div className="max-w-2xl mx-auto py-16 text-center space-y-3 text-secondary">
          <ShieldOff size={32} className="mx-auto text-secondary" />
          <h2 className="text-lg font-bold text-primary">Administrator access required</h2>
          <p className="text-sm text-secondary">
            Governance policies can only be managed by organization administrators.
          </p>
        </div>
      </DashboardLayout>
    );
  }

  return (
    <DashboardLayout title="Governance">
      <div className="space-y-8 max-w-5xl mx-auto font-sans text-primary">

        <div className="flex flex-col gap-2">
          <h2 className="text-2xl font-bold text-primary tracking-tight">Governance Policies</h2>
          <p className="text-sm text-secondary max-w-xl">
            Organization-wide AI governance and compliance policies enforced by the policy decision point.
          </p>
        </div>

        {error && (
          <div className="p-4 border border-hairline bg-surface-subtle rounded-xl text-sm text-secondary">{error}</div>
        )}

        {/* Create form */}
        <div className="p-6 bg-white/90 dark:bg-surface/90 border border-hairline rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-primary text-sm flex items-center gap-2">
            <Plus size={16} className="text-action-primary" /> New policy
          </h3>
          <div className="grid md:grid-cols-4 gap-3">
            <input
              value={name}
              onChange={e => setName(e.target.value)}
              placeholder="Policy name"
              className="md:col-span-2 px-3 py-2.5 rounded-lg bg-white dark:bg-canvas border border-hairline text-xs text-primary placeholder:text-secondary focus:border-action-primary/50 focus:outline-none"
            />
            <select
              value={policyType}
              onChange={e => setPolicyType(e.target.value)}
              className="px-3 py-2.5 rounded-lg bg-white dark:bg-canvas border border-hairline text-xs text-primary focus:border-action-primary/50 focus:outline-none"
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
                className="w-20 px-3 py-2.5 rounded-lg bg-white dark:bg-canvas border border-hairline text-xs text-primary focus:border-action-primary/50 focus:outline-none"
              />
              <span className="text-[10px] text-secondary uppercase font-bold tracking-wider">Risk ≤</span>
            </div>
          </div>
          <button
            onClick={create}
            disabled={name.trim().length === 0 || creating}
            className="px-4 py-2.5 rounded-lg bg-action-primary hover:bg-action-primary-hover disabled:opacity-40 text-xs font-bold text-action-primary-text transition"
          >
            Create policy
          </button>
        </div>

        {/* Policy list */}
        <div className="p-6 bg-white/90 dark:bg-surface/90 border border-hairline rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-primary text-sm flex items-center gap-2">
            <Landmark size={16} className="text-action-primary" /> Active policies
          </h3>
          {loading && <div className="h-20 rounded-xl bg-surface-subtle animate-pulse" />}
          {!loading && policies.length === 0 && (
            <p className="py-8 text-center text-sm text-secondary">No policies defined for this organization yet.</p>
          )}
          {policies.length > 0 && (
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead>
                  <tr className="border-b border-hairline text-[10px] uppercase font-bold tracking-wider text-secondary">
                    <th className="pb-3">Name</th>
                    <th className="pb-3">Type</th>
                    <th className="pb-3">Version</th>
                    <th className="pb-3 text-center">Risk threshold</th>
                    <th className="pb-3 text-right">Status</th>
                  </tr>
                </thead>
                <tbody>
                  {policies.map(p => (
                    <tr key={p.id} className="border-b border-hairline hover:bg-surface-subtle transition">
                      <td className="py-3.5 text-primary font-semibold">{p.name}</td>
                      <td className="py-3.5">
                        <span className="px-2 py-0.5 rounded bg-white dark:bg-canvas border border-hairline text-[10px] font-mono text-action-primary">
                          {p.policy_type}
                        </span>
                      </td>
                      <td className="py-3.5 font-mono text-[10px] text-secondary">{p.version}</td>
                      <td className="py-3.5 text-center font-mono">{p.risk_threshold}</td>
                      <td className="py-3.5 text-right">
                        <span className="text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border border-hairline-strong bg-surface-subtle text-secondary">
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

        {/* Sensitivity labels — one per tier, plus who can read each */}
        <div className="p-6 bg-white/90 dark:bg-surface/90 border border-hairline rounded-2xl space-y-4 backdrop-blur-md">
          <div>
            <h3 className="font-bold text-primary text-sm flex items-center gap-2">
              <Lock size={16} className="text-action-primary" /> Sensitivity labels
            </h3>
            <p className="text-xs text-secondary mt-1">
              Name and describe what each of the four tiers means here — restricted documents and memory are hidden from anyone without a grant below.
            </p>
          </div>
          {labelsError && (
            <div className="p-3 border border-hairline bg-surface-subtle rounded-lg text-xs text-secondary">{labelsError}</div>
          )}
          {labelsLoading && <div className="h-20 rounded-xl bg-surface-subtle animate-pulse" />}
          {!labelsLoading && (
            <div className="space-y-2">
              {SENSITIVITY_TIERS.map((tier) => {
                const existing = labels.find((l) => l.sensitivity === tier);
                return (
                  <div key={tier} className="p-4 rounded-xl border border-hairline bg-white dark:bg-canvas">
                    <div className="flex items-center gap-2 mb-2">
                      <span className={`text-[9px] font-bold uppercase tracking-wider px-2 py-0.5 rounded-full border ${TIER_COLOR[tier]}`}>{tier}</span>
                      {existing && (
                        <button
                          onClick={() => deleteLabel(existing.id)}
                          disabled={labelBusy === existing.id}
                          className="ml-auto text-secondary hover:text-secondary disabled:opacity-40 transition"
                          aria-label={`Remove the ${tier} label`}
                        >
                          <Trash2 size={13} />
                        </button>
                      )}
                    </div>
                    {existing ? (
                      <div>
                        <p className="text-sm font-semibold text-primary">{existing.name}</p>
                        {existing.description && <p className="text-xs text-secondary mt-0.5">{existing.description}</p>}
                      </div>
                    ) : (
                      <div className="grid md:grid-cols-3 gap-2">
                        <input
                          value={newLabelName[tier] || ''}
                          onChange={(e) => setNewLabelName((v) => ({ ...v, [tier]: e.target.value }))}
                          placeholder="Name (e.g. Board-only)"
                          className="px-3 py-2 rounded-lg bg-white dark:bg-surface border border-hairline text-xs text-primary placeholder:text-secondary focus:border-action-primary/50 focus:outline-none"
                        />
                        <input
                          value={newLabelDesc[tier] || ''}
                          onChange={(e) => setNewLabelDesc((v) => ({ ...v, [tier]: e.target.value }))}
                          placeholder="What belongs here (optional)"
                          className="px-3 py-2 rounded-lg bg-white dark:bg-surface border border-hairline text-xs text-primary placeholder:text-secondary focus:border-action-primary/50 focus:outline-none"
                        />
                        <button
                          onClick={() => createLabel(tier)}
                          disabled={!(newLabelName[tier] || '').trim() || labelBusy === tier}
                          className="px-3 py-2 rounded-lg bg-action-primary hover:bg-action-primary-hover disabled:opacity-40 text-xs font-bold text-action-primary-text transition"
                        >
                          Define
                        </button>
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          )}
        </div>

        {/* Grants — who can read a sensitivity tier beyond the default */}
        <div className="p-6 bg-white/90 dark:bg-surface/90 border border-hairline rounded-2xl space-y-4 backdrop-blur-md">
          <h3 className="font-bold text-primary text-sm flex items-center gap-2">
            <UserPlus size={16} className="text-action-primary" /> Who can read what
          </h3>
          {!labelsLoading && labels.length === 0 && (
            <p className="text-sm text-secondary">Define at least one label above before granting access to it.</p>
          )}
          {!labelsLoading && labels.length > 0 && (
            <>
              <div className="grid md:grid-cols-3 gap-2">
                <select
                  value={grantLabelId}
                  onChange={(e) => setGrantLabelId(e.target.value)}
                  className="px-3 py-2.5 rounded-lg bg-white dark:bg-canvas border border-hairline text-xs text-primary focus:border-action-primary/50 focus:outline-none"
                >
                  <option value="">Label…</option>
                  {labels.map((l) => <option key={l.id} value={l.id}>{l.name} ({l.sensitivity})</option>)}
                </select>
                <select
                  value={grantUserId}
                  onChange={(e) => setGrantUserId(e.target.value)}
                  className="px-3 py-2.5 rounded-lg bg-white dark:bg-canvas border border-hairline text-xs text-primary focus:border-action-primary/50 focus:outline-none"
                >
                  <option value="">Person…</option>
                  {members.map((m) => <option key={m.id} value={m.id}>{m.name || m.email}</option>)}
                </select>
                <button
                  onClick={createGrant}
                  disabled={!grantLabelId || !grantUserId || grantBusy}
                  className="px-3 py-2.5 rounded-lg bg-action-primary hover:bg-action-primary-hover disabled:opacity-40 text-xs font-bold text-action-primary-text transition"
                >
                  Grant access
                </button>
              </div>
              {grants.length === 0 ? (
                <p className="text-sm text-secondary py-2">No one has been individually granted access yet — only whatever your role already reads by default.</p>
              ) : (
                <ul className="divide-y divide-hairline">
                  {grants.map((g) => {
                    const label = labels.find((l) => l.id === g.label_id);
                    const member = members.find((m) => m.id === g.user_id);
                    return (
                      <li key={g.id} className="flex items-center gap-3 py-2.5 text-xs">
                        <span className="text-primary font-semibold">{member ? (member.name || member.email) : g.user_id ? 'A former member' : 'A role'}</span>
                        <span className="text-secondary">can read</span>
                        <span className="text-primary font-semibold">{label ? label.name : g.label_id}</span>
                        <button
                          onClick={() => revokeGrant(g.id)}
                          disabled={labelBusy === g.id}
                          className="ml-auto text-secondary hover:text-secondary disabled:opacity-40 transition"
                          aria-label="Revoke this grant"
                        >
                          <Trash2 size={13} />
                        </button>
                      </li>
                    );
                  })}
                </ul>
              )}
            </>
          )}
        </div>

      </div>
    </DashboardLayout>
  );
}
