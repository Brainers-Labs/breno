'use client';

import { useCallback, useState } from 'react';

// Shared Q&A hook (P3.2). Dashboard, Assistant, and Search each POSTed
// /api/search/ask with their own loading/error handling; this is the single
// implementation. Pages that need the full answer shape (evidence, history
// id) type the generic; simple surfaces read `answer` off the default.

export interface AskEvidence {
  chunk_id: string;
  document_id: string;
  source_text?: string;
  confidence_score?: number;
}

export interface AskAnswer {
  answer: string;
  confidence: number;
  evidence: AskEvidence[];
  history_id: string;
  suggestions?: string[];
}

export function useAsk<T = AskAnswer>() {
  const [asking, setAsking] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const ask = useCallback(async (question: string, mode?: string): Promise<T | null> => {
    setAsking(true);
    setError(null);
    try {
      const res = await fetch('/api/search/ask', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(mode ? { question, mode } : { question }),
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

  return { ask, asking, error };
}
