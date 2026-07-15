import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

type Ctx = { params: Promise<{ name: string }> };

export async function DELETE(request: NextRequest, ctx: Ctx) {
  const { name } = await ctx.params;
  try {
    const res = await fetch(backendUrl(`/providers/${encodeURIComponent(name)}`), {
      method: 'DELETE',
      headers: authHeaders(request),
    });
    return NextResponse.json(await res.json(), { status: res.status });
  } catch {
    return NextResponse.json({ success: false, error: { code: 'PROXY_ERROR', message: 'Failed to delete provider' } }, { status: 502 });
  }
}
