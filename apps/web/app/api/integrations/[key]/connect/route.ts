import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function POST(request: NextRequest, props: { params: Promise<{ key: string }> }) {
  const { key } = await props.params;
  return forward(request, `/integrations/${encodeURIComponent(key)}/connect`, 'POST', 'Failed to start connecting');
}
