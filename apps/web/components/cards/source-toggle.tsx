'use client';

import { BookOpen, Globe, Layers, LucideIcon } from 'lucide-react';

export type AskSources = 'knowledge' | 'web' | 'both';

const OPTIONS: { value: AskSources; label: string; icon: LucideIcon; title: string }[] = [
  { value: 'knowledge', label: 'Library', icon: BookOpen, title: 'Answer from your library only' },
  { value: 'web', label: 'Web', icon: Globe, title: 'Answer from a live web search only' },
  { value: 'both', label: 'Both', icon: Layers, title: 'Answer from your library and the web' },
];

// Small segmented control for the knowledge-only / web-only / both retrieval
// toggle — shared by the full assistant page and the per-document chat tab.
export function SourceToggle({ value, onChange }: { value: AskSources; onChange: (v: AskSources) => void }) {
  return (
    <div className="inline-flex items-center gap-0.5 rounded-full bg-ink-075 dark:bg-ink-700/60 p-0.5">
      {OPTIONS.map((opt) => {
        const Icon = opt.icon;
        const active = value === opt.value;
        return (
          <button
            key={opt.value}
            type="button"
            onClick={() => onChange(opt.value)}
            title={opt.title}
            aria-label={opt.title}
            aria-pressed={active}
            className={`flex items-center gap-1 px-2.5 py-1 rounded-full text-[11px] font-semibold transition ${
              active
                ? 'bg-paper-0 dark:bg-ink-900 text-ink-1000 dark:text-paper-0 shadow-sm'
                : 'text-ink-500 hover:text-ink-1000 dark:hover:text-paper-0'
            }`}
          >
            <Icon size={12} /> {opt.label}
          </button>
        );
      })}
    </div>
  );
}
export default SourceToggle;
