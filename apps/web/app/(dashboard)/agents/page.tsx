'use client';

import Link from 'next/link';
import React, { useEffect, useMemo, useState } from 'react';
import { Bot, Lock, Plus } from 'lucide-react';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { Card, EmptyCard, LinkButton, PageContainer, PageHeader, Pill, SkeletonRows } from '@/components/page/primitives';
import { AgentDefinition, AgentTask, avatarFor, presetLabel } from '@/lib/agents';
import { getStoredUser, isWorkspaceAdmin } from '@/lib/auth';

function StatCard({ label, value, caption, art }: { label: string; value: number | string; caption: string; art: string }) {
  return (
    <Card className="relative h-[118px] overflow-hidden bg-surface-subtle">
      <div className="relative z-10 p-4">
        <p className="text-[12px] font-medium text-primary">{label}</p>
        <p className="mt-1.5 text-2xl font-semibold text-primary">{value}</p>
        <p className="mt-2 text-xs text-secondary">{caption}</p>
      </div>
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img src={art} alt="" aria-hidden className="pointer-events-none absolute -right-3 top-1/2 h-[118px] w-[150px] -translate-y-1/2 object-contain" />
    </Card>
  );
}

export default function AgentsPage() {
  const [defs, setDefs] = useState<AgentDefinition[] | null>(null);
  const [tasks, setTasks] = useState<AgentTask[]>([]);
  const [error, setError] = useState('');
  const [canManage, setCanManage] = useState(false);

  useEffect(() => {
    setCanManage(isWorkspaceAdmin(getStoredUser()));
    Promise.all([
      fetch('/api/agents/definitions').then((r) => r.json()),
      fetch('/api/agents/tasks').then((r) => r.json()).catch(() => ({})),
    ])
      .then(([d, t]) => {
        if (d?.success === false) throw new Error(d.error?.message || 'Could not load agents');
        setDefs(Array.isArray(d.data) ? d.data : []);
        setTasks(Array.isArray(t?.data) ? t.data : []);
      })
      .catch((e) => {
        setError(e.message);
        setDefs([]);
      });
  }, []);

  const governed = useMemo(() => tasks.filter((t) => t.agent_definition_id), [tasks]);
  const running = governed.filter((t) => t.status === 'running' || t.status === 'pending').length;
  const active = (defs ?? []).filter((d) => d.status !== 'archived');
  const lastRun = useMemo(() => {
    const m: Record<string, string> = {};
    for (const t of governed) if (t.agent_definition_id && !m[t.agent_definition_id]) m[t.agent_definition_id] = t.created_at;
    return m;
  }, [governed]);

  return (
    <DashboardLayout title="Agents" bare>
      <PageContainer width="narrow">
        <PageHeader
          title="Agents"
          description={defs === null ? 'Loading…' : `${active.length} agent${active.length === 1 ? '' : 's'} available to you`}
          actions={canManage ? <LinkButton href="/agents/new" icon={<Plus size={15} />}>New agent</LinkButton> : undefined}
        />

        <div className="mb-4 grid grid-cols-1 gap-3 sm:grid-cols-3">
          <StatCard label="Total agents" value={active.length} caption="Available to you" art="/illustrations/agents-total.svg" />
          <StatCard label="Running" value={running} caption="Live right now" art="/illustrations/agents-running.svg" />
          <StatCard label="Messages" value={governed.length} caption="All time" art="/illustrations/agents-messages.svg" />
        </div>

        {error && <p className="mb-3 text-sm text-primary"><span className="font-semibold">Error: </span>{error}</p>}

        {defs === null ? (
          <SkeletonRows rows={2} />
        ) : active.length === 0 ? (
          <EmptyCard
            className="min-h-[340px]"
            icon={<Bot size={18} />}
            title="No agents yet"
            description="Deploy your first AI employee in under a minute. Name it, tell it what you need, and start chatting."
            actions={
              canManage ? (
                <LinkButton href="/agents/new" icon={<Plus size={15} />}>Create your first agent</LinkButton>
              ) : (
                <p className="text-xs text-secondary">Ask a workspace owner or admin to create one.</p>
              )
            }
          />
        ) : (
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-2">
            {active.map((a) => (
              <Link key={a.id} href={`/agents/${a.id}`} className="group">
                <Card className="h-full p-4 transition group-hover:border-hairline-strong group-hover:shadow-card-hover">
                  <div className="flex items-start gap-3">
                    <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-[12px] border border-hairline bg-surface-subtle text-xl">
                      {avatarFor(a)}
                    </span>
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        <p className="truncate text-sm font-semibold text-primary">{a.name}</p>
                        {a.visibility === 'private' && <Lock size={12} className="shrink-0 text-secondary" aria-label="Private" />}
                      </div>
                      <p className="mt-0.5 line-clamp-2 text-xs text-secondary">{a.description || a.version?.instructions || 'No instructions yet.'}</p>
                    </div>
                  </div>
                  <div className="mt-3 flex flex-wrap items-center gap-1.5">
                    <Pill>{a.status === 'active' ? 'Active' : 'Paused'}</Pill>
                    <Pill>{presetLabel(a.version)}</Pill>
                    <span className="ml-auto text-[11px] text-secondary">
                      {lastRun[a.id] ? `Last run ${new Date(lastRun[a.id]).toLocaleDateString()}` : 'No runs yet'}
                    </span>
                  </div>
                </Card>
              </Link>
            ))}
          </div>
        )}
      </PageContainer>
    </DashboardLayout>
  );
}
