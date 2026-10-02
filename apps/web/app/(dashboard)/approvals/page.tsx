'use client';

import React, { Suspense, useCallback, useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'next/navigation';
import { DashboardLayout } from '@/components/layout/dashboard-layout';
import { AlertCircle, Bot, Check, CheckCircle2, Clock, GitBranch, Loader2, Play, RefreshCw, ShieldCheck, User, X } from 'lucide-react';
import { getStoredUser } from '@/lib/auth';

type Risk = 'low' | 'medium' | 'high' | 'critical';

interface Approval {
  id: string;
  subject_type: 'action' | 'workflow_step';
  subject_id: string;
  title: string;
  risk: Risk;
  requested_by?: string;
  requested_by_kind: 'user' | 'agent' | 'workflow';
  agent_definition_id?: string;
  agent_version?: number;
  reason: string;
  payload: unknown;
  evidence: unknown;
  approver_roles: string[];
  requester_may_approve: boolean;
  status: 'pending' | 'approved' | 'rejected' | 'expired' | 'cancelled';
  expires_at: string;
  decided_by?: string;
  decided_at?: string;
  decision_note: string;
  created_at: string;
  expired: boolean;
  can_decide: boolean;
}

interface ActionItem {
  id: string;
  actor_id: string;
  connector_key: string;
  action_name: string;
  payload: Record<string, unknown>;
  status: 'pending' | 'requires_approval' | 'approved' | 'executed' | 'denied' | 'expired';
  risk?: Risk;
  requested_by_kind: 'user' | 'agent';
  approval_id?: string;
  reason?: string;
  created_at: string;
  executed_at?: string;
}

interface Envelope<T> {
  success: boolean;
  data?: T;
  error?: { code?: string; message?: string };
}

type Tab = 'waiting' | 'decided' | 'actions';

// Risk level is conveyed by the "{risk} risk" label text alone now — no
// per-level color-coding.
const riskStyles: Record<Risk, string> = {
  low: 'border-hairline text-secondary',
  medium: 'border-hairline text-secondary',
  high: 'border-hairline-strong text-primary',
  critical: 'border-hairline-strong bg-surface-subtle text-primary',
};

function RiskPill({ risk }: { risk?: Risk }) {
  if (!risk) return null;
  return (
    <span className={`px-2 py-0.5 rounded-full border text-[10px] font-bold uppercase tracking-wide ${riskStyles[risk]}`}>
      {risk} risk
    </span>
  );
}

function relative(iso: string): string {
  const diff = new Date(iso).getTime() - Date.now();
  const abs = Math.abs(diff);
  const mins = Math.round(abs / 60000);
  const text = mins < 60 ? `${mins}m` : mins < 60 * 48 ? `${Math.round(mins / 60)}h` : `${Math.round(mins / 1440)}d`;
  return diff >= 0 ? `in ${text}` : `${text} ago`;
}

function titleCase(s: string): string {
  return s.replace(/_/g, ' ').replace(/^\w/, (c) => c.toUpperCase());
}

function display(v: unknown): string {
  if (v === null || v === undefined) return '—';
  if (typeof v === 'string') return v;
  if (typeof v === 'number' || typeof v === 'boolean') return String(v);
  return JSON.stringify(v, null, 2);
}

// The exact payload that will run, one field per line.
function PayloadFields({ payload }: { payload: unknown }) {
  if (!payload || typeof payload !== 'object' || Array.isArray(payload)) {
    return <pre className="text-xs whitespace-pre-wrap">{display(payload)}</pre>;
  }
  const entries = Object.entries(payload as Record<string, unknown>);
  if (entries.length === 0) return <p className="text-xs text-secondary">No details.</p>;
  return (
    <dl className="space-y-2">
      {entries.map(([k, v]) => (
        <div key={k}>
          <dt className="text-[11px] font-semibold uppercase tracking-wide text-secondary">{titleCase(k)}</dt>
          <dd className="text-sm text-primary whitespace-pre-wrap break-words">{display(v)}</dd>
        </div>
      ))}
    </dl>
  );
}

function Requester({ a }: { a: Approval }) {
  const me = getStoredUser()?.id;
  if (a.requested_by_kind === 'agent') {
    return (
      <span className="inline-flex items-center gap-1">
        <Bot size={12} /> Agent{a.agent_version ? ` · v${a.agent_version}` : ''}
        {a.requested_by === me ? ' · you launched it' : ''}
      </span>
    );
  }
  if (a.requested_by_kind === 'workflow') {
    return (
      <span className="inline-flex items-center gap-1">
        <GitBranch size={12} /> Workflow
      </span>
    );
  }
  return (
    <span className="inline-flex items-center gap-1">
      <User size={12} /> {a.requested_by === me ? 'You' : 'A teammate'}
    </span>
  );
}

function whoCanDecide(a: Approval): string {
  const roles = a.approver_roles.map((r) => `${r}s`).join(' or ');
  if (a.requester_may_approve && roles) return `The requester or workspace ${roles}`;
  if (a.requester_may_approve) return 'The person who requested it';
  return `Workspace ${roles}`;
}

function ApprovalCard({ a, onDecided }: { a: Approval; onDecided: (msg: string, ok: boolean) => void }) {
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState<'approve' | 'reject' | null>(null);
  const decided = a.status !== 'pending';

  const decide = async (kind: 'approve' | 'reject') => {
    setBusy(kind);
    try {
      const res = await fetch(`/api/approvals/${a.id}/${kind}`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ note }),
      });
      const json: Envelope<{ approval: Approval; subject_error?: string }> = await res.json();
      if (!res.ok || !json.success) {
        onDecided(json.error?.message || 'That decision did not go through.', false);
      } else if (json.data?.subject_error) {
        onDecided(`${kind === 'approve' ? 'Approved' : 'Rejected'}, but: ${json.data.subject_error}`, false);
      } else {
        onDecided(kind === 'approve' ? `Approved: ${a.title}` : `Rejected: ${a.title}`, true);
      }
    } catch {
      onDecided('Could not reach Breno.', false);
    } finally {
      setBusy(null);
    }
  };

  return (
    <article className="p-5 bg-surface border border-hairline rounded-2xl space-y-4">
      <header className="flex items-start justify-between gap-3 flex-wrap">
        <div className="space-y-1">
          <h3 className="text-sm font-bold text-primary">{a.title}</h3>
          <div className="flex items-center gap-3 text-xs text-secondary flex-wrap">
            <Requester a={a} />
            <span>{relative(a.created_at)}</span>
            {!decided && (
              <span className="inline-flex items-center gap-1">
                <Clock size={12} /> expires {relative(a.expires_at)}
              </span>
            )}
          </div>
        </div>
        <RiskPill risk={a.risk} />
      </header>

      {a.reason && <p className="text-sm text-secondary">{a.reason}</p>}

      <section className="p-4 rounded-xl bg-surface-subtle border border-hairline">
        <h4 className="text-[11px] font-bold uppercase tracking-wider text-secondary mb-3">
          {a.subject_type === 'workflow_step' ? 'What the workflow will continue with' : 'Exactly what will be sent'}
        </h4>
        <PayloadFields payload={a.payload} />
      </section>

      {Array.isArray(a.evidence) && a.evidence.length > 0 && (
        <details className="text-xs text-secondary">
          <summary className="cursor-pointer font-semibold text-brand-emerald dark:text-brand-mint">
            Why this was proposed · {a.evidence.length} item{a.evidence.length === 1 ? '' : 's'}
          </summary>
          <pre className="mt-2 whitespace-pre-wrap">{JSON.stringify(a.evidence, null, 2)}</pre>
        </details>
      )}

      {decided ? (
        <p className="text-xs text-secondary">
          {titleCase(a.status)}
          {a.decided_at ? ` ${relative(a.decided_at)}` : ''}
          {a.decision_note ? ` — “${a.decision_note}”` : ''}
        </p>
      ) : a.can_decide ? (
        <div className="space-y-3">
          <input
            value={note}
            onChange={(e) => setNote(e.target.value)}
            maxLength={2000}
            placeholder="Add a note (optional)"
            className="w-full px-3 py-2 text-sm rounded-xl border border-hairline bg-surface focus:outline-none focus:ring-2 focus:ring-brand-emerald/40"
          />
          <div className="flex gap-2">
            <button
              onClick={() => decide('approve')}
              disabled={busy !== null}
              className="px-4 py-2 bg-brand-emerald hover:bg-brand-emerald-hover text-white rounded-xl text-xs font-semibold flex items-center gap-1.5 disabled:opacity-50"
            >
              {busy === 'approve' ? <Loader2 size={12} className="animate-spin" /> : <Check size={12} />}
              {a.subject_type === 'action' ? 'Approve & send' : 'Approve'}
            </button>
            <button
              onClick={() => decide('reject')}
              disabled={busy !== null}
              className="px-4 py-2 rounded-xl border border-hairline text-xs font-semibold text-secondary flex items-center gap-1.5 disabled:opacity-50"
            >
              {busy === 'reject' ? <Loader2 size={12} className="animate-spin" /> : <X size={12} />}
              Reject
            </button>
          </div>
        </div>
      ) : (
        <p className="text-xs text-secondary">{whoCanDecide(a)} can decide this.</p>
      )}
    </article>
  );
}

const connectorLabels: Record<string, string> = {
  slack: 'Slack',
  gmail: 'Gmail',
  email: 'Email',
  calendar: 'Google Calendar',
  github: 'GitHub',
  jira: 'Jira',
  whatsapp: 'WhatsApp',
};

function actionTitle(a: ActionItem): string {
  const verb = a.action_name.replace(`${a.connector_key}_`, '').replace(/_/g, ' ');
  return `${connectorLabels[a.connector_key] || a.connector_key} · ${verb}`;
}

function YourActions({ onMessage }: { onMessage: (msg: string, ok: boolean) => void }) {
  const [items, setItems] = useState<ActionItem[]>([]);
  const [tools, setTools] = useState<{ key: string; risk: Risk }[]>([]);
  const [loading, setLoading] = useState(true);
  const [running, setRunning] = useState<string | null>(null);
  const [tool, setTool] = useState('slack:slack_post');
  const [prompt, setPrompt] = useState('');
  const [drafting, setDrafting] = useState(false);
  const me = getStoredUser()?.id;

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [a, c] = await Promise.all([fetch('/api/actions'), fetch('/api/agents/definitions/catalog')]);
      const aj: Envelope<ActionItem[]> = await a.json();
      const cj: Envelope<{ tools: { key: string; risk: Risk }[] }> = await c.json();
      setItems(aj.data || []);
      setTools(cj.data?.tools || []);
    } catch {
      onMessage('Could not load your actions.', false);
    } finally {
      setLoading(false);
    }
  }, [onMessage]);

  useEffect(() => {
    load();
  }, [load]);

  const run = async (id: string) => {
    setRunning(id);
    try {
      const res = await fetch(`/api/actions/${id}/execute`, { method: 'POST' });
      const json: Envelope<unknown> = await res.json();
      onMessage(res.ok ? 'Sent.' : json.error?.message || 'It did not run.', res.ok);
      load();
    } finally {
      setRunning(null);
    }
  };

  const draft = async (e: React.FormEvent) => {
    e.preventDefault();
    const [connector_key, action] = tool.split(':');
    setDrafting(true);
    try {
      const res = await fetch('/api/actions/prepare', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ connector_key, action, prompt }),
      });
      const json: Envelope<unknown> = await res.json();
      if (res.ok) {
        setPrompt('');
        onMessage('Draft ready. Review it under Waiting before anything is sent.', true);
        load();
      } else {
        onMessage(json.error?.message || 'Could not draft that.', false);
      }
    } finally {
      setDrafting(false);
    }
  };

  return (
    <div className="space-y-6">
      <form onSubmit={draft} className="p-5 bg-surface border border-hairline rounded-2xl space-y-3">
        <h3 className="text-sm font-bold text-primary">Draft an action</h3>
        <p className="text-xs text-secondary">Breno drafts it from your request; nothing is sent until you approve it.</p>
        <div className="flex gap-2 flex-wrap">
          <select
            value={tool}
            onChange={(e) => setTool(e.target.value)}
            className="px-3 py-2 text-sm rounded-xl border border-hairline bg-surface"
          >
            {tools.map((t) => {
              const [c, a] = t.key.split(':');
              return (
                <option key={t.key} value={t.key}>
                  {connectorLabels[c] || c} · {a.replace(`${c}_`, '').replace(/_/g, ' ')} ({t.risk} risk)
                </option>
              );
            })}
          </select>
          <input
            value={prompt}
            onChange={(e) => setPrompt(e.target.value)}
            placeholder="e.g. Tell #team the API deadline is October 12"
            className="flex-1 min-w-[16rem] px-3 py-2 text-sm rounded-xl border border-hairline bg-surface"
          />
          <button
            type="submit"
            disabled={drafting || !prompt.trim()}
            className="px-4 py-2 bg-brand-emerald hover:bg-brand-emerald-hover text-white rounded-xl text-xs font-semibold disabled:opacity-50"
          >
            {drafting ? 'Drafting…' : 'Draft'}
          </button>
        </div>
      </form>

      {loading ? (
        <div className="py-10 flex justify-center">
          <Loader2 className="animate-spin text-brand-emerald" />
        </div>
      ) : items.length === 0 ? (
        <p className="text-sm text-secondary text-center py-10">No actions yet.</p>
      ) : (
        <ul className="divide-y divide-hairline border border-hairline rounded-2xl bg-surface">
          {items.map((a) => (
            <li key={a.id} className="p-4 flex items-center justify-between gap-3 flex-wrap">
              <div className="space-y-1">
                <div className="flex items-center gap-2 flex-wrap">
                  <span className="text-sm font-semibold text-primary">{actionTitle(a)}</span>
                  <RiskPill risk={a.risk} />
                  {a.requested_by_kind === 'agent' && (
                    <span className="text-[10px] font-semibold text-secondary inline-flex items-center gap-1">
                      <Bot size={11} /> agent
                    </span>
                  )}
                </div>
                <p className="text-xs text-secondary">
                  {titleCase(a.status === 'requires_approval' ? 'waiting for approval' : a.status)} · {relative(a.created_at)}
                </p>
              </div>
              {a.status === 'approved' && a.actor_id === me && (
                <button
                  onClick={() => run(a.id)}
                  disabled={running === a.id}
                  className="px-3 py-1.5 rounded-xl border border-brand-emerald/40 text-xs font-semibold text-brand-emerald dark:text-brand-mint flex items-center gap-1.5 disabled:opacity-50"
                >
                  {running === a.id ? <Loader2 size={12} className="animate-spin" /> : <Play size={12} />} Run
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function ApprovalsInbox() {
  const params = useSearchParams();
  const [tab, setTab] = useState<Tab>((params.get('tab') as Tab) || 'waiting');
  const [items, setItems] = useState<Approval[]>([]);
  const [loading, setLoading] = useState(true);
  const [message, setMessage] = useState<{ text: string; ok: boolean } | null>(null);

  const load = useCallback(async () => {
    if (tab === 'actions') return;
    setLoading(true);
    try {
      const res = await fetch(`/api/approvals?status=${tab === 'waiting' ? 'pending' : 'decided'}`);
      const json: Envelope<Approval[]> = await res.json();
      if (!res.ok || !json.success) throw new Error(json.error?.message);
      setItems(json.data || []);
    } catch (e) {
      setMessage({ text: (e as Error).message || 'Could not load approvals.', ok: false });
    } finally {
      setLoading(false);
    }
  }, [tab]);

  useEffect(() => {
    load();
  }, [load]);

  const onDecided = useCallback(
    (text: string, ok: boolean) => {
      setMessage({ text, ok });
      load();
    },
    [load]
  );
  const onMessage = useCallback((text: string, ok: boolean) => setMessage({ text, ok }), []);

  const mine = useMemo(() => items.filter((a) => a.can_decide).length, [items]);

  return (
    <DashboardLayout title="Approvals">
      <div className="space-y-6 max-w-4xl mx-auto font-sans text-primary pb-16">
        <div className="flex items-center justify-between gap-4 flex-wrap pb-4 border-b border-hairline">
          <div>
            <h1 className="text-2xl font-bold tracking-tight text-primary flex items-center gap-2.5">
              <ShieldCheck className="text-brand-emerald dark:text-brand-mint" size={26} />
              Approvals
            </h1>
            <p className="text-sm text-secondary mt-1">
              Nothing you or your agents prepare is sent until someone with authority approves it here.
            </p>
          </div>
          <button
            onClick={() => load()}
            className="p-2 rounded-xl border border-hairline"
            aria-label="Refresh"
          >
            <RefreshCw size={16} className={loading ? 'animate-spin' : ''} />
          </button>
        </div>

        <div className="flex p-1 bg-surface-subtle rounded-xl border border-hairline w-fit" role="tablist">
          {(
            [
              ['waiting', tab === 'waiting' && mine ? `Waiting · ${mine} for you` : 'Waiting'],
              ['decided', 'Decided'],
              ['actions', 'Your actions'],
            ] as [Tab, string][]
          ).map(([id, label]) => (
            <button
              key={id}
              role="tab"
              aria-selected={tab === id}
              onClick={() => {
                setMessage(null);
                setTab(id);
              }}
              className={`px-4 py-1.5 rounded-lg text-xs font-semibold transition ${
                tab === id ? 'bg-surface text-primary shadow-sm' : 'text-secondary'
              }`}
            >
              {label}
            </button>
          ))}
        </div>

        {message && (
          <div
            role="status"
            className="p-3 rounded-2xl text-sm border border-hairline bg-surface-subtle text-secondary flex items-center gap-2"
          >
            {message.ok ? <CheckCircle2 size={15} className="shrink-0" /> : <AlertCircle size={15} className="shrink-0" />}
            <span>{message.text}</span>
          </div>
        )}

        {tab === 'actions' ? (
          <YourActions onMessage={onMessage} />
        ) : loading ? (
          <div className="py-16 flex justify-center">
            <Loader2 className="animate-spin text-brand-emerald" />
          </div>
        ) : items.length === 0 ? (
          <div className="py-16 text-center space-y-1">
            <p className="text-sm font-semibold text-primary">
              {tab === 'waiting' ? 'Nothing waiting' : 'No decisions yet'}
            </p>
            <p className="text-xs text-secondary">
              {tab === 'waiting'
                ? 'When Breno or an agent prepares a message, an issue or a workflow step, it waits here for your go-ahead.'
                : 'Approved, rejected and expired requests appear here.'}
            </p>
          </div>
        ) : (
          <div className="space-y-4">
            {items.map((a) => (
              <ApprovalCard key={a.id} a={a} onDecided={onDecided} />
            ))}
          </div>
        )}
      </div>
    </DashboardLayout>
  );
}

export default function ApprovalsPage() {
  return (
    <Suspense>
      <ApprovalsInbox />
    </Suspense>
  );
}
