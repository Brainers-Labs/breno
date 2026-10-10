import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/knowledge/exports/{id} — one job's status and progress (polled
// while it runs). A job that is not the caller's is a 404, by design.
export async function GET(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  try {
    const response = await fetch(backendUrl(`/knowledge/exports/${encodeURIComponent(id)}`), {
      headers: authHeaders(request),
      cache: 'no-store',
    });
    const data = await response.json().catch(() => ({}));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to load the export' } },
      { status: 502 }
    );
  }
}

// DELETE /api/knowledge/exports/{id} — cancel a running job, or discard a
// finished one's archive.
export async function DELETE(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  try {
    const response = await fetch(backendUrl(`/knowledge/exports/${encodeURIComponent(id)}`), {
      method: 'DELETE',
      headers: authHeaders(request),
      cache: 'no-store',
    });
    const data = await response.json().catch(() => ({}));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to cancel the export' } },
      { status: 502 }
    );
  }
}
