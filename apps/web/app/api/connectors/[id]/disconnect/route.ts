import { NextRequest, NextResponse } from 'next/server'

const API_BASE = process.env.API_URL || 'http://localhost:8080'

function proxyHeaders(req: NextRequest): Record<string, string> {
  const h: Record<string, string> = { 'Content-Type': 'application/json' }
  const orgId = req.headers.get('x-org-id')
  if (orgId) h['X-Org-ID'] = orgId
  const auth = req.headers.get('authorization')
  if (auth) h['Authorization'] = auth
  const cookie = req.headers.get('cookie')
  if (cookie) h['Cookie'] = cookie
  return h
}

type RouteContext = { params: Promise<{ id: string }> }

export async function POST(req: NextRequest, ctx: RouteContext) {
  const { id } = await ctx.params
  const res = await fetch(`${API_BASE}/api/v1/connectors/${id}/disconnect`, {
    method: 'POST', headers: proxyHeaders(req),
  })
  return NextResponse.json(await res.json(), { status: res.status })
}
