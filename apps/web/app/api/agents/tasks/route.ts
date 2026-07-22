import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/agents/tasks — the org's task history, most recent first, so the
// Agents page can restore what was submitted instead of losing it on refresh.
export async function GET(request: NextRequest) {
  try {
    const qs = request.nextUrl.searchParams.toString();
    const response = await fetch(backendUrl(`/agents/tasks${qs ? `?${qs}` : ''}`), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to list agent tasks' } },
      { status: 502 }
    );
  }
}

export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const response = await fetch(backendUrl('/agents/tasks'), {
      method: 'POST',
      headers: authHeaders(request),
      body: JSON.stringify(body),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to submit agent task' } },
      { status: 502 }
    );
  }
}
