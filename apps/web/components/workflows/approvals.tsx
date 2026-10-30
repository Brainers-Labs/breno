'use client';

import React, { useCallback, useEffect, useState } from 'react';
import { Bot, Check, CircleCheck, GitBranch, User, X } from 'lucide-react';
import { Button, Card, Notice, Pill, SkeletonRows, UnderlineTabs, inputClass } from '@/components/page/primitives';
import { cn } from '@/lib/utils';

interface Approval {
  id: string;
  subject_type: 'action' | 'workflow_step' | 'mcp_capture';
  title: string;
  risk: 'low' | 'medium' | 'high' | 'critical';
  requested_by_kind: 'user' | 'agent' | 'workflow';
  agent_definition_id?: string;
  reason: string;
  payload: unknown;
  status: 'pending' | 'approved' | 'rejected' | 'expired' | 'cancelled';
  expires_at: string;
  decided_at?: string;
  decision_note: string;
  created_at: string;
  can_decide: boolean;
}

const STATUS: Record<string, string> = { approved: '✓ Approved', rejected: '✕ Rejected', expired: '– Expired', cancelled: '– Cancelled', pending: '… Waiting' };

function preview(payload: unknown): string {
  if (!payload || typeof payload !== 'object') return '';
  const p = payload as Record<string, unknown>;
  const text = ['text', 'body', 'message', 'content', 'summary', 'title', 'subject'].map((k) => p[k]).find((v) => typeof v === 'string');
  return (text as string) || JSON.stringify(payload, null, 2).slice(0, 600);
}

function ApprovalRow({ a, onDone }: { a: Approval; onDone: (text: string, ok: boolean) => void }) {
  const [note, setNote] = useState('');
  const [busy, setBusy] = useState<string | null>(null);
  const decide = async (kind: 'approve' | 'reject') => {
    setBusy(kind);
    const res = await fetch(`/api/approvals/${a.id}/${kind}`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ note }) });
    const d = await res.json().catch(() => ({}));
    setBusy(null);
    if (!res.ok || d.success === false) return onDone(d.error?.message || 'That decision didn’t go through.', false);
    if (d.data?.subject_error) return onDone(`${kind === 'approve' ? 'Approved' : 'Rejected'}, but: ${d.data.subject_error}`, false);
    onDone(`${kind === 'approve' ? 'Approved' : 'Rejected'}: ${a.title}`, true);
  };
  const KindIcon = a.requested_by_kind === 'agent' ? Bot : a.requested_by_kind === 'workflow' ? GitBranch : User;
  const body = preview(a.payload);
  return (
    <Card className="p-4">
      <div className="flex flex-wrap items-start gap-3">
        <span className="flex h-9 w-9 items-center justify-center rounded-full bg-surface-subtle text-primary"><KindIcon size={15} /></span>
        <div className="min-w-0 flex-1">
          <p className="text-sm font-semibold text-primary">{a.title}</p>
          <div className="mt-1 flex flex-wrap items-center gap-1.5">
            <Pill>{a.risk} risk</Pill>
            <Pill>{a.subject_type === 'workflow_step' ? 'Workflow step' : a.subject_type === 'mcp_capture' ? 'AI capture' : 'Action'}</Pill>
            <span className="text-[11px] text-secondary">{new Date(a.created_at).toLocaleString()}</span>
            {a.status === 'pending' && <span className="text-[11px] text-secondary">· expires {new Date(a.expires_at).toLocaleString()}</span>}
          </div>
          {a.reason && <p className="mt-2 text-[12px] text-secondary">{a.reason}</p>}
          {body && <pre className="mt-2 max-h-40 overflow-auto whitespace-pre-wrap rounded-[10px] bg-surface-subtle p-3 font-sans text-xs text-primary">{body}</pre>}
          {a.status !== 'pending' && <p className="mt-2 text-xs text-secondary">{STATUS[a.status]}{a.decided_at ? ` · ${new Date(a.decided_at).toLocaleString()}` : ''}{a.decision_note ? ` — “${a.decision_note}”` : ''}</p>}
        </div>
      </div>
      {a.status === 'pending' && (a.can_decide ? (
        <div className="mt-3 flex flex-wrap items-center gap-2 border-t border-hairline pt-3">
          <input value={note} onChange={(e) => setNote(e.target.value)} placeholder="Note (optional)" aria-label="Decision note" className={cn(inputClass, 'h-9 flex-1')} />
          <Button size="md" variant="secondary" icon={<X size={14} />} loading={busy === 'reject'} onClick={() => decide('reject')}>Reject</Button>
          <Button size="md" icon={<Check size={14} />} loading={busy === 'approve'} onClick={() => decide('approve')}>Approve</Button>
        </div>
      ) : (
        <p className="mt-3 border-t border-hairline pt-3 text-xs text-secondary">Waiting for someone with an approver role.</p>
      ))}
    </Card>
  );
}

// Workflows → Approvals: Breno's approval inbox (actions agents propose and
// workflow gates), Pending and History.
export function ApprovalsPanel() {
  const [tab, setTab] = useState<'pending' | 'history'>('pending');
  const [items, setItems] = useState<Approval[] | null>(null);
  const [msg, setMsg] = useState<{ text: string; ok: boolean } | null>(null);

  const load = useCallback(() => {
    setItems(null);
    fetch(`/api/approvals?status=${tab === 'pending' ? 'pending' : 'decided'}`)
      .then((r) => r.json())
      .then((d) => setItems(d.data ?? []))
      .catch(() => setItems([]));
  }, [tab]);
  useEffect(load, [load]);

  return (
    <div>
      <UnderlineTabs className="mb-4" value={tab} onChange={setTab} items={[{ value: 'pending', label: 'Pending' }, { value: 'history', label: 'History' }]} />
      {msg && <Notice kind={msg.ok ? 'success' : 'error'} className="mb-3">{msg.text}</Notice>}
      <Card className="p-5">
        {tab === 'pending' && (
          <>
            <p className="text-[14px] font-semibold text-primary">Waiting for your decision</p>
            <p className="mt-1 text-[12px] text-secondary">
              These runs and actions are paused and waiting for your go-ahead. Approve to let them continue, or reject to cancel. Anything you approve runs right away under the agent’s policy.
            </p>
          </>
        )}
        <div className="mt-4">
          {items === null ? <SkeletonRows rows={2} /> : items.length === 0 ? (
            <div className="flex flex-col items-center py-10 text-center">
              <span className="flex h-10 w-10 items-center justify-center rounded-full border border-hairline bg-surface-subtle text-primary"><CircleCheck size={17} /></span>
              <p className="mt-3 text-lg font-semibold text-primary">{tab === 'pending' ? 'No approvals waiting' : 'No decisions yet'}</p>
              <p className="mt-1 text-[12px] text-secondary">{tab === 'pending' ? 'New approval requests will appear here.' : 'Approved and rejected requests will appear here.'}</p>
            </div>
          ) : (
            <div className="space-y-3">{items.map((a) => <ApprovalRow key={a.id} a={a} onDone={(text, ok) => { setMsg({ text, ok }); load(); }} />)}</div>
          )}
        </div>
      </Card>
    </div>
  );
}
