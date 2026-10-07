import { NextRequest, NextResponse } from 'next/server';
import { backendUrl, authHeaders } from '@/lib/server/backend';

// POST /api/documents/:id/versions/:version/restore — make an earlier version
// the note's current text (the current text is kept as a new version).
export async function POST(
  request: NextRequest,
  props: { params: Promise<{ id: string; version: string }> }
) {
  try {
    const { id, version } = await props.params;
    const res = await fetch(
      backendUrl(`/documents/${encodeURIComponent(id)}/versions/${encodeURIComponent(version)}/restore`),
      { method: 'POST', headers: authHeaders(request) }
    );
    const data = await res.json();
    return NextResponse.json(data, { status: res.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to reach API' } },
      { status: 502 }
    );
  }
}
