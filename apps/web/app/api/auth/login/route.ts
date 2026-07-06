import { NextRequest, NextResponse } from 'next/server';

const API_BASE = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080';

export async function POST(request: NextRequest) {
  try {
    const body = await request.json();
    const response = await fetch(`${API_BASE}/api/v1/auth/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
    });
    const data = await response.json();

    if (response.ok && data.data) {
      const res = NextResponse.json(data, { status: 200 });
      res.cookies.set('token', data.data.access_token, {
        httpOnly: false, // Let client read for Authorization headers mapping
        secure: false,
        sameSite: 'strict',
        path: '/',
      });
      return res;
    }
    return NextResponse.json(data, { status: response.status });
  } catch {
    return NextResponse.json(
      { success: false, error: { code: 'PROXY_ERROR', message: 'Failed to authenticate login context' } },
      { status: 502 }
    );
  }
}
