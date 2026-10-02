'use client';

import React from 'react';
import { Content, listFields } from './types';

// A skill version as people read it, optionally marking what changed
// against another version (review of a draft against the approved one).

type Mark = 'added' | 'removed' | undefined;

// Added/removed is conveyed by shape (underline vs. strikethrough), not color —
// both marks render on the same neutral surface.
const markClass: Record<string, string> = {
  added: 'bg-surface-subtle text-primary underline decoration-2 underline-offset-2 rounded px-1',
  removed: 'bg-surface-subtle text-secondary line-through rounded px-1',
};

function diffList(next: string[], prev?: string[]): { text: string; mark: Mark }[] {
  if (!prev) return next.map((text) => ({ text, mark: undefined }));
  const out: { text: string; mark: Mark }[] = next.map((text) => ({ text, mark: prev.includes(text) ? undefined : 'added' }));
  for (const p of prev) if (!next.includes(p)) out.push({ text: p, mark: 'removed' });
  return out;
}

function Field({ label, value, prev }: { label: string; value: string; prev?: string }) {
  if (!value && !prev) return null;
  const changed = prev !== undefined && prev !== value;
  return (
    <div>
      <dt className="text-[11px] font-semibold uppercase tracking-wide text-secondary">{label}</dt>
      <dd className="text-sm text-primary whitespace-pre-wrap">
        {changed && prev && <span className={`${markClass.removed} block mb-1`}>{prev}</span>}
        <span className={changed ? markClass.added : ''}>{value}</span>
      </dd>
    </div>
  );
}

export function Procedure({ content, compare }: { content: Content; compare?: Content }) {
  const stepTexts = content.steps.map((s) => (s.tool ? `${s.text} [${s.tool}]` : s.text));
  const prevSteps = compare?.steps.map((s) => (s.tool ? `${s.text} [${s.tool}]` : s.text));
  return (
    <dl className="space-y-3">
      <Field label="Purpose" value={content.purpose} prev={compare?.purpose} />
      <Field label="When" value={content.trigger} prev={compare?.trigger} />
      <div>
        <dt className="text-[11px] font-semibold uppercase tracking-wide text-secondary">Steps</dt>
        <dd>
          <ol className="list-decimal pl-5 space-y-1 text-sm text-primary">
            {diffList(stepTexts, prevSteps).map((s, i) => (
              <li key={i}>
                <span className={s.mark ? markClass[s.mark] : ''}>{s.text}</span>
              </li>
            ))}
          </ol>
        </dd>
      </div>
      {listFields.map(({ key, label }) => {
        const items = diffList(content[key] as string[], compare ? (compare[key] as string[]) : undefined);
        if (items.length === 0) return null;
        return (
          <div key={key}>
            <dt className="text-[11px] font-semibold uppercase tracking-wide text-secondary">{label}</dt>
            <dd>
              <ul className="list-disc pl-5 space-y-0.5 text-sm text-primary">
                {items.map((it, i) => (
                  <li key={i}>
                    <span className={it.mark ? markClass[it.mark] : ''}>{it.text}</span>
                  </li>
                ))}
              </ul>
            </dd>
          </div>
        );
      })}
      <Field label="Expected output" value={content.expected_output} prev={compare?.expected_output} />
      {content.required_tools.length > 0 && (
        <p className="text-[11px] text-secondary">Uses tools: {content.required_tools.join(', ')} — an agent must be granted them to follow this skill.</p>
      )}
    </dl>
  );
}
