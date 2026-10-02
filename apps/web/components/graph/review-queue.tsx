'use client';

import { useCallback, useEffect, useState } from 'react';
import { AlertCircle, Check, ChevronDown, ChevronRight, GitMerge, Share2, X } from 'lucide-react';

interface RelationshipCandidate {
  id: string;
  entity_a: string;
  entity_b: string;
  cooccurrence_count: number;
  proposed_type: string;
  created_at: string;
}

interface MergeCandidate {
  id: string;
  entity_a: string;
  entity_b: string;
  entity_type: string;
  similarity: number;
  method: string;
}

type Tab = 'relationships' | 'merges';

/**
 * The graph review queues: relationship proposals discovered by co-occurrence
 * (P4.5) and entity merge candidates — the two dashboard "needs your decision"
 * queues that land on this page. Approving a proposal materializes a real,
 * provenance-anchored edge; approving a merge soft-merges the duplicate.
 */
export function ReviewQueue() {
  const [open, setOpen] = useState(false);
  const [tab, setTab] = useState<Tab>('relationships');
  const [relationships, setRelationships] = useState<RelationshipCandidate[] | null>(null);
  const [merges, setMerges] = useState<MergeCandidate[] | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [decided, setDecided] = useState({ approved: 0, rejected: 0 });

  const load = useCallback(() => {
    fetch('/api/graph/review')
      .then((r) => r.json())
      .then((d) => {
        if (d?.success && d.data) {
          setRelationships(d.data.relationships ?? []);
          setMerges(d.data.merges ?? []);
          setError(null);
        } else {
          setError(d?.error?.message ?? 'Failed to load review queues');
        }
      })
      .catch(() => setError('Failed to load review queues'));
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const decide = async (kind: 'relationship' | 'merge', id: string, decision: 'approve' | 'reject') => {
    setBusy(id);
    setError(null);
    try {
      const res = await fetch('/api/graph/review', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ kind, id, decision }),
      });
      const d = await res.json();
      if (!res.ok || d?.success === false) {
        setError(d?.error?.message ?? `Failed to ${decision}`);
        return;
      }
      if (kind === 'relationship') {
        setRelationships((prev) => prev?.filter((c) => c.id !== id) ?? prev);
      } else {
        setMerges((prev) => prev?.filter((c) => c.id !== id) ?? prev);
      }
      setDecided((s) => ({
        approved: s.approved + (decision === 'approve' ? 1 : 0),
        rejected: s.rejected + (decision === 'reject' ? 1 : 0),
      }));
    } catch {
      setError(`Failed to ${decision}`);
    } finally {
      setBusy(null);
    }
  };

  const relCount = relationships === null ? '…' : relationships.length >= 100 ? '100+' : String(relationships.length);
  const mergeCount = merges === null ? '…' : merges.length >= 100 ? '100+' : String(merges.length);
  const pendingTotal = (relationships?.length ?? 0) + (merges?.length ?? 0);

  return (
    <div className="bg-surface/90 border border-hairline rounded-xl backdrop-blur-sm">
      <button
        onClick={() => setOpen((o) => !o)}
        className="w-full flex items-center justify-between px-4 py-3 text-left"
        aria-expanded={open}
      >
        <span className="flex items-center gap-2 text-sm font-semibold text-primary">
          {open ? <ChevronDown size={15} /> : <ChevronRight size={15} />}
          Review queue
          <span className="text-xs font-normal text-secondary">
            proposed relationships and entity merges awaiting your judgment
          </span>
        </span>
        <span className="flex items-center gap-3 text-xs">
          {decided.approved + decided.rejected > 0 && (
            <span className="text-secondary">
              {decided.approved} approved · {decided.rejected} rejected this session
            </span>
          )}
          {relationships === null && merges === null ? (
            <span className="text-secondary">…</span>
          ) : pendingTotal > 0 ? (
            <span className="font-bold rounded-full bg-surface-subtle border border-hairline text-primary px-2 py-0.5">
              {relCount === '100+' || mergeCount === '100+' ? '100+' : pendingTotal} pending
            </span>
          ) : (
            <span className="text-secondary">all clear</span>
          )}
        </span>
      </button>

      {open && (
        <div className="border-t border-hairline px-4 pb-4">
          <div className="flex gap-2 pt-3 pb-2">
            <TabButton active={tab === 'relationships'} onClick={() => setTab('relationships')} icon={<Share2 size={13} />}>
              Relationship proposals ({relCount})
            </TabButton>
            <TabButton active={tab === 'merges'} onClick={() => setTab('merges')} icon={<GitMerge size={13} />}>
              Entity merges ({mergeCount})
            </TabButton>
          </div>

          {error && (
            <div className="flex items-center gap-1.5 text-xs text-secondary mb-2" role="alert">
              <AlertCircle size={13} className="shrink-0" />
              {error}
            </div>
          )}

          <ul className="max-h-80 overflow-y-auto divide-y divide-hairline">
            {tab === 'relationships' &&
              (relationships === null ? (
                <li className="py-3 text-sm text-secondary">Loading…</li>
              ) : relationships.length === 0 ? (
                <li className="py-3 text-sm text-secondary">No pending proposals.</li>
              ) : (
                relationships.map((c) => (
                  <li key={c.id} className="flex items-center justify-between gap-3 py-2">
                    <span className="text-sm text-primary min-w-0">
                      <span className="font-medium">{c.entity_a}</span>
                      <span className="mx-1.5 text-xs uppercase tracking-wide text-action-primary">{c.proposed_type}</span>
                      <span className="font-medium">{c.entity_b}</span>
                      <span className="ml-2 text-xs text-secondary">seen together in {c.cooccurrence_count} chunks</span>
                    </span>
                    <DecideButtons disabled={busy === c.id} onDecide={(d) => decide('relationship', c.id, d)} />
                  </li>
                ))
              ))}

            {tab === 'merges' &&
              (merges === null ? (
                <li className="py-3 text-sm text-secondary">Loading…</li>
              ) : merges.length === 0 ? (
                <li className="py-3 text-sm text-secondary">No pending merge candidates.</li>
              ) : (
                merges.map((c) => (
                  <li key={c.id} className="flex items-center justify-between gap-3 py-2">
                    <span className="text-sm text-primary min-w-0">
                      <span className="font-medium">{c.entity_a}</span>
                      <span className="mx-1.5 text-xs text-secondary">≈</span>
                      <span className="font-medium">{c.entity_b}</span>
                      <span className="ml-2 text-xs text-secondary">
                        {c.entity_type} · {(c.similarity * 100).toFixed(0)}% {c.method}
                      </span>
                    </span>
                    <DecideButtons disabled={busy === c.id} onDecide={(d) => decide('merge', c.id, d)} />
                  </li>
                ))
              ))}
          </ul>
        </div>
      )}
    </div>
  );
}

function TabButton({
  active,
  onClick,
  icon,
  children,
}: {
  active: boolean;
  onClick: () => void;
  icon: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <button
      onClick={onClick}
      className={`flex items-center gap-1.5 text-xs px-2.5 py-1.5 rounded-lg border transition-colors ${
        active
          ? 'border-action-primary/50 bg-action-primary/10 text-action-primary'
          : 'border-hairline text-secondary hover:bg-surface-subtle'
      }`}
    >
      {icon}
      {children}
    </button>
  );
}

function DecideButtons({
  disabled,
  onDecide,
}: {
  disabled: boolean;
  onDecide: (d: 'approve' | 'reject') => void;
}) {
  return (
    <span className="flex items-center gap-1.5 shrink-0">
      <button
        onClick={() => onDecide('approve')}
        disabled={disabled}
        className="flex items-center gap-1 text-xs px-2 py-1 rounded-md bg-surface-subtle text-primary hover:bg-surface-elevated disabled:opacity-50 transition-colors"
        aria-label="Approve"
      >
        <Check size={12} /> Approve
      </button>
      <button
        onClick={() => onDecide('reject')}
        disabled={disabled}
        className="flex items-center gap-1 text-xs px-2 py-1 rounded-md bg-surface-subtle text-primary hover:bg-surface-elevated disabled:opacity-50 transition-colors"
        aria-label="Reject"
      >
        <X size={12} /> Reject
      </button>
    </span>
  );
}
