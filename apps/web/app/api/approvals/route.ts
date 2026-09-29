import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function GET(request: NextRequest) {
  const status = request.nextUrl.searchParams.get('status') || 'pending';
  return forward(request, `/approvals?status=${encodeURIComponent(status)}`, 'GET', 'Failed to load approvals');
}
