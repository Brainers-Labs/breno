import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/api-keys — org-wide (admin) view of all active MCP access tokens.
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/api-keys'), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to list API keys' } },
      { status: 502 }
    );
  }
}

// POST /api/api-keys — mint a new token from the admin API keys page.
export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const response = await fetch(backendUrl('/api-keys'), {
      method: 'POST',
      headers: authHeaders(request),
      body: JSON.stringify(body),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to create API key' } },
      { status: 502 }
    );
  }
}
