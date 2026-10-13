'use client';

import Link from 'next/link';
import { useParams, useSearchParams } from 'next/navigation';
import React, { Suspense, useCallback, useEffect, useRef, useState } from 'react';
import { ArrowLeft, ArrowUp, Loader2, Lock, Pause, Play } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, EmptyCard, Field, Notice, PageContainer, Pill, SkeletonRows, UnderlineTabs, inputClass,
} from '@/components/page/primitives';
import { Markdown } from '@/components/page/markdown';
import { AgentDefinition, AgentTask, OUTCOME_COPY, PRESETS, avatarFor, presetOf } from '@/lib/agents';
import { getStoredUser, isWorkspaceAdmin } from '@/lib/auth';
import { cn } from '@/lib/utils';

interface Catalog {
  tools: { key: string; risk: string }[];
}
interface WorkspaceSkill {
  id: string;
  name: string;
  approved_version?: number;
}

function toolLabel(key: string) {
  if (key === 'breno:artifact_publish') return 'Publish artifacts';
  const [c, a] = key.split(':');
  return `${c.charAt(0).toUpperCase() + c.slice(1)} · ${(a || '').replace(`${c}_`, '').replace(/_/g, ' ')}`;
}

function AgentDetail() {
  const { id } = useParams<{ id: string }>();
  const search = useSearchParams();
  const [agent, setAgent] = useState<AgentDefinition | null>(null);
  const [tasks, setTasks] = useState<AgentTask[]>([]);
  const [tab, setTab] = useState<'chat' | 'settings'>('chat');
  const [error, setError] = useState('');
  const [canManage, setCanManage] = useState(false);

  const load = useCallback(async () => {
    try {
      const [a, t] = await Promise.all([
        fetch(`/api/agents/definitions/${id}`).then((r) => r.json()),
        fetch('/api/agents/tasks').then((r) => r.json()),
      ]);
      if (a?.success === false) throw new Error(a.error?.message || 'Agent not found');
      setAgent(a.data);
      setTasks(((t?.data ?? []) as AgentTask[]).filter((x) => x.agent_definition_id === id));
    } catch (e) {
      setError((e as Error).message);
    }
  }, [id]);

  useEffect(() => {
    setCanManage(isWorkspaceAdmin(getStoredUser()));
    load();
  }, [load]);

  // Poll while something is running.
  useEffect(() => {
    if (!tasks.some((t) => t.status === 'pending' || t.status === 'running')) return;
    const h = setTimeout(load, 2500);
    return () => clearTimeout(h);
  }, [tasks, load]);

  const setStatus = async (action: 'pause' | 'resume') => {
    const res = await fetch(`/api/agents/definitions/${id}/${action}`, { method: 'POST' });
    const d = await res.json();
    if (res.ok) setAgent(d.data);
    else setError(d.error?.message || 'Could not change the agent');
  };

  if (error && !agent) {
    return (
      <PageContainer width="narrow">
        <EmptyCard title="Agent not available" description={error} actions={<Link href="/agents" className="text-sm font-semibold underline">Back to agents</Link>} />
      </PageContainer>
    );
  }
  if (!agent) {
    return (
      <PageContainer width="narrow">
        <SkeletonRows rows={3} />
      </PageContainer>
    );
  }

  return (
    <PageContainer width="narrow">
      <Link href="/agents" className="mb-4 inline-flex items-center gap-1.5 text-xs font-medium text-secondary hover:text-primary">
        <ArrowLeft size={13} /> Agents
      </Link>
      <div className="mb-5 flex flex-wrap items-start gap-4">
        <span className="flex h-14 w-14 items-center justify-center rounded-[14px] border border-hairline bg-surface-subtle text-2xl">{avatarFor(agent)}</span>
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2">
            <h1 className="text-[22px] font-semibold tracking-tight text-primary">{agent.name}</h1>
            {agent.visibility === 'private' && <Lock size={14} className="text-secondary" aria-label="Private" />}
          </div>
          <div className="mt-1 flex flex-wrap gap-1.5">
            <Pill>{agent.status === 'active' ? 'Active' : 'Paused'}</Pill>
            <Pill>{PRESETS.find((p) => p.key === presetOf(agent.version))?.label}</Pill>
            <Pill>Version {agent.current_version}</Pill>
          </div>
        </div>
        {canManage && (
          <Button variant="secondary" icon={agent.status === 'active' ? <Pause size={14} /> : <Play size={14} />} onClick={() => setStatus(agent.status === 'active' ? 'pause' : 'resume')}>
            {agent.status === 'active' ? 'Pause' : 'Resume'}
          </Button>
        )}
      </div>
      {search?.get('created') && <Notice kind="success" className="mb-4">{agent.name} is ready. Give it its first job below.</Notice>}

      <UnderlineTabs
        className="mb-5"
        value={tab}
        onChange={setTab}
        items={[{ value: 'chat', label: 'Chat' }, ...(canManage ? [{ value: 'settings' as const, label: 'Settings' }] : [])]}
      />
      {tab === 'chat' ? <AgentChat agent={agent} tasks={tasks} onRun={load} /> : <AgentSettings agent={agent} onSaved={(a) => { setAgent(a); setTab('chat'); }} />}
    </PageContainer>
  );
}

function AgentChat({ agent, tasks, onRun }: { agent: AgentDefinition; tasks: AgentTask[]; onRun: () => void }) {
  const [goal, setGoal] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const end = useRef<HTMLDivElement>(null);
  const ordered = [...tasks].reverse();

  useEffect(() => end.current?.scrollIntoView({ block: 'end' }), [tasks.length]);

  const send = async () => {
    if (!goal.trim()) return;
    setBusy(true);
    setError('');
    const res = await fetch(`/api/agents/definitions/${agent.id}/run`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ goal: goal.trim() }),
    });
    const d = await res.json().catch(() => ({}));
    if (!res.ok) setError(d.error?.message || 'The agent couldn’t start');
    else setGoal('');
    setBusy(false);
    onRun();
  };

  return (
    <div>
      {ordered.length === 0 ? (
        <EmptyCard className="py-12" title={`Ask ${agent.name} to do something`} description="Each message starts a run under the agent’s approval policy. Anything that sends, changes or pays waits for approval under Workflows → Approvals." />
      ) : (
        <div className="space-y-4">
          {ordered.map((t) => (
            <div key={t.id} className="space-y-2">
              <div className="ml-auto max-w-[80%] rounded-[14px] bg-surface-subtle px-4 py-2.5 text-sm text-primary">{t.goal}</div>
              <Card className="max-w-[92%] px-4 py-3">
                {t.status === 'pending' || t.status === 'running' ? (
                  <p className="flex items-center gap-2 text-sm text-secondary"><Loader2 size={14} className="animate-spin" /> Working on it…</p>
                ) : t.status === 'succeeded' ? (
                  <Markdown>{t.outputs?.result || 'Done.'}</Markdown>
                ) : (
                  <p className="text-sm text-primary"><span className="font-semibold">Failed: </span>{t.error_msg || 'the run didn’t finish'}</p>
                )}
                {(t.outputs?.action_outcomes ?? []).length > 0 && (
                  <ul className="mt-3 space-y-1 border-t border-hairline pt-2.5">
                    {t.outputs!.action_outcomes!.map((o, i) => (
                      <li key={i} className="flex flex-wrap items-center gap-2 text-xs">
                        <Pill>{OUTCOME_COPY[o.status] ?? o.status}</Pill>
                        <span className="text-primary">{toolLabel(o.tool)}</span>
                        {o.status === 'waiting_for_approval' && <Link href="/workflows?tab=approvals" className="font-semibold underline">Review</Link>}
                        {o.tool === 'breno:artifact_publish' && o.status === 'executed' && <Link href="/artifacts" className="font-semibold underline">Open artifacts</Link>}
                        {o.reason && <span className="text-secondary">— {o.reason}</span>}
                      </li>
                    ))}
                  </ul>
                )}
                <p className="mt-2 text-[11px] text-secondary">{new Date(t.created_at).toLocaleString()}{t.duration_ms ? ` · ${(t.duration_ms / 1000).toFixed(1)}s` : ''}</p>
              </Card>
            </div>
          ))}
          <div ref={end} />
        </div>
      )}

      <div className="sticky bottom-0 mt-6 bg-canvas pb-4 pt-2">
        {error && <Notice kind="error" className="mb-2">{error}</Notice>}
        <div className="flex items-end gap-2 rounded-[16px] border border-hairline bg-surface p-2 shadow-card">
          <textarea
            value={goal}
            onChange={(e) => setGoal(e.target.value)}
            onKeyDown={(e) => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); send(); } }}
            rows={2}
            maxLength={4000}
            disabled={agent.status !== 'active'}
            placeholder={agent.status === 'active' ? `Message ${agent.name}…` : 'This agent is paused'}
            aria-label="Message"
            className="max-h-40 min-h-[44px] flex-1 resize-none bg-transparent px-2 py-1.5 text-sm text-primary outline-none placeholder:text-muted"
          />
          <button type="button" onClick={send} disabled={busy || !goal.trim() || agent.status !== 'active'} aria-label="Send"
            className="flex h-9 w-9 items-center justify-center rounded-full bg-action-primary text-action-primary-text disabled:opacity-40">
            {busy ? <Loader2 size={15} className="animate-spin" /> : <ArrowUp size={16} />}
          </button>
        </div>
      </div>
    </div>
  );
}

function AgentSettings({ agent, onSaved }: { agent: AgentDefinition; onSaved: (a: AgentDefinition) => void }) {
  const v = agent.version;
  const [name, setName] = useState(agent.name);
  const [avatar, setAvatar] = useState(agent.avatar || '');
  const [instructions, setInstructions] = useState(v?.instructions || '');
  const [preset, setPreset] = useState(presetOf(v));
  const [visibility, setVisibility] = useState(agent.visibility);
  const [tools, setTools] = useState<string[]>(v?.tool_grants || []);
  const [skillIDs, setSkillIDs] = useState<string[]>(v?.skill_ids || []);
  const [catalog, setCatalog] = useState<Catalog | null>(null);
  const [skills, setSkills] = useState<WorkspaceSkill[]>([]);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    fetch('/api/agents/definitions/catalog').then((r) => r.json()).then((d) => setCatalog(d.data)).catch(() => {});
    fetch('/api/skills').then((r) => r.json()).then((d) => setSkills(((d.data?.skills || d.data || []) as WorkspaceSkill[]).filter((s) => s.approved_version))).catch(() => {});
  }, []);

  const toggle = (list: string[], set: (v: string[]) => void, key: string) =>
    set(list.includes(key) ? list.filter((x) => x !== key) : [...list, key]);

  const save = async () => {
    setSaving(true);
    setError('');
    const res = await fetch(`/api/agents/definitions/${agent.id}`, {
      method: 'PUT',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({
        name, avatar, visibility, runtime: agent.runtime, instructions, preset,
        tool_grants: preset === 'observe' ? [] : tools, skill_ids: skillIDs,
        approver_roles: v?.approver_roles?.length ? v.approver_roles : ['owner', 'admin'],
        approval_ttl_minutes: v?.approval_ttl_minutes || 1440,
      }),
    });
    const d = await res.json();
    setSaving(false);
    if (!res.ok) return setError(d.error?.message || 'Could not save');
    onSaved(d.data);
  };

  return (
    <div className="space-y-4">
      <Card className="space-y-4 p-5">
        <div className="grid grid-cols-[72px_1fr] gap-3">
          <Field label="Avatar"><input value={avatar} onChange={(e) => setAvatar(e.target.value)} maxLength={16} className={cn(inputClass, 'text-center text-lg')} /></Field>
          <Field label="Name"><input value={name} onChange={(e) => setName(e.target.value)} maxLength={80} className={inputClass} /></Field>
        </div>
        <Field label="Instructions" hint="Saving creates a new version; runs already in progress keep the version they started with.">
          <textarea value={instructions} onChange={(e) => setInstructions(e.target.value)} rows={8} maxLength={8000} className={cn(inputClass, 'resize-y')} />
        </Field>
        <Field label="Approval">
          <div className="space-y-2">
            {PRESETS.map((p) => (
              <label key={p.key} className={cn('flex cursor-pointer items-start gap-3 rounded-[12px] border p-3', preset === p.key ? 'border-action-primary' : 'border-hairline')}>
                <input type="radio" checked={preset === p.key} onChange={() => setPreset(p.key)} className="mt-1" />
                <span><span className="block text-[12px] font-semibold text-primary">{p.label}</span><span className="block text-xs text-secondary">{p.detail}</span></span>
              </label>
            ))}
          </div>
        </Field>
        <Field label="Who can see it">
          <div className="flex gap-2">
            {(['private', 'workspace'] as const).map((x) => (
              <button key={x} type="button" onClick={() => setVisibility(x)} aria-pressed={visibility === x}
                className={cn('h-8 rounded-full px-3.5 text-xs font-medium', visibility === x ? 'bg-primary text-canvas' : 'bg-surface-subtle text-primary')}>
                {x === 'private' ? 'Just me' : 'Everyone in the workspace'}
              </button>
            ))}
          </div>
        </Field>
      </Card>

      {preset !== 'observe' && (
        <Card className="p-5">
          <p className="text-sm font-semibold text-primary">Tools it may propose</p>
          <p className="mt-0.5 text-xs text-secondary">Connected apps and MCP tools appear here. Policy still decides each action.</p>
          <div className="mt-3 flex flex-wrap gap-2">
            {(catalog?.tools ?? []).map((t) => (
              <button key={t.key} type="button" onClick={() => toggle(tools, setTools, t.key)} aria-pressed={tools.includes(t.key)}
                className={cn('rounded-full border px-3 py-1 text-xs', tools.includes(t.key) ? 'border-action-primary bg-surface-subtle font-semibold text-primary' : 'border-hairline text-secondary')}>
                {toolLabel(t.key)} <span className="text-muted">· {t.risk}</span>
              </button>
            ))}
          </div>
        </Card>
      )}

      <Card className="p-5">
        <p className="text-sm font-semibold text-primary">Skills</p>
        <p className="mt-0.5 text-xs text-secondary">Approved skills from the <Link href="/skills" className="underline">skill library</Link> this agent follows.</p>
        <div className="mt-3 flex flex-wrap gap-2">
          {skills.length === 0 && <p className="text-xs text-secondary">No approved skills yet.</p>}
          {skills.map((s) => (
            <button key={s.id} type="button" onClick={() => toggle(skillIDs, setSkillIDs, s.id)} aria-pressed={skillIDs.includes(s.id)}
              className={cn('rounded-full border px-3 py-1 text-xs', skillIDs.includes(s.id) ? 'border-action-primary bg-surface-subtle font-semibold text-primary' : 'border-hairline text-secondary')}>
              {s.name}
            </button>
          ))}
        </div>
      </Card>

      {error && <Notice kind="error">{error}</Notice>}
      <div className="flex justify-end"><Button onClick={save} loading={saving}>Save changes</Button></div>
    </div>
  );
}

export default function AgentPage() {
  return (
    <DashboardLayout title="Agent" bare>
      <Suspense fallback={<PageContainer width="narrow"><SkeletonRows rows={3} /></PageContainer>}>
        <AgentDetail />
      </Suspense>
    </DashboardLayout>
  );
}
