import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// Organizational timeline. The backend exposes a per-node temporal timeline
// (/graph/timeline/{id}); for the org-wide ledger this page renders, we build a
// chronological feed from real ingested documents (the organization's memory
// items) rather than fabricating data. When an ?id= is supplied we proxy the
// per-node backend timeline instead.
export async function GET(request: NextRequest) {
  const { searchParams } = new URL(request.url);
  const nodeId = searchParams.get('id');
  const limit = Number(searchParams.get('limit') || '50');

  try {
    if (nodeId) {
      const res = await fetch(backendUrl(`/graph/timeline/${encodeURIComponent(nodeId)}`), {
        headers: authHeaders(request),
      });
      const data = await res.json();
      return NextResponse.json(data, { status: res.status });
    }

    const res = await fetch(backendUrl('/documents'), { headers: authHeaders(request) });
    const data = await res.json();
    if (!res.ok || !data?.data) {
      return NextResponse.json(data, { status: res.status });
    }

    const docs: any[] = Array.isArray(data.data) ? data.data : data.data.items || [];
    const entries = docs
      .map((d) => ({
        id: d.id,
        type: 'document',
        description: d.title || d.name || 'Untitled document',
        entity_id: d.id,
        entity_type: 'Document',
        created_at: d.created_at || d.createdAt,
      }))
      .filter((e) => e.created_at)
      .sort((a, b) => new Date(b.created_at).getTime() - new Date(a.created_at).getTime())
      .slice(0, Number.isFinite(limit) ? limit : 50);

    return NextResponse.json({ success: true, data: entries }, { status: 200 });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to load timeline' } },
      { status: 502 }
    );
  }
}
