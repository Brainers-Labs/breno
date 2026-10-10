import { NextRequest, NextResponse } from 'next/server';
import { backendUrl, authHeaders } from '@/lib/server/backend';

// PUT /api/documents/:id/space — move an item into a space ({ space_id }),
// or back to the workspace commons ({ space_id: "" }).
export async function PUT(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  try {
    const { id } = await props.params;
    const body = await request.text();
    const res = await fetch(backendUrl(`/documents/${encodeURIComponent(id)}/space`), {
      method: 'PUT',
      headers: authHeaders(request),
      body,
    });
    const data = await res.json();
    return NextResponse.json(data, { status: res.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to reach API' } },
      { status: 502 }
    );
  }
}
