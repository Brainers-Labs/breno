'use client';

import React from 'react';
import Link from 'next/link';
import { Tooltip } from '@/components/ui/tooltip';
import { providerLabel, sourceDate, type SourceRef } from '@/lib/source-provenance';
import { splitBold } from '@/lib/inline-bold';

// The backend's citation discipline (see apps/api's citation_prompt.txt)
// embeds `[Chunk ID: <uuid>]` markers inline in the answer text, one per
// claim, with the source itself living in the response's `evidence` array.
// Every chat surface used to either strip these markers outright (losing all
// per-claim provenance) or leave them showing as raw UUID noise. CitedAnswer
// renders each marker as a small numbered badge — hovering it shows the
// exact quoted source snippet it backs, without needing to click through to
// the document.
const CITATION_RE = /\[Chunk ID:\s*([^\]]+)\]/g;

export interface CitationEvidence {
  chunk_id: string;
  document_id?: string;
  // The item this passage came from: title names it, url is its app-relative
  // link (/knowledge/<id>). Title may be empty when the lookup degrades, so
  // renderers must treat it as optional.
  title?: string;
  url?: string;
  // RetrievalCandidate uses `text`; the /search/ask response DTO uses
  // `source_text` — accept either so callers can pass either shape through.
  text?: string;
  source_text?: string;
  final_score?: number;
  confidence_score?: number;
  // Where the cited item came from (synced items only).
  source?: SourceRef;
}

/** "Google Drive · Maya · updated Mar 3, 2026" for a cited synced item. */
export function sourceLine(src?: SourceRef): string {
  if (!src) return '';
  const parts = [providerLabel(src.provider)];
  if (src.author) parts.push(src.author);
  const when = sourceDate(src.updated_at);
  if (when) parts.push(`updated ${when}`);
  return parts.join(' · ');
}

type Segment = { text: string } | { chunkId: string };

function parseCitations(content: string): Segment[] {
  const segments: Segment[] = [];
  let lastIndex = 0;
  CITATION_RE.lastIndex = 0;
  let match: RegExpExecArray | null;
  while ((match = CITATION_RE.exec(content)) !== null) {
    if (match.index > lastIndex) {
      segments.push({ text: content.slice(lastIndex, match.index) });
    }
    segments.push({ chunkId: match[1].trim() });
    lastIndex = CITATION_RE.lastIndex;
  }
  if (lastIndex < content.length) {
    segments.push({ text: content.slice(lastIndex) });
  }
  return segments;
}

const SNIPPET_MAX_LENGTH = 220;

export function CitedAnswer({
  content,
  evidence = [],
  className,
}: {
  content: string;
  evidence?: CitationEvidence[];
  className?: string;
}) {
  const segments = React.useMemo(() => parseCitations(content), [content]);

  const evidenceById = React.useMemo(() => {
    const map = new Map<string, CitationEvidence>();
    for (const e of evidence) map.set(e.chunk_id, e);
    return map;
  }, [evidence]);

  // Footnote-style numbering: the same chunk cited twice keeps one number,
  // assigned in the order it first appears.
  const numberByChunkId = React.useMemo(() => {
    const map = new Map<string, number>();
    let next = 1;
    for (const seg of segments) {
      if ('chunkId' in seg && !map.has(seg.chunkId)) {
        map.set(seg.chunkId, next++);
      }
    }
    return map;
  }, [segments]);

  return (
    <span className={className}>
      {segments.map((seg, i) => {
        if ('text' in seg) {
          return (
            <React.Fragment key={i}>
              {splitBold(seg.text).map((p, j) => (p.bold ? <strong key={j} className="font-semibold text-primary">{p.text}</strong> : <React.Fragment key={j}>{p.text}</React.Fragment>))}
            </React.Fragment>
          );
        }

        const ev = evidenceById.get(seg.chunkId);
        const num = numberByChunkId.get(seg.chunkId);
        // A marker with no matching evidence (shouldn't normally happen) is
        // dropped silently — the same graceful degradation the old
        // strip-only rendering had, rather than showing a broken badge.
        if (!ev || !num) return null;

        const snippet = (ev.source_text ?? ev.text ?? '').trim();
        // final_score is the blended relevance/ranking score (how well this
        // chunk matches the question); confidence_score reflects extraction
        // quality, not match quality, and is often a flat 1 — final_score is
        // the one worth showing as "match", falling back only if it's absent.
        const score = ev.final_score ?? ev.confidence_score;
        // Where the badge links: the API's own app-relative url, or one built
        // from the document id so older payloads still link.
        const href = ev.url || (ev.document_id ? `/knowledge/${encodeURIComponent(ev.document_id)}` : undefined);

        const badge = (
          <sup className="mx-0.5 inline-flex h-3.5 min-w-[0.9rem] items-center justify-center rounded-full bg-intelligence-accent/15 px-0.5 align-super text-[9px] font-bold leading-none text-intelligence-accent transition-colors hover:bg-intelligence-accent/25 cursor-help">
            {num}
          </sup>
        );

        return (
          <Tooltip
            key={i}
            wrap
            content={
              <>
                {ev.title && <span className="block font-bold not-italic">{ev.title}</span>}
                {snippet && (
                  <span className="block italic">
                    "{snippet.length > SNIPPET_MAX_LENGTH ? snippet.slice(0, SNIPPET_MAX_LENGTH) + '…' : snippet}"
                  </span>
                )}
                {ev.source && <span className="block mt-1 not-italic">{sourceLine(ev.source)}</span>}
                {score != null && (
                  <span className="block mt-1 not-italic text-intelligence-accent">{Math.round(score * 100)}% match</span>
                )}
              </>
            }
          >
            {href ? (
              <Link href={href} className="no-underline" aria-label={ev.title || 'Open cited source'}>
                {badge}
              </Link>
            ) : (
              badge
            )}
          </Tooltip>
        );
      })}
    </span>
  );
}

export default CitedAnswer;
