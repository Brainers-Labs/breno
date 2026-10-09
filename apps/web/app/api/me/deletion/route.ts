import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/me/deletion — what deleting this account would actually do, so the
// confirmation screen can say it in the person's own terms: their address, the
// workspaces they are in, how much of their own content goes with them, and
// anything that blocks the deletion (sole ownership, a legal hold).
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/me/deletion'), {
      method: 'GET',
      headers: authHeaders(request),
      cache: 'no-store',
    });
    const data = await response.json().catch(() => ({}));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to load your deletion preview' } },
      { status: 502 }
    );
  }
}
