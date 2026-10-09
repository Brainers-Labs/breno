import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/knowledge/imports/{id} — one job's status, and once it finishes, its
// report: what was created, what was updated, what was already there and what
// could not be taken whole. A job that is not the caller's is a 404, by design.
export async function GET(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  try {
    const all = request.nextUrl.searchParams.get('scope') === 'workspace' ? '?scope=workspace' : '';
    const response = await fetch(backendUrl(`/knowledge/imports/${encodeURIComponent(id)}${all}`), {
      headers: authHeaders(request),
      cache: 'no-store',
    });
    const data = await response.json().catch(() => ({}));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to load the import' } },
      { status: 502 }
    );
  }
}

// DELETE /api/knowledge/imports/{id} — cancel a running job, or discard a
// finished one's uploaded archive. The row stays: it is the report.
export async function DELETE(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  try {
    const response = await fetch(backendUrl(`/knowledge/imports/${encodeURIComponent(id)}`), {
      method: 'DELETE',
      headers: authHeaders(request),
      cache: 'no-store',
    });
    const data = await response.json().catch(() => ({}));
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to cancel the import' } },
      { status: 502 }
    );
  }
}
