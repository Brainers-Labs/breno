import { NextRequest, NextResponse } from 'next/server'

const API_BASE = process.env.API_URL || 'http://localhost:8080'

async function proxyRequest(req: NextRequest, path: string, method?: string) {
  const url = `${API_BASE}/api/v1${path}`
  const headers: Record<string, string> = {
    'Content-Type': 'application/json',
  }
  const orgId = req.headers.get('x-org-id')
  if (orgId) headers['X-Org-ID'] = orgId

  const authHeader = req.headers.get('authorization')
  if (authHeader) headers['Authorization'] = authHeader

  const cookie = req.headers.get('cookie')
  if (cookie) headers['Cookie'] = cookie

  let body: BodyInit | undefined
  if (method === 'POST' || method === 'PATCH') {
    body = await req.text()
  }

  const response = await fetch(url, {
    method: method || req.method,
    headers,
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
