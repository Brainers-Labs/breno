import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/organizations/invitations — outstanding invites + join requests (admin).
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/organizations/invitations'), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to list invitations' } },
      { status: 502 }
    );
  }
}

// POST /api/organizations/invitations — create an email or link invitation (admin).
export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const response = await fetch(backendUrl('/organizations/invitations'), {
      method: 'POST',
      headers: authHeaders(request),
      body: JSON.stringify(body),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to create invitation' } },
      { status: 502 }
    );
  }
}
