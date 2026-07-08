import { NextRequest } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// SSE proxy — the one BFF route that must NOT buffer. The upstream body is a
// text/event-stream; we hand its ReadableStream straight to the client so
// events flow as they occur. Aborting the client request aborts the upstream.
export const dynamic = 'force-dynamic';

export async function GET(request: NextRequest) {
  try {
    const upstream = await fetch(backendUrl('/events/stream'), {
      headers: { ...authHeaders(request), Accept: 'text/event-stream' },
      signal: request.signal,
      // @ts-expect-error -- undici extension: opt out of response buffering
      duplex: 'half',
    });

    if (!upstream.ok || !upstream.body) {
      return new Response(`event: error\ndata: upstream ${upstream.status}\n\n`, {
        status: upstream.status,
        headers: { 'Content-Type': 'text/event-stream' },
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
    return new Response('event: error\ndata: proxy failure\n\n', {
      status: 502,
      headers: { 'Content-Type': 'text/event-stream' },
    });
  }
}
