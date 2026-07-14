import { NextRequest, NextResponse } from 'next/server'

import { API_ORIGIN as API_BASE, authHeaders } from '@/lib/server/backend';

type RouteContext = { params: Promise<{ id: string }> }

export async function GET(req: NextRequest, ctx: RouteContext) {
  const { id } = await ctx.params
  const res = await fetch(`${API_BASE}/api/v1/connectors/${id}`, { headers: authHeaders(req) })
  return NextResponse.json(await res.json(), { status: res.status })
}

export async function PATCH(req: NextRequest, ctx: RouteContext) {
  const { id } = await ctx.params
  const body = await req.text()
  const res = await fetch(`${API_BASE}/api/v1/connectors/${id}`, {
    method: 'PATCH', headers: authHeaders(req), body,
  })
  return NextResponse.json(await res.json(), { status: res.status })
}

export async function DELETE(req: NextRequest, ctx: RouteContext) {
  const { id } = await ctx.params
  const res = await fetch(`${API_BASE}/api/v1/connectors/${id}`, {
    method: 'DELETE', headers: authHeaders(req),
  })
  return NextResponse.json(await res.json(), { status: res.status })
}
