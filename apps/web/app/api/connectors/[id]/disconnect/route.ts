import { NextRequest, NextResponse } from 'next/server'

import { API_ORIGIN as API_BASE, authHeaders } from '@/lib/server/backend';

type RouteContext = { params: Promise<{ id: string }> }

export async function POST(req: NextRequest, ctx: RouteContext) {
  const { id } = await ctx.params
  const res = await fetch(`${API_BASE}/api/v1/connectors/${id}/disconnect`, {
    method: 'POST', headers: authHeaders(req),
  })
  return NextResponse.json(await res.json(), { status: res.status })
}
