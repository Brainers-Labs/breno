'use client';

// Shared bits for knowledge items: processing phase, source-type icons and
// labels, owner/visibility markers and the Workspace / Only me choice used by
// every "Add to knowledge" dialog and the item page.

import React from 'react';
import {
  Camera, Download, FileText, Globe, Lock, Mic, Plug, StickyNote, Users, Video,
} from 'lucide-react';
import { cn } from '@/lib/utils';

export type Visibility = 'workspace' | 'private';

export interface OwnerRef {
  id: string;
  name: string;
}

/** Processing fields shared by document and card responses (dto.ProcessingInfo). */
export interface ProcessingFields {
  status: string;
  failure_reason?: string;
  enrichment_warning?: string;
  last_error?: string;
  retry_at?: string;
  attempts?: number;
  max_attempts?: number;
}

// Backend document statuses (migration 005): everything before `completed`
// is still in flight. `failed` carries failure_reason; `completed` with an
// enrichment_warning is searchable but not (fully) enriched.
export type Phase = 'reading' | 'failed' | 'not-enriched' | 'ready';
const IN_FLIGHT = new Set([
  'uploading', 'uploaded', 'validating', 'validated', 'storing', 'stored',
  'extracting', 'text_extracted', 'queued', 'processing',
]);
export const phaseOf = (d: ProcessingFields): Phase => {
  if (d.status === 'failed') return 'failed';
  if (IN_FLIGHT.has(d.status)) return 'reading';
  if (d.status === 'completed' && d.enrichment_warning) return 'not-enriched';
  return 'ready';
};

export const SOURCE_TYPES: Record<string, { label: string; icon: typeof FileText }> = {
  upload: { label: 'Uploaded file', icon: FileText },
  note: { label: 'Note', icon: StickyNote },
  link: { label: 'Link', icon: Globe },
  meeting: { label: 'Meeting', icon: Video },
  voice: { label: 'Voice note', icon: Mic },
  photo: { label: 'Photo', icon: Camera },
  import: { label: 'Import', icon: Download },
  connector: { label: 'Connected app', icon: Plug },
};

/** Source type for an item, falling back to a guess for legacy items. */
export function sourceTypeOf(d: { source_type?: string; source_url?: string; title: string }): string {
  if (d.source_type && SOURCE_TYPES[d.source_type]) return d.source_type;
  if (d.source_url) return 'link';
  if (/\.md$/i.test(d.title) || d.title.startsWith('# ')) return 'note';
  return 'upload';
}

export function formatBytes(n?: number): string {
  if (n === undefined || n === null) return '';
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(n < 10 * 1024 ? 1 : 0)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

export const displayTitle = (t: string) => t.replace(/\.md$/i, '');

/** Small "Only me" marker for private items. */
export function PrivateMarker({ className }: { className?: string }) {
  return (
    <span
      className={cn('inline-flex items-center gap-1 rounded-full border border-hairline bg-surface-subtle px-2 py-0.5 text-[11px] font-medium text-primary', className)}
      title="Private: only the owner can find it"
    >
      <Lock size={10} aria-hidden /> Only me
    </span>
  );
}

export const VISIBILITY_HELP: Record<Visibility, string> = {
  workspace: 'Anyone in the workspace who can read its space and sensitivity can find it.',
  private: 'Only you can find, open or get answers from it. Workspace admins included.',
};

/** Workspace / Only me choice for "Add to knowledge" dialogs. */
export function VisibilityChoice({
  value,
  onChange,
  disabledPrivate,
  disabledReason,
}: {
  value: Visibility;
  onChange: (v: Visibility) => void;
  disabledPrivate?: boolean;
  disabledReason?: string;
}) {
  const opts: { v: Visibility; label: string; icon: typeof Users }[] = [
    { v: 'workspace', label: 'Workspace', icon: Users },
    { v: 'private', label: 'Only me', icon: Lock },
  ];
  return (
    <div className="space-y-1.5">
      <div role="radiogroup" aria-label="Who can find it" className="inline-flex rounded-full border border-hairline bg-surface p-1">
        {opts.map(({ v, label, icon: I }) => {
          const active = value === v;
          const disabled = v === 'private' && disabledPrivate;
          return (
            <button
              key={v}
              type="button"
              role="radio"
              aria-checked={active}
              disabled={disabled}
              title={disabled ? disabledReason : undefined}
              onClick={() => onChange(v)}
              className={cn(
                'inline-flex h-7 items-center gap-1.5 rounded-full px-3 text-xs font-medium transition disabled:cursor-not-allowed disabled:opacity-50',
                active ? 'bg-primary text-canvas' : 'text-primary hover:bg-surface-subtle',
              )}
            >
              <I size={12} aria-hidden /> {label}
            </button>
          );
        })}
      </div>
      <p className="text-xs leading-relaxed text-secondary">{VISIBILITY_HELP[value]}</p>
      {disabledPrivate && disabledReason && <p className="text-xs text-secondary">{disabledReason}</p>}
    </div>
  );
}
