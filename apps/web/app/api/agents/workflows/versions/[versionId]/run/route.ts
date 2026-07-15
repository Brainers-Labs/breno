import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

type Ctx = { params: Promise<{ versionId: string }> };

export async function POST(request: NextRequest, ctx: Ctx) {
  const { versionId } = await ctx.params;
  try {
    const body = await request.text();
    const res = await fetch(backendUrl(`/agents/workflows/versions/${versionId}/run`), {
      method: 'POST',
      headers: authHeaders(request),
      body: body || '{}',
    });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json({ success: false, error: { code: 'PROXY_ERROR', message: 'Failed to start run' } }, { status: 502 });
  }
}
