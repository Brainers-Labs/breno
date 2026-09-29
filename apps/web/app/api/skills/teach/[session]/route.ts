import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function GET(request: NextRequest, props: { params: Promise<{ session: string }> }) {
  const { session } = await props.params;
  return forward(request, `/skills/teach/${encodeURIComponent(session)}`, 'GET', 'Failed to load the teach session');
}
