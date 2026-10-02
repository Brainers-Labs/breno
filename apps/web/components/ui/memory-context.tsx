'use client';

import React, { useState } from 'react';
import { AlertTriangle, Brain, ChevronDown, ChevronRight, GitCommitHorizontal, Lock } from 'lucide-react';
import type { MemoryContext as Ctx, MemoryFact } from '@/hooks/use-ask';

// Visible provenance for an answer (docs 06 §6): what the workspace
// remembered, when each fact was true, what changed and which decisions the
// answer rests on. Collapsed by default — one line says how much there is.

function day(iso?: string): string {
  if (!iso) return '';
  return new Date(iso).toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' });
}

function validity(f: MemoryFact): string {
  return f.valid_until ? `true ${day(f.valid_from)} – ${day(f.valid_until)}` : `true since ${day(f.valid_from)}`;
}

export function MemoryContext({ context }: { context?: Ctx }) {
  const [open, setOpen] = useState(false);
  if (!context) return null;
  const facts = (context.facts || []).filter((f) => f.kind !== 'previous_answer');
  const decisions = context.decisions || [];
  const changes = context.changes || [];
  const later = context.later_versions || [];
  const conflicts = context.conflicts || [];
  const total = facts.length + decisions.length + changes.length + conflicts.length;
  if (total === 0) return null;

  const parts = [
    decisions.length && `${decisions.length} decision${decisions.length === 1 ? '' : 's'}`,
    facts.length && `${facts.length} remembered fact${facts.length === 1 ? '' : 's'}`,
    changes.length && `${changes.length} change${changes.length === 1 ? '' : 's'}`,
  ].filter(Boolean);
  let heading = `Based on ${parts.join(', ')}`;
  if (context.intent.kind === 'as_of' && context.intent.as_of) heading += ` · as of ${day(context.intent.as_of)}`;
  if (context.intent.kind === 'changes_since' && context.intent.since) heading += ` · since ${day(context.intent.since)}`;

  return (
    <div className="mt-3 pt-3 border-t border-hairline text-xs" data-testid="memory-context">
      <button
        onClick={() => setOpen((o) => !o)}
        className="flex items-center gap-1.5 font-semibold text-intelligence-accent"
        aria-expanded={open}
      >
        {open ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
        <Brain size={12} /> {heading}
      </button>
      {open && (
        <div className="mt-2 space-y-3 text-secondary">
          {decisions.length > 0 && (
            <section>
              <h4 className="font-bold uppercase tracking-wider text-[10px] text-secondary mb-1">Decisions</h4>
              <ul className="space-y-1.5">
                {decisions.map((d) => (
                  <li key={d.id}>
                    <span className="font-semibold text-primary">{d.name}</span>
                    <span className="text-secondary"> · decided {day(d.decided_at)}{d.source_type === 'meeting' ? ' in a meeting' : ''}{d.status !== 'active' ? ` · ${d.status}` : ''}</span>
                    {d.rationale ? <p>Why: {d.rationale}</p> : <p className="text-secondary">No rationale was recorded.</p>}
                    {d.rejected_alternatives && d.rejected_alternatives.length > 0 && (
                      <p className="text-secondary">Rejected: {d.rejected_alternatives.join(', ')}</p>
                    )}
                  </li>
                ))}
              </ul>
            </section>
          )}
          {facts.length > 0 && (
            <section>
              <h4 className="font-bold uppercase tracking-wider text-[10px] text-secondary mb-1">
                {context.intent.kind === 'as_of' ? 'True at the time' : 'Remembered'}
              </h4>
              <ul className="space-y-1">
                {facts.map((f) => (
                  <li key={f.id} className="flex items-start gap-1.5">
                    {f.private && <Lock size={11} className="mt-0.5 shrink-0" aria-label="Only you can see this" />}
                    <span>
                      {f.text} <span className="text-secondary">({f.kind === 'correction' ? 'your correction' : validity(f)}{f.verification === 'disputed' ? ', disputed' : ''})</span>
                    </span>
                  </li>
                ))}
              </ul>
            </section>
          )}
          {later.length > 0 && (
            <section>
              <h4 className="font-bold uppercase tracking-wider text-[10px] text-secondary mb-1">Changed later</h4>
              <ul className="space-y-1">
                {later.map((f) => (
                  <li key={f.id}>{f.text} <span className="text-secondary">({validity(f)})</span></li>
                ))}
              </ul>
            </section>
          )}
          {changes.length > 0 && (
            <section>
              <h4 className="font-bold uppercase tracking-wider text-[10px] text-secondary mb-1">Changes</h4>
              <ul className="space-y-1">
                {changes.map((c) => (
                  <li key={c.fact.id} className="flex items-start gap-1.5">
                    <GitCommitHorizontal size={12} className="mt-0.5 shrink-0" />
                    <span>
                      {c.kind === 'replaced' && c.previous ? (
                        <>“{c.fact.text}” replaced “{c.previous.text}” <span className="text-secondary">on {day(c.fact.valid_from)}</span></>
                      ) : c.kind === 'ended' ? (
                        <>“{c.fact.text}” stopped being true <span className="text-secondary">on {day(c.fact.valid_until)}</span></>
                      ) : (
                        <>New: “{c.fact.text}” <span className="text-secondary">on {day(c.fact.valid_from)}</span></>
                      )}
                    </span>
                  </li>
                ))}
              </ul>
            </section>
          )}
          {conflicts.length > 0 && (
            <section>
              <h4 className="flex items-center gap-1 font-bold uppercase tracking-wider text-[10px] text-secondary mb-1">
                <AlertTriangle size={10} /> Sources disagree
              </h4>
              <ul className="space-y-1">
                {conflicts.map((f) => (
                  <li key={f.id}>{f.text}</li>
                ))}
              </ul>
            </section>
          )}
        </div>
      )}
    </div>
  );
}

export default MemoryContext;
