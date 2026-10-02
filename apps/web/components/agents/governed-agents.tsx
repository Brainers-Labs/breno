'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { AlertCircle, Bot, CheckCircle2, Loader2, Pause, Pencil, Play, Plus, ShieldCheck, Trash2, X } from 'lucide-react';
import { getStoredUser, isWorkspaceAdmin } from '@/lib/auth';

type Risk = 'low' | 'medium' | 'high' | 'critical';
type Outcome = 'allow' | 'approve' | 'deny';

interface Version {
  version: number;
  instructions: string;
  tool_grants: string[];
  max_risk: Risk;
  approval_policy: Record<Risk, Outcome>;
  approver_roles: string[];
  approval_ttl_minutes: number;
  skill_ids?: string[];
}

interface ApprovedSkill {
  id: string;
  name: string;
  approved_version?: number;
  approved?: { required_tools: string[] };
}

export interface AgentDefinition {
  id: string;
  name: string;
  description: string;
  runtime: string;
  status: 'active' | 'paused' | 'archived';
  current_version: number;
  version?: Version;
}

interface Catalog {
  runtimes: { name: string; risk: Risk }[];
  tools: { key: string; risk: Risk }[];
  presets: Record<string, { max_risk: Risk; approval_policy: Record<Risk, Outcome>; approver_roles: string[]; approval_ttl_minutes: number }>;
}

interface LaunchedTask {
  id: string;
  agent_name: string;
  goal: string;
  status: string;
  duration_ms: number;
  created_at: string;
}

const PRESET_COPY: Record<string, string> = {
  observe: 'Reads and reports. Can’t take any action.',
  supervised: 'Low-risk steps run on their own; anything that sends or changes something waits for approval.',
  trusted: 'Also runs medium-risk steps (posting, filing issues) on its own; high-risk steps still need approval.',
};

const connectorLabels: Record<string, string> = {
  slack: 'Slack', gmail: 'Gmail', email: 'Email', calendar: 'Calendar', github: 'GitHub', jira: 'Jira', whatsapp: 'WhatsApp',
};

function toolLabel(key: string): string {
  const [c, a] = key.split(':');
  return `${connectorLabels[c] || c} · ${a.replace(`${c}_`, '').replace(/_/g, ' ')}`;
}

// presetOf names the preset a version matches, or "custom".
function presetOf(v: Version | undefined, catalog: Catalog | null): string {
  if (!v || !catalog) return 'custom';
  for (const [name, p] of Object.entries(catalog.presets)) {
    const same = p.max_risk === v.max_risk && (['low', 'medium', 'high', 'critical'] as Risk[]).every((r) => p.approval_policy[r] === v.approval_policy[r]);
    if (same) return name;
  }
  return 'custom';
}

function policySummary(v?: Version): string {
  if (!v) return '';
  const ask = (['low', 'medium', 'high', 'critical'] as Risk[]).filter((r) => v.approval_policy[r] === 'approve');
  const auto = (['low', 'medium', 'high'] as Risk[]).filter((r) => v.approval_policy[r] === 'allow');
  const parts = [];
  if (auto.length) parts.push(`${auto.join(' & ')} runs on its own`);
  if (ask.length) parts.push(`${ask.join(' & ')} needs approval`);
  parts.push(`nothing above ${v.max_risk}`);
  return parts.join(' · ');
}

interface FormState {
  id?: string;
  name: string;
  description: string;
  runtime: string;
  instructions: string;
  preset: string;
  tool_grants: string[];
  skill_ids: string[];
  approver_roles: string[];
  ttl_hours: number;
}

const emptyForm: FormState = {
  name: '', description: '', runtime: 'Custom', instructions: '', preset: 'supervised',
  tool_grants: [], skill_ids: [], approver_roles: ['owner', 'admin'], ttl_hours: 24,
};

export function GovernedAgents({ onLaunched }: { onLaunched: (t: LaunchedTask) => void }) {
  const [defs, setDefs] = useState<AgentDefinition[]>([]);
  const [catalog, setCatalog] = useState<Catalog | null>(null);
  const [loading, setLoading] = useState(true);
  const [message, setMessage] = useState<{ text: string; ok: boolean } | null>(null);
  const [form, setForm] = useState<FormState | null>(null);
  const [saving, setSaving] = useState(false);
  const [goals, setGoals] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState<string | null>(null);
  const [canManage, setCanManage] = useState(false);
  const [skills, setSkills] = useState<ApprovedSkill[]>([]);

  useEffect(() => setCanManage(isWorkspaceAdmin(getStoredUser())), []);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [d, c, s] = await Promise.all([fetch('/api/agents/definitions'), fetch('/api/agents/definitions/catalog'), fetch('/api/skills')]);
      const dj = await d.json();
      const cj = await c.json();
      const sj = await s.json().catch(() => ({}));
      setDefs(dj.data || []);
      setCatalog(cj.data || null);
      // Only approved skills can be followed; drafts never reach an agent.
      setSkills(((sj.data?.skills || []) as ApprovedSkill[]).filter((k) => k.approved_version));
    } catch {
      setMessage({ text: 'Could not load agents.', ok: false });
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const edit = (d: AgentDefinition) =>
    setForm({
      id: d.id, name: d.name, description: d.description, runtime: d.runtime,
      instructions: d.version?.instructions || '', preset: presetOf(d.version, catalog) === 'custom' ? 'supervised' : presetOf(d.version, catalog),
      tool_grants: d.version?.tool_grants || [], skill_ids: d.version?.skill_ids || [], approver_roles: d.version?.approver_roles || ['owner', 'admin'],
      ttl_hours: Math.round((d.version?.approval_ttl_minutes || 1440) / 60),
    });

  const save = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!form) return;
    setSaving(true);
    const body = {
      name: form.name, description: form.description, runtime: form.runtime, instructions: form.instructions,
      preset: form.preset, tool_grants: form.runtime === 'Custom' ? form.tool_grants : [],
      skill_ids: form.runtime === 'Custom' ? form.skill_ids : [],
      approver_roles: form.approver_roles, approval_ttl_minutes: Math.max(1, form.ttl_hours) * 60,
    };
    try {
      const res = await fetch(form.id ? `/api/agents/definitions/${form.id}` : '/api/agents/definitions', {
        method: form.id ? 'PUT' : 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      const json = await res.json();
      if (!res.ok) throw new Error(json.error?.message || 'Could not save the agent.');
      setMessage({ text: form.id ? `Saved as version ${json.data.current_version}.` : `${json.data.name} is ready.`, ok: true });
      setForm(null);
      load();
    } catch (err) {
      setMessage({ text: (err as Error).message, ok: false });
    } finally {
      setSaving(false);
    }
  };

  const act = async (d: AgentDefinition, what: 'pause' | 'resume' | 'archive') => {
    setBusy(d.id);
    try {
      const res = await fetch(what === 'archive' ? `/api/agents/definitions/${d.id}` : `/api/agents/definitions/${d.id}/${what}`, {
        method: what === 'archive' ? 'DELETE' : 'POST',
      });
      const json = await res.json();
      if (!res.ok) throw new Error(json.error?.message || 'That did not work.');
      load();
    } catch (err) {
      setMessage({ text: (err as Error).message, ok: false });
    } finally {
      setBusy(null);
    }
  };

  const run = async (d: AgentDefinition) => {
    const goal = (goals[d.id] || '').trim();
    if (!goal) return;
    setBusy(d.id);
    try {
      const res = await fetch(`/api/agents/definitions/${d.id}/run`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ goal }),
      });
      const json = await res.json();
      if (!res.ok) throw new Error(json.error?.message || 'The agent could not start.');
      setGoals((g) => ({ ...g, [d.id]: '' }));
      onLaunched(json.data);
    } catch (err) {
      setMessage({ text: (err as Error).message, ok: false });
    } finally {
      setBusy(null);
    }
  };

  return (
    <section className="space-y-4">
      <div className="flex items-end justify-between gap-3 flex-wrap">
        <div>
          <h2 className="text-lg font-bold text-primary flex items-center gap-2">
            <ShieldCheck size={18} className="text-intelligence-accent" /> Your agents
          </h2>
          <p className="text-xs text-secondary max-w-xl">
            Each agent has an owner, instructions, the tools it may use and an approval policy. Every change is a new version.
          </p>
        </div>
        {canManage && (
          <button
            onClick={() => setForm({ ...emptyForm })}
            className="px-4 py-2 bg-action-primary hover:bg-action-primary-hover text-action-primary-text rounded-xl text-xs font-semibold flex items-center gap-1.5"
          >
            <Plus size={12} /> New agent
          </button>
        )}
      </div>

      {message && (
        <div className="p-3 rounded-2xl text-sm border border-hairline bg-surface-subtle text-secondary flex items-center gap-2">
          {message.ok ? <CheckCircle2 size={14} className="shrink-0" /> : <AlertCircle size={14} className="shrink-0" />}
          {message.text}
        </div>
      )}

      {form && catalog && (
        <form onSubmit={save} className="p-5 bg-surface border border-hairline rounded-2xl space-y-4">
          <div className="flex items-center justify-between">
            <h3 className="text-sm font-bold text-primary">{form.id ? `Edit ${form.name}` : 'New agent'}</h3>
            <button type="button" onClick={() => setForm(null)} aria-label="Close"><X size={16} /></button>
          </div>
          <div className="grid md:grid-cols-2 gap-3">
            <label className="text-xs space-y-1">
              <span className="font-semibold">Name</span>
              <input required maxLength={80} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })}
                className="w-full px-3 py-2 text-sm rounded-xl border border-hairline bg-surface" />
            </label>
            <label className="text-xs space-y-1">
              <span className="font-semibold">Runs on</span>
              <select disabled={!!form.id} value={form.runtime} onChange={(e) => setForm({ ...form, runtime: e.target.value })}
                className="w-full px-3 py-2 text-sm rounded-xl border border-hairline bg-surface disabled:opacity-60">
                {catalog.runtimes.map((r) => (
                  <option key={r.name} value={r.name}>{r.name === 'Custom' ? 'Your instructions (can propose actions)' : r.name}</option>
                ))}
              </select>
            </label>
          </div>
          <label className="text-xs space-y-1 block">
            <span className="font-semibold">What it’s for</span>
            <input value={form.description} onChange={(e) => setForm({ ...form, description: e.target.value })}
              className="w-full px-3 py-2 text-sm rounded-xl border border-hairline bg-surface" />
          </label>
          <label className="text-xs space-y-1 block">
            <span className="font-semibold">Instructions</span>
            <textarea rows={4} maxLength={8000} value={form.instructions} onChange={(e) => setForm({ ...form, instructions: e.target.value })}
              placeholder="e.g. Every Friday, summarize decisions and promises from this week and propose one post to #team."
              className="w-full px-3 py-2 text-sm rounded-xl border border-hairline bg-surface" />
          </label>

          <fieldset className="space-y-2">
            <legend className="text-xs font-semibold mb-1">Autonomy</legend>
            {Object.keys(catalog.presets).map((name) => (
              <label key={name} className="flex items-start gap-2 text-xs cursor-pointer">
                <input type="radio" name="preset" checked={form.preset === name} onChange={() => setForm({ ...form, preset: name })} className="mt-0.5" />
                <span><span className="font-semibold capitalize">{name}</span> — {PRESET_COPY[name]}</span>
              </label>
            ))}
            <p className="text-[11px] text-secondary">Critical steps are never allowed for agents.</p>
          </fieldset>

          {form.runtime === 'Custom' && (
            <fieldset>
              <legend className="text-xs font-semibold mb-2">Tools it may propose</legend>
              <div className="flex flex-wrap gap-2">
                {catalog.tools.map((t) => {
                  const on = form.tool_grants.includes(t.key);
                  return (
                    <button type="button" key={t.key}
                      onClick={() => setForm({ ...form, tool_grants: on ? form.tool_grants.filter((k) => k !== t.key) : [...form.tool_grants, t.key] })}
                      className={`px-3 py-1.5 rounded-full border text-xs ${on ? 'border-action-primary bg-action-primary/10 text-action-primary' : 'border-hairline text-secondary'}`}>
                      {toolLabel(t.key)} · {t.risk}
                    </button>
                  );
                })}
              </div>
            </fieldset>
          )}

          {form.runtime === 'Custom' && (
            <fieldset>
              <legend className="text-xs font-semibold mb-2">Skills it follows</legend>
              {skills.length === 0 ? (
                <p className="text-[11px] text-secondary">No approved skills yet. Teach or write one under Skills.</p>
              ) : (
                <div className="flex flex-wrap gap-2">
                  {skills.map((k) => {
                    const on = form.skill_ids.includes(k.id);
                    const missing = (k.approved?.required_tools || []).filter((t) => !form.tool_grants.includes(t));
                    return (
                      <button type="button" key={k.id} title={missing.length ? `Needs tools: ${missing.join(', ')}` : undefined}
                        onClick={() => setForm({ ...form, skill_ids: on ? form.skill_ids.filter((x) => x !== k.id) : [...form.skill_ids, k.id] })}
                        className={`px-3 py-1.5 rounded-full border text-xs ${on ? 'border-action-primary bg-action-primary/10 text-action-primary' : 'border-hairline text-secondary'}`}>
                        {k.name} · v{k.approved_version}{on && missing.length > 0 ? ' · needs tools' : ''}
                      </button>
                    );
                  })}
                </div>
              )}
            </fieldset>
          )}

          <div className="grid md:grid-cols-2 gap-3">
            <fieldset>
              <legend className="text-xs font-semibold mb-2">Who can approve</legend>
              <div className="flex gap-3 text-xs">
                {['owner', 'admin', 'member'].map((r) => (
                  <label key={r} className="flex items-center gap-1 capitalize">
                    <input type="checkbox" checked={form.approver_roles.includes(r)}
                      onChange={(e) => setForm({ ...form, approver_roles: e.target.checked ? [...form.approver_roles, r] : form.approver_roles.filter((x) => x !== r) })} />
                    {r}s
                  </label>
                ))}
              </div>
            </fieldset>
            <label className="text-xs space-y-1">
              <span className="font-semibold">Approvals expire after (hours)</span>
              <input type="number" min={1} max={168} value={form.ttl_hours} onChange={(e) => setForm({ ...form, ttl_hours: Number(e.target.value) })}
                className="w-28 px-3 py-2 text-sm rounded-xl border border-hairline bg-surface" />
            </label>
          </div>

          <button type="submit" disabled={saving}
            className="px-4 py-2 bg-action-primary hover:bg-action-primary-hover text-action-primary-text rounded-xl text-xs font-semibold disabled:opacity-50">
            {saving ? 'Saving…' : form.id ? 'Save new version' : 'Create agent'}
          </button>
        </form>
      )}

      {loading ? (
        <div className="h-24 rounded-2xl bg-surface-subtle animate-pulse" />
      ) : defs.length === 0 ? (
        <p className="text-sm text-secondary py-6 text-center">
          No agents yet.{canManage ? ' Create one to give Breno a job with clear limits.' : ' Ask a workspace admin to create one.'}
        </p>
      ) : (
        <div className="grid md:grid-cols-2 gap-4">
          {defs.map((d) => (
            <article key={d.id} className="p-5 bg-surface border border-hairline rounded-2xl space-y-3">
              <header className="flex items-start justify-between gap-2">
                <div>
                  <h3 className="text-sm font-bold text-primary flex items-center gap-1.5">
                    <Bot size={14} className="text-intelligence-accent" /> {d.name}
                  </h3>
                  <p className="text-[11px] text-secondary">
                    v{d.current_version} · {presetOf(d.version, catalog)} · {d.status}
                  </p>
                </div>
                {canManage && (
                  <div className="flex gap-1">
                    <button onClick={() => edit(d)} aria-label={`Edit ${d.name}`} className="p-1.5 rounded-lg hover:bg-surface-subtle"><Pencil size={13} /></button>
                    <button onClick={() => act(d, d.status === 'active' ? 'pause' : 'resume')} aria-label={d.status === 'active' ? 'Pause' : 'Resume'} disabled={busy === d.id}
                      className="p-1.5 rounded-lg hover:bg-surface-subtle">{d.status === 'active' ? <Pause size={13} /> : <Play size={13} />}</button>
                    <button onClick={() => act(d, 'archive')} aria-label={`Archive ${d.name}`} disabled={busy === d.id}
                      className="p-1.5 rounded-lg hover:bg-surface-subtle text-secondary"><Trash2 size={13} /></button>
                  </div>
                )}
              </header>
              {d.description && <p className="text-xs text-secondary">{d.description}</p>}
              <p className="text-[11px] text-secondary">{policySummary(d.version)}</p>
              {d.version && d.version.tool_grants.length > 0 && (
                <div className="flex flex-wrap gap-1">
                  {d.version.tool_grants.map((t) => (
                    <span key={t} className="px-2 py-0.5 rounded-full border border-hairline text-[10px]">{toolLabel(t)}</span>
                  ))}
                </div>
              )}
              {d.version?.skill_ids && d.version.skill_ids.length > 0 && (
                <p className="text-[11px] text-secondary">
                  Follows: {d.version.skill_ids.map((id) => skills.find((k) => k.id === id)?.name || 'a skill no longer approved').join(', ')}
                </p>
              )}
              {d.status === 'active' && (
                <div className="flex gap-2">
                  <input value={goals[d.id] || ''} onChange={(e) => setGoals((g) => ({ ...g, [d.id]: e.target.value }))}
                    onKeyDown={(e) => { if (e.key === 'Enter') run(d); }}
                    placeholder="Give it a goal"
                    className="flex-1 px-3 py-2 text-xs rounded-xl border border-hairline bg-surface" />
                  <button onClick={() => run(d)} disabled={busy === d.id || !(goals[d.id] || '').trim()}
                    className="px-3 py-2 rounded-xl bg-action-primary hover:bg-action-primary-hover text-action-primary-text text-xs font-semibold disabled:opacity-50 flex items-center gap-1">
                    {busy === d.id ? <Loader2 size={12} className="animate-spin" /> : <Play size={12} />} Run
                  </button>
                </div>
              )}
            </article>
          ))}
        </div>
      )}
    </section>
  );
}
