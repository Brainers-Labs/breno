import { NextRequest, NextResponse } from 'next/server';

import { backendUrl, authHeaders } from '@/lib/server/backend';

// GET /api/whatsapp/link — the org's current WhatsApp link (if any) and
// whether it's verified.
export async function GET(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/whatsapp/link'), {
      method: 'GET',
      headers: authHeaders(request),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to get WhatsApp link status' } },
      { status: 502 }
    );
  }
}

// POST /api/whatsapp/link — request a fresh code to text to the bot number.
export async function POST(request: NextRequest) {
  try {
    const response = await fetch(backendUrl('/whatsapp/link'), {
      method: 'POST',
      headers: authHeaders(request),
      body: await request.text(),
    });
    const data = await response.json();
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to request a WhatsApp link code' } },
      { status: 502 }
    );
  }
}
