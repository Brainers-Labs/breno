import { NextRequest } from 'next/server';
import { forward } from '@/lib/server/proxy';

export async function GET(request: NextRequest, props: { params: Promise<{ id: string }> }) {
  const { id } = await props.params;
  return forward(request, `/routines/${encodeURIComponent(id)}/runs`, 'GET', 'Failed to load run history');
}
