import { NextRequest, NextResponse } from 'next/server';
import { backendUrl, authHeaders } from '@/lib/server/backend';

// forward relays a BFF request to the Go API with the caller's session,
// passing the body through for writes and the API's status back unchanged.
export async function forward(
  request: NextRequest,
  path: string,
  method: 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE',
  failure: string
): Promise<NextResponse> {
  try {
    const init: RequestInit = { method, headers: authHeaders(request) };
    if (method === 'POST' || method === 'PUT' || method === 'PATCH') {
      const body = await request.text();
      init.body = body || '{}';
    }
    const response = await fetch(backendUrl(path), init);
    const data = await response.json().catch(() => ({
      success: false,
      error: { code: 'BAD_GATEWAY', message: failure },
    }));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json({ success: false, error: { code: 'PROXY_ERROR', message: failure } }, { status: 502 });
  }
}
