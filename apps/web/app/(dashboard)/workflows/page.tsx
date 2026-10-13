'use client';

import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import React, { Suspense, useCallback, useEffect, useMemo, useState } from 'react';
import { ArrowDown, Bot, Check, Pause, Play, Plus, ShieldCheck, Trash2, Zap } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import {
  Button, Card, EmptyCard, Field, HelpButton, LinkButton, Modal, Notice, PageContainer, PageHeader, Pill, Select, SkeletonRows, Toggle, UnderlineTabs, inputClass,
} from '@/components/page/primitives';
import { HowItWorksModal, MockFlow, MockLine, MockPill, MockWindow, useHowItWorks } from '@/components/page/how-it-works';
import { ApprovalsPanel } from '@/components/workflows/approvals';
import { AgentDefinition, avatarFor } from '@/lib/agents';
import { cn } from '@/lib/utils';

interface Step {
  node_id: string;
  agent_name: string;
  goal: string;
  depends_on: string[];
}
interface Workflow {
  id: string;
  name: string;
  description: string;
  created_at: string;
  version_id?: string;
  definition?: { steps: Step[] };
}
interface Run {
  id: string;
  workflow_version_id: string;
  status: string;
  created_at: string;
}

const RUN_LABEL: Record<string, string> = { succeeded: '✓ Succeeded', failed: '! Failed', running: '… Running', pending: '… Pending', suspended: '‖ Waiting for approval', cancelled: '– Cancelled', retrying: '… Retrying' };

const STEPS_HOW = [
  {
    title: 'Describe it in plain words',
    body: 'Tell your agent what you want done, the way you would brief a colleague: “every Friday, gather the week’s numbers and post a summary to Slack.” You lay it out as steps and see the plan as a simple diagram before anything runs.',
    art: (
      <div className="w-[300px] space-y-1.5">
        {['Gather this week’s numbers', 'Write the summary', 'Post it to #team'].map((s, i) => (
          <React.Fragment key={s}>
            <MockWindow label={`Step ${i + 1}`} className="w-full"><p className="text-[11px] text-primary">{s}</p></MockWindow>
            {i < 2 && <ArrowDown size={12} className="mx-auto text-secondary" />}
          </React.Fragment>
        ))}
      </div>
    ),
  },
  {
    title: 'It runs on an agent’s behalf',
    body: 'Every step is done by one of your agents, with its instructions, skills and tools. Run it whenever you need it, and keep every result in one place.',
    art: (
      <MockWindow label="Weekly summary" className="w-[300px]">
        <div className="flex items-center gap-2 text-[11px] text-primary"><Bot size={12} /> Ops agent</div>
        <div className="mt-2 space-y-1.5"><MockLine /><MockLine w="w-3/4" /></div>
        <div className="mt-2.5"><MockPill dark><Play size={9} /> Run</MockPill></div>
      </MockWindow>
    ),
  },
  {
    title: 'You stay in control',
    body: 'Before anything sensitive, the workflow pauses and asks you first. When it finishes, the result is delivered where you want it, and every run is saved so you can look back at what happened.',
    art: (
      <MockFlow
        left={
          <MockWindow label="Approval needed">
            <p className="text-[10px] font-semibold text-intelligence-accent">‖ Workflow paused</p>
            <p className="mt-1 text-[11.5px] font-semibold text-primary">Send the weekly summary?</p>
            <div className="mt-2 rounded-[6px] border border-hairline p-2 text-[10px] text-primary">This week’s report is ready.</div>
            <div className="mt-2 flex gap-1.5"><MockPill dark><Check size={9} /> Approve</MockPill><MockPill>Decline</MockPill></div>
          </MockWindow>
        }
        right={
          <MockWindow label="After your approval">
            <p className="text-[11px] font-semibold text-primary">Weekly summary</p>
            <p className="mt-1 text-[10px] text-primary">✓ Delivered</p>
            <p className="mt-2 border-t border-hairline pt-1.5 text-[9px] text-secondary">Saved in run history</p>
          </MockWindow>
        }
      />
    ),
  },
];

function agentOf(w: Workflow): string | null {
  const s = w.definition?.steps?.find((x) => x.agent_name.startsWith('agent:'));
  return s ? s.agent_name.slice(6) : null;
}

function NewWorkflowModal({ open, onClose, agents, onCreated }: { open: boolean; onClose: () => void; agents: AgentDefinition[]; onCreated: (msg: string) => void }) {
  const [name, setName] = useState('');
  const [description, setDescription] = useState('');
  const [agent, setAgent] = useState('');
  const [steps, setSteps] = useState<{ goal: string; approve: boolean }[]>([{ goal: '', approve: false }]);
  const [runNow, setRunNow] = useState(true);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (open) {
      setName(''); setDescription(''); setSteps([{ goal: '', approve: false }]); setError('');
      setAgent(agents.find((a) => a.status === 'active')?.id ?? '');
    }
  }, [open, agents]);

  const create = async () => {
    setBusy(true);
    setError('');
    const nodes: Step[] = [];
    steps.forEach((s, i) => {
      const prev = nodes.length ? [nodes[nodes.length - 1].node_id] : [];
      if (s.approve) nodes.push({ node_id: `approve${i + 1}`, agent_name: 'HumanApproval', goal: `Approve before: ${s.goal}`, depends_on: prev });
      nodes.push({ node_id: `step${i + 1}`, agent_name: `agent:${agent}`, goal: s.goal.trim(), depends_on: nodes.length ? [nodes[nodes.length - 1].node_id] : [] });
    });
    try {
      const res = await fetch('/api/agents/workflows', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name: name.trim(), description: description.trim(), steps: nodes }) });
      const d = await res.json();
      if (!res.ok || !d.data?.version_id) throw new Error(d.error?.message || 'Could not create the workflow');
      if (runNow) {
        await fetch(`/api/agents/workflows/versions/${d.data.version_id}/run`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ context: {} }) });
      }
      onCreated(runNow ? `Created and started “${name.trim()}”.` : `Created “${name.trim()}”.`);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const valid = name.trim() && agent && steps.every((s) => s.goal.trim());

  return (
    <Modal open={open} onClose={onClose} title="New workflow" description="Repeatable work your agent runs the same way, every time." width="max-w-[640px]"
      footer={
        <div className="flex w-full items-center gap-3">
          <label className="flex items-center gap-2 text-xs text-secondary">Run it now <Toggle checked={runNow} onChange={setRunNow} label="Run now" /></label>
          <span className="flex-1" />
          <Button variant="ghost" onClick={onClose}>Cancel</Button>
          <Button onClick={create} loading={busy} disabled={!valid}>Create workflow</Button>
        </div>
      }>
      <div className="space-y-4">
        {error && <Notice kind="error">{error}</Notice>}
        <Field label="Name"><input value={name} onChange={(e) => setName(e.target.value)} maxLength={120} placeholder="e.g. Weekly numbers to Slack" className={inputClass} /></Field>
        <Field label="Describe it in plain words" hint="What it’s for and when you use it.">
          <textarea value={description} onChange={(e) => setDescription(e.target.value)} rows={2} className={inputClass} />
        </Field>
        <Field label="Agent">
          <Select ariaLabel="Agent" value={agent} onChange={setAgent} options={agents.map((a) => ({ value: a.id, label: `${avatarFor(a)} ${a.name}${a.status !== 'active' ? ' (paused)' : ''}` }))} />
        </Field>
        <div>
          <p className="mb-2 text-[12px] font-semibold text-primary">Plan</p>
          <div className="space-y-1.5">
            {steps.map((s, i) => (
              <React.Fragment key={i}>
                {s.approve && (
                  <div className="flex items-center gap-2 rounded-[10px] border border-dashed border-hairline-strong px-3 py-2 text-xs text-primary"><ShieldCheck size={13} /> Pause and ask for approval</div>
                )}
                <div className="rounded-[12px] border border-hairline p-3">
                  <div className="flex items-center gap-2">
                    <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-surface-subtle text-[11px] font-semibold">{i + 1}</span>
                    <input value={s.goal} onChange={(e) => setSteps(steps.map((x, j) => (j === i ? { ...x, goal: e.target.value } : x)))} placeholder="What should happen in this step?"
                      aria-label={`Step ${i + 1}`} className={cn(inputClass, 'h-9 flex-1')} />
                    <Button size="sm" variant="ghost" aria-label="Remove step" icon={<Trash2 size={13} />} disabled={steps.length === 1} onClick={() => setSteps(steps.filter((_, j) => j !== i))} />
                  </div>
                  <label className="mt-2 flex items-center gap-2 pl-8 text-xs text-secondary">
                    <Toggle checked={s.approve} onChange={(v) => setSteps(steps.map((x, j) => (j === i ? { ...x, approve: v } : x)))} label="Approval before this step" /> Ask me before this step
                  </label>
                </div>
                {i < steps.length - 1 && <ArrowDown size={13} className="mx-auto text-secondary" />}
              </React.Fragment>
            ))}
          </div>
          <Button size="sm" variant="secondary" className="mt-2" icon={<Plus size={13} />} onClick={() => setSteps([...steps, { goal: '', approve: false }])} disabled={steps.length >= 12}>Add step</Button>
        </div>
      </div>
    </Modal>
  );
}

function WorkflowsInner() {
  const how = useHowItWorks('workflows');
  const params = useSearchParams();
  const [tab, setTab] = useState<'workflows' | 'approvals'>(params?.get('tab') === 'approvals' ? 'approvals' : 'workflows');
  const [agents, setAgents] = useState<AgentDefinition[] | null>(null);
  const [workflows, setWorkflows] = useState<Workflow[] | null>(null);
  const [runs, setRuns] = useState<Run[]>([]);
  const [agentFilter, setAgentFilter] = useState('');
  const [creating, setCreating] = useState(false);
  const [msg, setMsg] = useState<{ kind: 'success' | 'error'; text: string } | null>(null);

  const load = useCallback(() => {
    fetch('/api/agents/definitions').then((r) => r.json()).then((d) => setAgents(d.data ?? [])).catch(() => setAgents([]));
    fetch('/api/agents/workflows').then((r) => r.json()).then((d) => setWorkflows(d.data ?? [])).catch(() => setWorkflows([]));
    fetch('/api/agents/workflows/runs').then((r) => r.json()).then((d) => setRuns(d.data ?? [])).catch(() => {});
  }, []);
  useEffect(load, [load]);

  const run = async (w: Workflow) => {
    if (!w.version_id) return;
    const res = await fetch(`/api/agents/workflows/versions/${w.version_id}/run`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ context: {} }) });
    const d = await res.json().catch(() => ({}));
    setMsg(res.ok ? { kind: 'success', text: `Started “${w.name}”.` } : { kind: 'error', text: d.error?.message || 'Could not start it' });
    load();
  };

  const activeAgents = (agents ?? []).filter((a) => a.status !== 'archived');
  const shown = useMemo(() => (workflows ?? []).filter((w) => !agentFilter || agentOf(w) === agentFilter), [workflows, agentFilter]);
  const runsFor = (w: Workflow) => runs.filter((r) => r.workflow_version_id === w.version_id);

  return (
    <PageContainer width="default">
      <PageHeader
        title="Workflows"
        description="Create repeatable work, run it when you need it, and keep the result in one place."
        actions={<><Button icon={<Plus size={15} />} onClick={() => setCreating(true)} disabled={!activeAgents.length}>New workflow</Button><HelpButton onClick={how.show} /></>}
      />
      <UnderlineTabs
        className="mb-4"
        value={tab}
        onChange={setTab}
        items={[{ value: 'workflows', label: 'Workflows' }, { value: 'approvals', label: 'Approvals' }]}
        trailing={tab === 'workflows' && (
          <Select className="w-44" ariaLabel="Agent" value={agentFilter} onChange={setAgentFilter}
            options={[{ value: '', label: 'All agents' }, ...activeAgents.map((a) => ({ value: a.id, label: a.name }))]} />
        )}
      />
      {msg && <Notice kind={msg.kind} className="mb-4">{msg.text}</Notice>}

      {tab === 'approvals' ? <ApprovalsPanel /> : agents === null || workflows === null ? <SkeletonRows rows={3} /> : activeAgents.length === 0 ? (
        <EmptyCard className="min-h-[260px]" icon={<Bot size={17} />} large title="No agents yet"
          description="Workflows run on an agent’s behalf. Create an agent first, then come back here to add your first workflow."
          actions={<LinkButton href="/agents/new" icon={<Bot size={14} />}>Create an agent</LinkButton>} />
      ) : shown.length === 0 ? (
        <EmptyCard className="min-h-[260px]" icon={<Zap size={17} />} large title="No workflows yet"
          description="Lay out work your agent repeats — a weekly report, an onboarding checklist, a hand-off — and run it with one click."
          actions={<Button icon={<Plus size={14} />} onClick={() => setCreating(true)}>New workflow</Button>} />
      ) : (
        <div className="space-y-3">
          {shown.map((w) => {
            const agent = (agents ?? []).find((a) => a.id === agentOf(w));
            const wr = runsFor(w);
            const steps = w.definition?.steps ?? [];
            return (
              <Card key={w.id} className="p-4">
                <div className="flex flex-wrap items-start gap-3">
                  <span className="flex h-10 w-10 items-center justify-center rounded-[10px] bg-surface-subtle text-lg">{agent ? avatarFor(agent) : <Zap size={16} />}</span>
                  <div className="min-w-0 flex-1">
                    <p className="text-sm font-semibold text-primary">{w.name}</p>
                    <p className="text-xs text-secondary">{w.description || `${steps.length} step${steps.length === 1 ? '' : 's'}`}{agent ? ` · ${agent.name}` : ''}</p>
                    <div className="mt-2 flex flex-wrap items-center gap-1">
                      {steps.map((s, i) => (
                        <React.Fragment key={s.node_id}>
                          <Pill>{s.agent_name === 'HumanApproval' ? <><Pause size={9} /> Approval</> : s.goal.slice(0, 40)}</Pill>
                          {i < steps.length - 1 && <span className="text-xs text-secondary">→</span>}
                        </React.Fragment>
                      ))}
                    </div>
                  </div>
                  <Button size="sm" icon={<Play size={12} />} onClick={() => run(w)} disabled={!w.version_id}>Run</Button>
                </div>
                {wr.length > 0 && (
                  <div className="mt-3 space-y-1 border-t border-hairline pt-3">
                    {wr.slice(0, 3).map((r) => (
                      <Link key={r.id} href={`/workflows/${r.id}`} className="flex items-center justify-between rounded-[8px] px-2 py-1 text-xs hover:bg-surface-subtle">
                        <span className="text-primary">{RUN_LABEL[r.status] ?? r.status}</span>
                        <span className="text-secondary">{new Date(r.created_at).toLocaleString()} ›</span>
                      </Link>
                    ))}
                  </div>
                )}
              </Card>
            );
          })}
        </div>
      )}
      <NewWorkflowModal open={creating} onClose={() => setCreating(false)} agents={activeAgents} onCreated={(text) => { setCreating(false); setMsg({ kind: 'success', text }); load(); }} />
      <HowItWorksModal open={how.open} onClose={how.close} title="How workflows work" subtitle="Repeatable work your agent runs the same way, every time." steps={STEPS_HOW} />
    </PageContainer>
  );
}

export default function WorkflowsPage() {
  return (
    <DashboardLayout title="Workflows" bare>
      <Suspense fallback={<PageContainer><SkeletonRows rows={3} /></PageContainer>}>
        <WorkflowsInner />
      </Suspense>
    </DashboardLayout>
  );
}
