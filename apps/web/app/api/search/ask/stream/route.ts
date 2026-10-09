import { NextRequest } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// Streaming ask proxy (R3): hands the backend's SSE body straight through,
// same non-buffering pattern as /api/events/stream. Non-200s (e.g. the 403
// when streaming_answers is disabled) pass through as JSON so the client
// can fall back to the blocking POST.
export const dynamic = 'force-dynamic';

// Filters arrive as repeated query parameters (space_id, source_provider,
// source_type, mime_type, tag, owner_id, visibility) plus date_from/date_to;
// repeated values are a set, per the Go endpoint's contract.
const FILTER_PARAMS = ['space_id', 'source_provider', 'source_type', 'mime_type', 'tag', 'owner_id', 'visibility'] as const;

export async function GET(request: NextRequest) {
  try {
    const { searchParams } = new URL(request.url);
    const question = searchParams.get('question') || '';
    const mode = searchParams.get('mode') || '';
    const sources = searchParams.get('sources') || '';
    const documentId = searchParams.get('document_id') || '';
    const conversationId = searchParams.get('conversation_id') || '';
    const qs = new URLSearchParams({
      question,
      ...(mode ? { mode } : {}),
      ...(sources ? { sources } : {}),
      ...(documentId ? { document_id: documentId } : {}),
      ...(conversationId ? { conversation_id: conversationId } : {}),
    });
    for (const param of FILTER_PARAMS) {
      for (const value of searchParams.getAll(param)) {
        if (value) qs.append(param, value);
      }
    }
    const dateFrom = searchParams.get('date_from');
    const dateTo = searchParams.get('date_to');
    if (dateFrom) qs.set('date_from', dateFrom);
    if (dateTo) qs.set('date_to', dateTo);

    const upstream = await fetch(backendUrl(`/search/ask/stream?${qs.toString()}`), {
      headers: { ...authHeaders(request), Accept: 'text/event-stream' },
      signal: request.signal,
      // @ts-expect-error -- undici extension: opt out of response buffering
      duplex: 'half',
    });

    if (!upstream.ok || !upstream.body) {
      const body = await upstream.text();
      return new Response(body, {
        status: upstream.status,
        headers: { 'Content-Type': upstream.headers.get('Content-Type') || 'application/json' },
      });
    }

    return new Response(upstream.body, {
      status: 200,
      headers: {
        'Content-Type': 'text/event-stream',
        'Cache-Control': 'no-cache, no-transform',
        Connection: 'keep-alive',
        'X-Accel-Buffering': 'no',
      },
    });
  } catch {
    return new Response(JSON.stringify({ success: false, error: { code: 'PROXY_ERROR', message: 'stream proxy failure' } }), {
      status: 502,
      headers: { 'Content-Type': 'application/json' },
    });
  }
}
