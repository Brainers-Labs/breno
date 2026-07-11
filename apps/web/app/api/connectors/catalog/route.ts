import { NextRequest, NextResponse } from 'next/server'

import { API_ORIGIN as API_BASE, authHeaders } from '@/lib/server/backend';

export async function GET(req: NextRequest) {
  try {
    // The backend /connectors/catalog route is behind Authenticate — forward
    // the session token from the httpOnly cookie, or it 401s and the catalog
    // renders "0 integrations available" despite the registered providers.
    const res = await fetch(`${API_BASE}/api/v1/connectors/catalog`, {
      headers: authHeaders(req),
    })
    return NextResponse.json(await res.json(), { status: res.status })
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to fetch connector catalog' } },
      { status: 502 }
    )
  }
}
