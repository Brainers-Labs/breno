import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

export async function GET(
  request: NextRequest,
  props: { params: Promise<{ runId: string }> }
) {
  try {
    const { runId } = await props.params;
    const response = await fetch(backendUrl(`/agents/reflections/${runId}`), {
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch reflection' } },
      { status: 502 }
    );
  }
}
