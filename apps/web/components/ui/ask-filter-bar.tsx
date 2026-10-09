'use client';

import { useEffect, useState } from 'react';
import { SlidersHorizontal, X } from 'lucide-react';
import { Select } from '@/components/page/primitives';
import { providerLabel, SOURCE_PROVIDER_KEYS } from '@/lib/source-provenance';
import type { AskFilters } from '@/hooks/use-ask';

// The capture types the API's `source_types` filter accepts.
const SOURCE_TYPES = ['upload', 'note', 'link', 'meeting', 'voice', 'photo', 'import', 'connector'];

interface SpaceOption {
  id: string;
  name: string;
}

// Collapsible retrieval-filter bar for the ask surfaces. It stays one line
// until opened, so it never competes with the question box. Empty fields are
// dropped by the ask hook before the request is built, so leaving everything
// unset asks exactly as it did before filters existed.
export function AskFilterBar({ value, onChange }: { value: AskFilters; onChange: (f: AskFilters) => void }) {
  const [open, setOpen] = useState(false);
  const [spaces, setSpaces] = useState<SpaceOption[]>([]);

  useEffect(() => {
    fetch('/api/spaces')
      .then((r) => r.json())
      .then((d) => setSpaces(Array.isArray(d?.data?.spaces) ? d.data.spaces : []))
      .catch(() => setSpaces([]));
  }, []);

  const activeCount =
    (value.space_ids?.length ?? 0) +
    (value.source_types?.length ?? 0) +
    (value.source_providers?.length ?? 0) +
    (value.date_from ? 1 : 0) +
    (value.date_to ? 1 : 0);

  const single = (key: 'space_ids' | 'source_types' | 'source_providers', v: string) => {
    const next: AskFilters = { ...value };
    if (v) next[key] = [v];
    else delete next[key];
    onChange(next);
  };

  const dateClass =
    'h-9 w-full rounded-[10px] border border-hairline bg-surface px-3 text-[13px] text-primary outline-none transition focus:border-hairline-strong';

  return (
    <div className="rounded-[12px] border border-hairline bg-surface">
      <div className="flex items-center justify-between gap-2 px-3 py-2">
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          aria-expanded={open}
          className="flex items-center gap-1.5 text-xs font-semibold text-secondary transition hover:text-primary"
        >
          <SlidersHorizontal size={13} />
          Filters
          {activeCount > 0 && (
            <span className="rounded-full bg-action-primary px-1.5 text-[10px] font-bold text-action-primary-text">
              {activeCount}
            </span>
          )}
        </button>
        {activeCount > 0 && (
          <button
            type="button"
            onClick={() => onChange({})}
            className="flex items-center gap-1 text-[11px] font-semibold text-secondary transition hover:text-primary"
          >
            <X size={12} /> Clear filters
          </button>
        )}
      </div>

      {open && (
        <div className="grid gap-x-3 gap-y-2 border-t border-hairline px-3 py-3 sm:grid-cols-2 lg:grid-cols-3">
          <div className="space-y-1">
            <span className="text-[11px] font-semibold text-secondary">Space</span>
            <Select
              ariaLabel="Filter by space"
              value={value.space_ids?.[0] ?? ''}
              onChange={(v) => single('space_ids', v)}
              options={[{ value: '', label: 'Any space' }, ...spaces.map((s) => ({ value: s.id, label: s.name }))]}
            />
          </div>
          <div className="space-y-1">
            <span className="text-[11px] font-semibold text-secondary">Source type</span>
            <Select
              ariaLabel="Filter by source type"
              value={value.source_types?.[0] ?? ''}
              onChange={(v) => single('source_types', v)}
              options={[{ value: '', label: 'Any type' }, ...SOURCE_TYPES.map((t) => ({ value: t, label: t }))]}
            />
          </div>
          <div className="space-y-1">
            <span className="text-[11px] font-semibold text-secondary">Source</span>
            <Select
              ariaLabel="Filter by source provider"
              value={value.source_providers?.[0] ?? ''}
              onChange={(v) => single('source_providers', v)}
              options={[
                { value: '', label: 'Any source' },
                ...SOURCE_PROVIDER_KEYS.map((p) => ({ value: p, label: providerLabel(p) })),
              ]}
            />
          </div>
          <div className="space-y-1">
            <span className="text-[11px] font-semibold text-secondary">From</span>
            <input
              type="date"
              aria-label="Filter from date"
              value={value.date_from ?? ''}
              onChange={(e) => onChange({ ...value, date_from: e.target.value || undefined })}
              className={dateClass}
            />
          </div>
          <div className="space-y-1">
            <span className="text-[11px] font-semibold text-secondary">To</span>
            <input
              type="date"
              aria-label="Filter to date"
              value={value.date_to ?? ''}
              onChange={(e) => onChange({ ...value, date_to: e.target.value || undefined })}
              className={dateClass}
            />
          </div>
        </div>
      )}
    </div>
  );
}

export default AskFilterBar;
