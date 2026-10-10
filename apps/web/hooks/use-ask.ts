'use client';

import { useCallback, useState } from 'react';
import type { SourceRef } from '@/lib/source-provenance';

// Shared Q&A hook (P3.2). Dashboard, Assistant, and Search each POSTed
// /api/search/ask with their own loading/error handling; this is the single
// implementation. Pages that need the full answer shape (evidence, history
// id) type the generic; simple surfaces read `answer` off the default.

export interface AskEvidence {
  chunk_id: string;
  document_id: string;
  // Title names the item this passage came from; url is its app-relative
  // link (/knowledge/<id>). Title may be empty when the lookup degrades, so
  // renderers must treat it as optional; url is present whenever
  // document_id is.
  title?: string;
  url?: string;
  // The backend's CandidateDTO always serializes this field as `text`
  // (apps/api/internal/application/dto/search.go) — never `source_text`.
  text?: string;
  confidence_score?: number;
  final_score?: number;
  // Where the cited item came from (synced items only).
  source?: SourceRef;
}

// One item an answer was grounded in, as a reopened conversation's turns
// carry it (domain.DocCitation). The title may be empty; the url is always
// present so the reader can still open the item.
export interface AskCitation {
  document_id: string;
  title?: string;
  url?: string;
}

// Retrieval filters for an ask. Every field is optional and an absent field
// means "no opinion"; within a field the values are alternatives (OR), across
// fields they all apply (AND). Mirrors the API's dto.SearchFilters.
export interface AskFilters {
  space_ids?: string[];
  source_providers?: string[];
  source_types?: string[];
  mime_types?: string[];
  tags?: string[];
  owner_ids?: string[];
  visibility?: string[];
  date_from?: string;
  date_to?: string;
}

// Array field name → the query parameter it repeats under on the streaming
// GET. Kept together so the POST body keys and the GET params cannot drift.
const FILTER_ARRAY_FIELDS = [
  ['space_ids', 'space_id'],
  ['source_providers', 'source_provider'],
  ['source_types', 'source_type'],
  ['mime_types', 'mime_type'],
  ['tags', 'tag'],
  ['owner_ids', 'owner_id'],
  ['visibility', 'visibility'],
] as const;

// compactFilters drops every empty field so an unfiltered ask sends no
// `filters` key at all — byte-identical to today's request.
function compactFilters(filters?: AskFilters): AskFilters | undefined {
  if (!filters) return undefined;
  const out: AskFilters = {};
  for (const [key] of FILTER_ARRAY_FIELDS) {
    const v = filters[key];
    if (v && v.length > 0) out[key] = v;
  }
  if (filters.date_from) out.date_from = filters.date_from;
  if (filters.date_to) out.date_to = filters.date_to;
  return Object.keys(out).length > 0 ? out : undefined;
}

// appendFilterParams renders the filters as the streaming endpoint's repeated
// query parameters (a GET carries no body).
function appendFilterParams(qs: URLSearchParams, filters?: AskFilters): void {
  if (!filters) return;
  for (const [key, param] of FILTER_ARRAY_FIELDS) {
    const v = filters[key];
    if (v) for (const item of v) qs.append(param, item);
  }
  if (filters.date_from) qs.set('date_from', filters.date_from);
  if (filters.date_to) qs.set('date_to', filters.date_to);
}

// What the workspace remembered that an answer used (the context packet,
// docs 06 §8): facts with when they were true, changes, decisions.
export interface MemoryFact {
  id: string;
  key: string;
  text: string;
  status: string;
  valid_from: string;
  valid_until?: string;
  verification: string;
  private: boolean;
  kind: 'fact' | 'correction' | 'previous_answer';
}
export interface MemoryChange {
  kind: 'added' | 'replaced' | 'ended';
  fact: MemoryFact;
  previous?: MemoryFact;
}
export interface MemoryDecision {
  id: string;
  name: string;
  rationale?: string;
  rejected_alternatives?: string[];
  decided_at: string;
  status: string;
  source_type: string;
  evidence_refs?: string[];
}
export interface MemoryContext {
  intent: { kind: 'current' | 'as_of' | 'changes_since' | 'why_decision'; as_of?: string; since?: string };
  facts: MemoryFact[];
  later_versions?: MemoryFact[];
  changes?: MemoryChange[];
  decisions?: MemoryDecision[];
  conflicts?: MemoryFact[];
}

export interface AskAnswer {
  answer: string;
  confidence: number;
  evidence: AskEvidence[];
  history_id: string;
  suggestions?: string[];
  context?: MemoryContext;
  // True only when the deterministic evidence-first refusal fired on a "my
  // brain" (knowledge-only) ask — never inferred from the answer text.
  insufficient_evidence?: boolean;
}

export function useAsk<T = AskAnswer>() {
  const [asking, setAsking] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const ask = useCallback(async (question: string, mode?: string, sources?: string, documentId?: string, conversationId?: string, filters?: AskFilters): Promise<T | null> => {
    setAsking(true);
    setError(null);
    try {
      const activeFilters = compactFilters(filters);
      const res = await fetch('/api/search/ask', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          question,
          ...(mode ? { mode } : {}),
          ...(sources ? { sources } : {}),
          ...(documentId ? { document_id: documentId } : {}),
          ...(conversationId ? { conversation_id: conversationId } : {}),
          ...(activeFilters ? { filters: activeFilters } : {}),
        }),
      });
      const data = await res.json();
      if (res.ok && data.success && data.data) {
        return data.data as T;
      }
      setError(data.error?.message || 'Could not find an answer to your question.');
      return null;
    } catch {
      setError('Network error. Please try again.');
      return null;
    } finally {
      setAsking(false);
    }
  }, []);

  // askStream delivers generation text incrementally via onChunk, then
  // resolves with the final trust-gated answer from the `done` event. Any
  // failure — the streaming_answers flag being off (403), a proxy error, a
  // broken stream — falls back to the blocking ask() transparently, so
  // callers can always use this variant.
  const askStream = useCallback(async (
    question: string,
    mode: string | undefined,
    sources: string | undefined,
    onChunk: (text: string) => void,
    documentId?: string,
    conversationId?: string,
    filters?: AskFilters,
  ): Promise<T | null> => {
    setAsking(true);
    setError(null);
    try {
      const qs = new URLSearchParams({
        question,
        ...(mode ? { mode } : {}),
        ...(sources ? { sources } : {}),
        ...(documentId ? { document_id: documentId } : {}),
        ...(conversationId ? { conversation_id: conversationId } : {}),
      });
      appendFilterParams(qs, filters);
      const res = await fetch(`/api/search/ask/stream?${qs.toString()}`);
      if (!res.ok || !res.body || !(res.headers.get('content-type') || '').includes('text/event-stream')) {
        setAsking(false);
        return ask(question, mode, sources, documentId, conversationId, filters);
      }

      const reader = res.body.getReader();
      const decoder = new TextDecoder();
      let buffer = '';
      let final: T | null = null;
      let streamFailed = false;

      // Minimal SSE parse: events are separated by a blank line; we only
      // consume `event:`/`data:` fields.
      for (;;) {
        const { done, value } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        let sep;
        while ((sep = buffer.indexOf('\n\n')) >= 0) {
          const raw = buffer.slice(0, sep);
          buffer = buffer.slice(sep + 2);
          let event = 'message';
          let data = '';
          for (const line of raw.split('\n')) {
            if (line.startsWith('event: ')) event = line.slice(7).trim();
            else if (line.startsWith('data: ')) data += line.slice(6);
          }
          if (!data) continue;
          try {
            const payload = JSON.parse(data);
            if (event === 'chunk' && payload.text) onChunk(payload.text);
            else if (event === 'done') final = payload as T;
            else if (event === 'error') streamFailed = true;
          } catch {
            // ignore malformed frames
          }
        }
      }

      if (final && !streamFailed) return final;
      // Stream ended without a done event (or reported an error): recover
      // with the blocking path.
      setAsking(false);
      return ask(question, mode, sources, documentId, conversationId, filters);
    } catch {
      setAsking(false);
      return ask(question, mode, sources, documentId, conversationId, filters);
    } finally {
      setAsking(false);
    }
  }, [ask]);

  return { ask, askStream, asking, error };
}
