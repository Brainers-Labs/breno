import { NextRequest, NextResponse } from 'next/server';
import { backendUrl, authHeaders } from '@/lib/server/backend';

type Method = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE';

// relay forwards a BFF request under `prefix` to the same path on the Go
// API (with the caller's session), passing query, JSON body and status
// through. Binary answers (PDF receipts, zip exports) are streamed back with
// their content type and filename.
export async function relay(request: NextRequest, prefix: string, segments: string[] | undefined, method: Method) {
  const rest = (segments ?? []).map(encodeURIComponent).join('/');
  const path = `${prefix}${rest ? `/${rest}` : ''}${request.nextUrl.search}`;
  try {
    const init: RequestInit = { method, headers: authHeaders(request) };
    if (method !== 'GET' && method !== 'DELETE') {
      init.body = (await request.text()) || '{}';
    }
    const res = await fetch(backendUrl(path), init);
    const type = res.headers.get('content-type') || '';
    if (!type.includes('application/json')) {
      const headers = new Headers();
      headers.set('content-type', type || 'application/octet-stream');
      const disposition = res.headers.get('content-disposition');
      if (disposition) headers.set('content-disposition', disposition);
      return new NextResponse(res.body, { status: res.status, headers });
    }
    const data = await res.json().catch(() => ({ success: false, error: { code: 'BAD_GATEWAY', message: 'Unexpected response' } }));
    return NextResponse.json(data, { status: res.status });
  } catch {
    return NextResponse.json({ success: false, error: { code: 'PROXY_ERROR', message: 'The server could not be reached' } }, { status: 502 });
  }
}

type Ctx = { params: Promise<{ path?: string[] }> };

// handlers builds GET/POST/PUT/PATCH/DELETE route exports for a prefix.
export function relayHandlers(prefix: string) {
  const make = (m: Method) => async (request: NextRequest, ctx: Ctx) => relay(request, prefix, (await ctx.params).path, m);
  return { GET: make('GET'), POST: make('POST'), PUT: make('PUT'), PATCH: make('PATCH'), DELETE: make('DELETE') };
}
