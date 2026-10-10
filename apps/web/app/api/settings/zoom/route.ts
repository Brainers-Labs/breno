import { NextRequest, NextResponse } from 'next/server';

import { authHeaders, backendUrl } from '@/lib/server/backend';

// GET/PUT /api/settings/zoom — the workspace's linked Zoom account id. Zoom
// Cloud Recordings are routed to the workspace that linked the delivering
// account; recordings from unlinked accounts are rejected.
async function proxy(request: NextRequest, method: 'GET' | 'PUT') {
  try {
    const response = await fetch(backendUrl('/settings/zoom'), {
      method,
      headers: { 'Content-Type': 'application/json', ...authHeaders(request) },
      body: method === 'PUT' ? JSON.stringify(await request.json()) : undefined,
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to reach the Zoom settings' } },
      { status: 502 }
    );
  }
}

export const GET = (request: NextRequest) => proxy(request, 'GET');
export const PUT = (request: NextRequest) => proxy(request, 'PUT');
