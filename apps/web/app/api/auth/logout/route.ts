import { NextRequest, NextResponse } from 'next/server';

const API_BASE = process.env.NEXT_PUBLIC_API_URL || 'http://localhost:8080';

export async function POST(request: NextRequest) {
  try {
    const token = request.cookies.get('token')?.value || '';
    await fetch(`${API_BASE}/api/v1/auth/logout`, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
        'Authorization': `Bearer ${token}`,
      },
    });
  } catch {
    // non-fatal — clear local session regardless
  }

  const res = NextResponse.json({ success: true, data: { message: 'Logged out' } });
  res.cookies.set('token', '', { path: '/', expires: new Date(0) });
  return res;
}
