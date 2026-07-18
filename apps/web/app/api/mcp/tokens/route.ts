import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/mcp/tokens — the caller's external MCP tokens (redacted).
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/mcp/tokens'), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to list MCP tokens' } },
      { status: 502 }
    );
  }
}

// POST /api/mcp/tokens — mint a token (raw value returned once).
export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const response = await fetch(backendUrl('/mcp/tokens'), {
      method: 'POST',
      headers: authHeaders(request),
      body: JSON.stringify(body),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to create MCP token' } },
      { status: 502 }
    );
  }
}
