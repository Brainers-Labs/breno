import { NextRequest, NextResponse } from 'next/server'

import { API_ORIGIN as API_BASE, authHeaders } from '@/lib/server/backend';

// The backend /connectors routes are behind Authenticate and derive the tenant
// from the session token — forward it from the httpOnly cookie as a Bearer
// (via authHeaders), never a raw Authorization header the browser never sets.
async function proxyRequest(req: NextRequest, path: string, method?: string) {
  const url = `${API_BASE}/api/v1${path}`

  let body: BodyInit | undefined
  if (method === 'POST' || method === 'PATCH') {
    body = await req.text()
  }

  const response = await fetch(url, {
    method: method || req.method,
    headers: authHeaders(req),
    body,
  })

  const data = await response.json()
  return NextResponse.json(data, { status: response.status })
}

export async function GET(req: NextRequest) {
  return proxyRequest(req, '/connectors')
}

export async function POST(req: NextRequest) {
  return proxyRequest(req, '/connectors', 'POST')
}
