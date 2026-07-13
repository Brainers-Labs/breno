import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// The graph review queues (P7 follow-up): pending relationship proposals
// (discovery, P4.5) and entity merge candidates (035/038) in one payload.
export async function GET(req: NextRequest) {
  try {
    const headers = authHeaders(req);
    const [relRes, mergeRes] = await Promise.all([
      fetch(backendUrl('/graph/relationship-candidates?limit=100'), { headers }),
      fetch(backendUrl('/graph/merge-candidates?limit=100'), { headers }),
    ]);
    const [rel, merge] = await Promise.all([relRes.json(), mergeRes.json()]);
    if (!relRes.ok || !mergeRes.ok) {
      return NextResponse.json(
        { success: false, error: { code: 'UPSTREAM_ERROR', message: 'Failed to load review queues' } },
        { status: relRes.ok ? mergeRes.status : relRes.status }
      );
    }
    return NextResponse.json({
      success: true,
      data: {
        relationships: rel?.data?.candidates ?? [],
        merges: merge?.data?.candidates ?? [],
      },
    });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to load review queues' } },
      { status: 502 }
    );
  }
}

// Decide one item: { kind: 'relationship' | 'merge', id, decision: 'approve' | 'reject' }
export async function POST(req: NextRequest) {
  try {
    const { kind, id, decision } = await req.json();
    if (
      !['relationship', 'merge'].includes(kind) ||
      !['approve', 'reject'].includes(decision) ||
      typeof id !== 'string' ||
      !id
    ) {
      return NextResponse.json(
        { success: false, error: { code: 'BAD_REQUEST', message: 'kind, id and decision required' } },
        { status: 400 }
      );
    }
    const path =
      kind === 'relationship'
        ? `/graph/relationship-candidates/${encodeURIComponent(id)}/${decision}`
        : `/graph/merge-candidates/${encodeURIComponent(id)}/${decision}`;
    const res = await fetch(backendUrl(path), { method: 'POST', headers: authHeaders(req) });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to submit decision' } },
      { status: 502 }
    );
  }
}
