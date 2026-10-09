import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// POST /api/knowledge/exports — queue an asynchronous export job. The archive
// is produced by a worker, so the answer is a job the caller polls, not bytes.
export async function POST(request: NextRequest) {
  try {
    const body = await request.json().catch(() => ({}));
    const response = await fetch(backendUrl('/knowledge/exports'), {
      method: 'POST',
      headers: authHeaders(request),
      body: JSON.stringify(body ?? {}),
      cache: 'no-store',
    });
    const data = await response.json().catch(() => ({}));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to start the export' } },
      { status: 502 }
    );
  }
}

// GET /api/knowledge/exports — the caller's jobs, newest first.
// ?scope=workspace additionally returns other members' workspace exports, for
// a workspace manager.
export async function GET(request: NextRequest) {
  try {
    const all = request.nextUrl.searchParams.get('scope') === 'workspace' ? '?scope=workspace' : '';
    const response = await fetch(backendUrl(`/knowledge/exports${all}`), {
      headers: authHeaders(request),
      cache: 'no-store',
    });
    const data = await response.json().catch(() => ({}));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to load exports' } },
      { status: 502 }
    );
  }
}
