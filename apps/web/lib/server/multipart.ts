import { NextRequest, NextResponse } from 'next/server';
import { backendUrl, authHeaders } from '@/lib/server/backend';

// relayMultipart forwards a multipart upload to the Go API unchanged (fetch
// sets the new boundary), with the caller's session.
export async function relayMultipart(request: NextRequest, path: string, failure: string) {
  try {
    const form = await request.formData();
    const headers = authHeaders(request);
    delete headers['Content-Type'];
    const res = await fetch(backendUrl(path), { method: 'POST', headers, body: form });
    const data = await res.json().catch(() => ({ success: false, error: { code: 'BAD_GATEWAY', message: failure } }));
    return NextResponse.json(data, { status: res.status });
  } catch {
    return NextResponse.json({ success: false, error: { code: 'PROXY_ERROR', message: failure } }, { status: 502 });
  }
}
