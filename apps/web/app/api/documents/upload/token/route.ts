import { NextRequest, NextResponse } from 'next/server';

import { API_ORIGIN as API_BASE } from '@/lib/server/backend';

// Hands the browser a ten-minute, upload-only token so a large file can go
// straight to the API: this host cannot carry a request body over ~4.5 MB.
// The session cookie is not readable by script, which is why this goes through
// the server.
export async function POST(request: NextRequest) {
  try {
    const token = request.cookies.get('token')?.value || '';
    const headers: Record<string, string> = {};
    if (token) headers['Authorization'] = `Bearer ${token}`;

    const response = await fetch(`${API_BASE}/api/v1/documents/upload/token`, {
      method: 'POST',
      headers,
    });
    const data = await response.json();
    const retryAfter = response.headers.get('Retry-After');
    return NextResponse.json(data, {
      status: response.status,
      headers: retryAfter ? { 'Retry-After': retryAfter } : undefined,
    });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to reach API' } },
      { status: 502 }
    );
  }
}
