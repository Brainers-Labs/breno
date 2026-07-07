import { NextRequest, NextResponse } from 'next/server'

import { API_ORIGIN as API_BASE } from '@/lib/server/backend';

export async function GET(req: NextRequest) {
  const res = await fetch(`${API_BASE}/api/v1/connectors/catalog`, {
    headers: { 'Content-Type': 'application/json' },
  })
  return NextResponse.json(await res.json(), { status: res.status })
}
